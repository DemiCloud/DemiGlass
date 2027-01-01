//go:build windows

package ui

// A UI Automation provider for the Win32 window (see A11Y_DESIGN.md): COM
// objects built from Go callbacks, answering WM_GETOBJECT. The tree is the
// App's last whole frame, a flat list of children under the window.
//
// Methods that take doubles go through uiaThunk, as a Go callback cannot read
// floating point registers.

import (
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmGetObject = 0x003D

	uiaRootObjectID = -25
	objidClient     = ^uintptr(3) // OBJID_CLIENT, -4

	hrOK           = 0
	hrNoInterface  = 0x80004002
	hrNotSupported = 0x80040204
	hrUnavailable  = 0x80040201
	hrBadArg       = 0x80070057 // E_INVALIDARG

	uiaInvokePattern = 10000
	uiaValuePattern  = 10002
	uiaTogglePattern = 10015

	uiaFocusChangedEvent = 20005

	vtI4   = 3
	vtBSTR = 8
	vtBool = 11
)

var (
	uiacore  = windows.NewLazySystemDLL("uiautomationcore.dll")
	oleaut32 = windows.NewLazySystemDLL("oleaut32.dll")

	pUiaReturnProvider  = uiacore.NewProc("UiaReturnRawElementProvider")
	pUiaHostFromHwnd    = uiacore.NewProc("UiaHostProviderFromHwnd")
	pUiaRaiseEvent      = uiacore.NewProc("UiaRaiseAutomationEvent")
	pUiaClientsListen   = uiacore.NewProc("UiaClientsAreListening")
	pUiaRaiseProp       = uiacore.NewProc("UiaRaiseAutomationPropertyChangedEvent")
	pUiaRaiseStructure  = uiacore.NewProc("UiaRaiseStructureChangedEvent")
	pSysAllocStringLen  = oleaut32.NewProc("SysAllocStringLen")
	pSysFreeString      = oleaut32.NewProc("SysFreeString")
	pSafeArrayCreateVec = oleaut32.NewProc("SafeArrayCreateVector")
	pSafeArrayAccess    = oleaut32.NewProc("SafeArrayAccessData")
	pSafeArrayUnaccess  = oleaut32.NewProc("SafeArrayUnaccessData")
	pClientToScreen     = user32.NewProc("ClientToScreen")
	pNotifyWinEvent     = user32.NewProc("NotifyWinEvent")
)

type comGUID struct {
	d1 uint32
	d2 uint16
	d3 uint16
	d4 [8]byte
}

var (
	iidUnknown  = comGUID{0, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidSimple   = comGUID{0xd6dd68d1, 0x86fd, 0x4332, [8]byte{0x86, 0x66, 0x9a, 0xbe, 0xde, 0xa2, 0xd2, 0x4c}}
	iidFragment = comGUID{0xf7063da8, 0x8359, 0x439c, [8]byte{0x92, 0x97, 0xbb, 0xc5, 0x29, 0x9a, 0x7d, 0x87}}
	iidFragRoot = comGUID{0x620ce2a5, 0xab8f, 0x40a9, [8]byte{0x86, 0xcb, 0xde, 0x3c, 0x75, 0x59, 0x9b, 0x58}}
	iidInvoke   = comGUID{0x54fcb24b, 0xe18e, 0x47a2, [8]byte{0xb4, 0xd3, 0xec, 0xcb, 0xe7, 0x75, 0x99, 0xa2}}
	iidToggle   = comGUID{0x56d00bd0, 0xc4f4, 0x433c, [8]byte{0xa8, 0x36, 0x1a, 0x52, 0xa5, 0x7e, 0x08, 0x92}}
	iidValue    = comGUID{0xc7935180, 0x6fb3, 0x4201, [8]byte{0xb1, 0x74, 0x7d, 0xf7, 0x3a, 0xdb, 0xf6, 0x4a}}
)

// The interfaces an element implements, in the order of its vtable slots.
const (
	ifSimple = iota
	ifFragment
	ifRoot
	ifInvoke
	ifToggle
	ifValue
	ifSelection
	ifSelItem
	ifExpand
	ifRange
	ifText
	ifCount
)

// uiaObj is one element: a COM object with a vtable pointer per interface.
// idx is the node's index in the frame, or -1 for the window.
type uiaObj struct {
	vt   [ifCount]uintptr
	refs atomic.Int32
	p    *uiaProvider
	idx  int
}

// uiaProvider serves one window.
type uiaProvider struct {
	hwnd  func() uintptr
	title string
	br    *a11yBridge

	mu   sync.Mutex
	objs map[int]*uiaObj // by idx; the window is -1
	ma   *msaaObj        // the MSAA client object, made on demand
	foc  atomic.Int32    // node the last focus event named, plus one
	live string          // the last announcement, under mu
}

var (
	uiaMu    sync.Mutex
	uiaByPtr = map[uintptr]*uiaObj{} // an object's address to the object
	uiaOnce  sync.Once
	vtabs    [ifCount][]uintptr // the vtables; globals never move
)

// ptr turns an address a COM caller gave us into a pointer.
func comPtr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

func comPut(at uintptr, v uintptr) {
	if at != 0 {
		*(*uintptr)(comPtr(at)) = v
	}
}

// comPut32 answers a BOOL, int or enum result: 4 bytes, where writing a
// pointer's 8 would clear whatever the caller keeps next to it.
func comPut32(at uintptr, v int32) {
	if at != 0 {
		*(*int32)(comPtr(at)) = v
	}
}

func (p *uiaProvider) obj(idx int) *uiaObj {
	p.mu.Lock()
	defer p.mu.Unlock()
	if o := p.objs[idx]; o != nil {
		return o
	}
	o := &uiaObj{p: p, idx: idx}
	o.refs.Store(1) // the provider's own reference keeps it alive
	for i := range o.vt {
		o.vt[i] = uintptr(unsafe.Pointer(&vtabs[i][0]))
	}
	uiaMu.Lock()
	uiaByPtr[uintptr(unsafe.Pointer(o))] = o
	uiaMu.Unlock()
	if p.objs == nil {
		p.objs = map[int]*uiaObj{}
	}
	p.objs[idx] = o
	return o
}

// iface is the address of o's interface k.
func (o *uiaObj) iface(k int) uintptr {
	return uintptr(unsafe.Pointer(o)) + uintptr(k)*unsafe.Sizeof(uintptr(0))
}

// self finds the object a callback's this belongs to.
func comSelf(this uintptr, k int) *uiaObj {
	uiaMu.Lock()
	defer uiaMu.Unlock()
	return uiaByPtr[this-uintptr(k)*unsafe.Sizeof(uintptr(0))]
}

// node returns the node o stands for and whether it still exists.
func (o *uiaObj) node() (Node, bool) {
	if o.idx < 0 {
		return Node{Role: RoleText}, true
	}
	nodes, _ := o.p.br.nodes()
	if o.idx >= len(nodes) {
		return Node{}, false
	}
	return nodes[o.idx], true
}

func guidAt(riid uintptr) comGUID { return *(*comGUID)(comPtr(riid)) }

// queryOf says which interface of o answers an IID, or -1.
func (o *uiaObj) queryOf(g comGUID) int {
	switch g {
	case iidUnknown, iidSimple:
		return ifSimple
	case iidFragment:
		return ifFragment
	case iidFragRoot:
		if o.idx < 0 {
			return ifRoot
		}
	case iidInvoke:
		return ifInvoke
	case iidToggle:
		return ifToggle
	case iidValue:
		return ifValue
	case iidSelection:
		return ifSelection
	case iidSelItem:
		return ifSelItem
	case iidExpand:
		return ifExpand
	case iidRange:
		return ifRange
	case iidText:
		return ifText
	}
	return -1
}

func comBstr(s string) uintptr {
	u := windows.StringToUTF16(s)
	u = u[:len(u)-1]
	var p *uint16
	if len(u) > 0 {
		p = &u[0]
	}
	return call(pSysAllocStringLen, uintptr(unsafe.Pointer(p)), uintptr(len(u)))
}

func setVariant(v uintptr, vt uint16, val uintptr) {
	*(*[2]uint64)(comPtr(v)) = [2]uint64{}
	*(*uint16)(comPtr(v)) = vt
	*(*uintptr)(comPtr(v + 8)) = val
}

func controlType(r Role) int {
	switch r {
	case RoleButton:
		return 50000
	case RoleCheckBox, RoleSwitch:
		return 50002
	case RoleEdit:
		return 50004
	case RoleLink:
		return 50005
	case RoleListItem:
		return 50007
	case RoleMenuItem:
		return 50011
	case RoleProgress:
		return 50012
	case RoleRadio:
		return 50013
	case RoleSlider:
		return 50015
	case RoleTab:
		return 50019
	case RoleColumnHeader:
		return 50034
	case RoleCustom:
		return 50025
	case RoleList:
		return 50008
	case RoleTabList:
		return 50018
	case RoleTable:
		return 50036
	case RoleMenuBar:
		return 50010
	}
	return 50020 // text
}

func b2v(b bool) uintptr {
	if b {
		return 0xFFFF // VARIANT_TRUE as a 16-bit value
	}
	return 0
}

// unknownMethods are the three IUnknown slots of interface k.
func unknownMethods(k int) []uintptr {
	return []uintptr{
		syscall.NewCallback(func(this, riid, out uintptr) uintptr {
			o := comSelf(this, k)
			if o == nil {
				return hrNoInterface
			}
			j := o.queryOf(guidAt(riid))
			uiaLog("QI node %d %v -> %d", o.idx, guidAt(riid), j)
			if j < 0 {
				comPut(out, 0)
				return hrNoInterface
			}
			o.refs.Add(1)
			comPut(out, o.iface(j))
			return hrOK
		}),
		syscall.NewCallback(func(this uintptr) uintptr {
			if o := comSelf(this, k); o != nil {
				return uintptr(o.refs.Add(1))
			}
			return 1
		}),
		syscall.NewCallback(func(this uintptr) uintptr {
			if o := comSelf(this, k); o != nil {
				if n := o.refs.Add(-1); n > 0 {
					return uintptr(n)
				}
				o.refs.Store(1) // the provider keeps its objects
			}
			return 1
		}),
	}
}

// initVtables builds the shared vtables once.
func initVtables() {
	uiaOnce.Do(func() {
		unk := unknownMethods

		simple := append(unk(ifSimple),
			syscall.NewCallback(func(this, ret uintptr) uintptr { // get_ProviderOptions
				uiaLog("ProviderOptions")
				comPut32(ret, 0x22) // ServerSideProvider | UseComThreading: calls come back on our UI thread
				return hrOK
			}),
			syscall.NewCallback(func(this, pattern, ret uintptr) uintptr { // GetPatternProvider
				o := comSelf(this, ifSimple)
				comPut(ret, 0)
				if o == nil || o.idx < 0 {
					return hrOK
				}
				n, ok := o.node()
				if !ok {
					return hrOK
				}
				k := -1
				switch int32(pattern) {
				case uiaInvokePattern:
					if n.Invoke != nil && n.Role != RoleCheckBox && n.Role != RoleSwitch {
						k = ifInvoke
					}
				case uiaTogglePattern:
					if n.Invoke != nil && (n.Role == RoleCheckBox || n.Role == RoleSwitch) {
						k = ifToggle
					}
				case uiaValuePattern:
					if n.Role == RoleEdit {
						k = ifValue
					}
				case uiaTextPattern:
					if n.text {
						k = ifText
					}
				case uiaSelectionPattern:
					if holdsSelection(n) {
						k = ifSelection
					}
				case uiaSelectionItemPattern:
					if selectable(n) {
						k = ifSelItem
					}
				case uiaExpandCollapsePattern:
					if n.Expandable {
						k = ifExpand
					}
				case uiaRangeValuePattern:
					if _, ok := rangeOf(n); ok {
						k = ifRange
					}
				}
				if k >= 0 {
					o.refs.Add(1)
					comPut(ret, o.iface(k))
				}
				return hrOK
			}),
			syscall.NewCallback(func(this, id, ret uintptr) uintptr { // GetPropertyValue
				o := comSelf(this, ifSimple)
				setVariant(ret, 0, 0)
				if o == nil {
					return hrOK
				}
				n, ok := o.node()
				if !ok {
					return hrUnavailable
				}
				root := o.idx < 0
				uiaLog("prop %d node %d", int32(id), o.idx)
				switch int32(id) {
				case 30003: // ControlType
					if root {
						setVariant(ret, vtI4, 50032)
					} else {
						setVariant(ret, vtI4, uintptr(controlType(n.Role)))
					}
				case 30005: // Name
					if root {
						setVariant(ret, vtBSTR, comBstr(o.p.title))
					} else {
						setVariant(ret, vtBSTR, comBstr(n.Name))
					}
				case 30020: // NativeWindowHandle: the window's only, or a control passes for it
					if root {
						setVariant(ret, vtI4, o.p.hwnd())
					}
				case 30008: // HasKeyboardFocus (the window's is the host's to answer)
					if !root {
						setVariant(ret, vtBool, b2v(n.Focused || o.p.foc.Load() == int32(o.idx+1)))
					}
				case 30009: // IsKeyboardFocusable
					if !root {
						setVariant(ret, vtBool, b2v(n.Role != RoleText && !n.Disabled))
					}
				case 30010: // IsEnabled
					if !root {
						setVariant(ret, vtBool, b2v(!n.Disabled))
					}
				case 30011: // AutomationId
					if !root {
						setVariant(ret, vtBSTR, comBstr(uiaID(n, o.idx)))
					}
				case 30012, 30024: // ClassName, FrameworkId
					setVariant(ret, vtBSTR, comBstr("DemiGlass"))
				case 30152, 30153: // PositionInSet, SizeOfSet
					if !root && n.Of > 0 {
						v := n.Pos
						if int32(id) == 30153 {
							v = n.Of
						}
						setVariant(ret, vtI4, uintptr(v))
					}
				case 30016, 30017: // IsControlElement, IsContentElement
					setVariant(ret, vtBool, b2v(true))
				}
				return hrOK
			}),
			syscall.NewCallback(func(this, ret uintptr) uintptr { // get_HostRawElementProvider
				uiaLog("HostRawElementProvider")
				o := comSelf(this, ifSimple)
				comPut(ret, 0)
				if o != nil && o.idx < 0 {
					call(pUiaHostFromHwnd, o.p.hwnd(), ret)
				}
				return hrOK
			}),
		)

		frag := append(unk(ifFragment),
			syscall.NewCallback(func(this, dir, ret uintptr) uintptr { // Navigate
				o := comSelf(this, ifFragment)
				uiaLog("Navigate dir %d", int32(dir))
				comPut(ret, 0)
				if o == nil {
					return hrOK
				}
				nodes, _ := o.p.br.nodes()
				to := -2
				switch int32(dir) {
				case 0: // parent
					if o.idx >= 0 && o.idx < len(nodes) {
						to = nodes[o.idx].up - 1
					}
				case 1, 2: // next, previous sibling
					if o.idx >= 0 && o.idx < len(nodes) {
						if k := nextKid(nodes, nodes[o.idx].up, o.idx, 3-2*int(dir)); k >= 0 {
							to = k
						}
					}
				case 3: // first child
					if o.idx < len(nodes) {
						if k := nextKid(nodes, o.idx+1, -1, 1); k >= 0 {
							to = k
						}
					}
				case 4: // last child
					if o.idx < len(nodes) {
						if k := nextKid(nodes, o.idx+1, len(nodes), -1); k >= 0 {
							to = k
						}
					}
				}
				if to != -2 {
					t := o.p.obj(to)
					t.refs.Add(1)
					comPut(ret, t.iface(ifFragment))
				}
				return hrOK
			}),
			syscall.NewCallback(func(this, ret uintptr) uintptr { // GetRuntimeId
				uiaLog("GetRuntimeId")
				o := comSelf(this, ifFragment)
				comPut(ret, 0)
				if o == nil || o.idx < 0 {
					return hrOK // the window's id comes from its host
				}
				sa := call(pSafeArrayCreateVec, vtI4, 0, 2)
				if sa == 0 {
					return hrOK
				}
				var data uintptr
				call(pSafeArrayAccess, sa, uintptr(unsafe.Pointer(&data)))
				*(*[2]int32)(comPtr(data)) = [2]int32{3, int32(o.idx + 1)} // UiaAppendRuntimeId
				call(pSafeArrayUnaccess, sa)
				comPut(ret, sa)
				return hrOK
			}),
			syscall.NewCallback(func(this, ret uintptr) uintptr { // get_BoundingRectangle
				uiaLog("BoundingRectangle")
				o := comSelf(this, ifFragment)
				*(*[4]float64)(comPtr(ret)) = [4]float64{}
				if o != nil && o.idx < 0 { // the window: its client area on screen
					var rc [4]int32
					call(pGetClientRect, o.p.hwnd(), uintptr(unsafe.Pointer(&rc)))
					pt := point{}
					call(pClientToScreen, o.p.hwnd(), uintptr(unsafe.Pointer(&pt)))
					*(*[4]float64)(comPtr(ret)) = [4]float64{float64(pt.x), float64(pt.y), float64(rc[2]), float64(rc[3])}
					return hrOK
				}
				if o == nil {
					return hrOK
				}
				n, ok := o.node()
				if !ok {
					return hrUnavailable
				}
				pt := point{n.R.X, n.R.Y}
				call(pClientToScreen, o.p.hwnd(), uintptr(unsafe.Pointer(&pt)))
				*(*[4]float64)(comPtr(ret)) = [4]float64{float64(pt.x), float64(pt.y), float64(n.R.W), float64(n.R.H)}
				return hrOK
			}),
			syscall.NewCallback(func(this, ret uintptr) uintptr { // GetEmbeddedFragmentRoots
				comPut(ret, 0)
				return hrOK
			}),
			syscall.NewCallback(func(this uintptr) uintptr { // SetFocus
				o := comSelf(this, ifFragment)
				if o == nil {
					return hrUnavailable
				}
				if o.idx >= 0 {
					if n, ok := o.node(); ok {
						o.p.br.grab(n)
					}
				}
				return hrOK
			}),
			syscall.NewCallback(func(this, ret uintptr) uintptr { // get_FragmentRoot
				uiaLog("FragmentRoot")
				o := comSelf(this, ifFragment)
				comPut(ret, 0)
				if o != nil {
					r := o.p.obj(-1)
					r.refs.Add(1)
					comPut(ret, r.iface(ifRoot))
				}
				return hrOK
			}),
		)

		root := append(unk(ifRoot),
			uiaPointMethod(func(this, x, y, ret uintptr) uintptr { // ElementProviderFromPoint
				o := comSelf(this, ifRoot)
				comPut(ret, 0)
				if o == nil {
					return hrOK
				}
				var pt point // the client area's corner on screen
				call(pClientToScreen, o.p.hwnd(), uintptr(unsafe.Pointer(&pt)))
				nodes, _ := o.p.br.nodes()
				px := int32(math.Floor(math.Float64frombits(uint64(x)))) - pt.x
				py := int32(math.Floor(math.Float64frombits(uint64(y)))) - pt.y
				if i := hitNode(nodes, px, py); i >= 0 {
					t := o.p.obj(i)
					t.refs.Add(1)
					comPut(ret, t.iface(ifFragment))
				}
				return hrOK
			}),
			syscall.NewCallback(func(this, ret uintptr) uintptr { // GetFocus
				o := comSelf(this, ifRoot)
				comPut(ret, 0)
				if o == nil {
					return hrOK
				}
				nodes, _ := o.p.br.nodes()
				uiaLog("GetFocus (%d nodes)", len(nodes))
				for i, n := range nodes {
					if n.Focused {
						uiaLog("GetFocus -> node %d %q", i, n.Name)
						t := o.p.obj(i)
						t.refs.Add(1)
						comPut(ret, t.iface(ifFragment))
					}
				}
				return hrOK
			}),
		)

		act := func(k int) uintptr {
			return syscall.NewCallback(func(this uintptr) uintptr { // Invoke, Toggle
				o := comSelf(this, k)
				if o == nil {
					return hrUnavailable
				}
				n, ok := o.node()
				if !ok || n.Invoke == nil {
					return hrUnavailable
				}
				o.p.br.post(n.Invoke)
				return hrOK
			})
		}
		invoke := append(unk(ifInvoke), act(ifInvoke))

		toggle := append(unk(ifToggle), act(ifToggle),
			syscall.NewCallback(func(this, ret uintptr) uintptr { // get_ToggleState
				o := comSelf(this, ifToggle)
				comPut32(ret, 0)
				if o != nil {
					if n, ok := o.node(); ok && n.Checked {
						comPut32(ret, 1)
					}
				}
				return hrOK
			}),
		)

		value := append(unk(ifValue),
			syscall.NewCallback(func(this, v uintptr) uintptr { return hrNotSupported }), // SetValue
			syscall.NewCallback(func(this, ret uintptr) uintptr { // get_Value
				o := comSelf(this, ifValue)
				s := ""
				if o != nil {
					if n, ok := o.node(); ok {
						s = n.Value
					}
				}
				comPut(ret, comBstr(s))
				return hrOK
			}),
			syscall.NewCallback(func(this, ret uintptr) uintptr { // get_IsReadOnly
				*(*int32)(comPtr(ret)) = -1
				return hrOK
			}),
		)

		vtabs = [ifCount][]uintptr{simple, frag, root, invoke, toggle, value,
			selectionVtable(), selItemVtable(), expandVtable(), rangeVtable(), textVtable()}
		rangeVtab = textRangeVtable()
	})
}

// newUIA connects window hwnd (read through the function, as it is only
// known after open) to the bridge.
func newUIA(hwnd func() uintptr, title string, br *a11yBridge) *uiaProvider {
	initVtables()
	p := &uiaProvider{hwnd: hwnd, title: title, br: br}
	br.focus = p.focusChanged
	br.alert = p.announce
	br.changed = p.changed
	br.restructure = p.restructured
	return p
}

// msaaOnly withholds the UI Automation provider, so clients see a legacy
// window and follow its MSAA events. Set DEMIGLASS_A11Y=uia to serve UI
// Automation instead. It is not the default until NVDA has been heard to
// follow focus with it: it did not while the provider was broken, and a test
// cannot tell, as focus events name the window while it is in the background.
var msaaOnly = os.Getenv("DEMIGLASS_A11Y") != "uia"

// getObject answers WM_GETOBJECT; ok is false when the message is not for UI Automation.
func (p *uiaProvider) getObject(hwnd, wp, lp uintptr) (uintptr, bool) {
	uiaLog("WM_GETOBJECT objid=%d", int32(lp))
	if int32(lp) == -4 { // MSAA, for NVDA, JAWS and the like
		p.br.enable()
		if r := p.clientObject(wp); r != 0 {
			return r, true
		}
		return 0, false
	}
	if int32(lp) != uiaRootObjectID || msaaOnly {
		return 0, false
	}
	p.br.enable()
	r := p.obj(-1)
	return call(pUiaReturnProvider, hwnd, wp, lp, r.iface(ifSimple)), true
}

// alertChild is the child id of the live message: node indexes shift from
// frame to frame, so it sits far above them.
const alertChild = 0x7FFF0000

// announce raises a system alert named text; MSAA clients speak its name.
func (p *uiaProvider) announce(text string) {
	const eventSystemAlert = 0x0002
	p.mu.Lock()
	p.live = text
	p.mu.Unlock()
	call(pNotifyWinEvent, eventSystemAlert, p.hwnd(), objidClient, alertChild)
}

// focusChanged tells clients the keyboard focus moved to node i.
func (p *uiaProvider) focusChanged(i int) {
	uiaLog("focus -> node %d, clients listening=%d", i, call(pUiaClientsListen))
	// The WinEvent route reaches MSAA clients (NVDA, JAWS, Narrator's legacy
	// path); child ids are 1-based, the window itself is 0.
	const eventObjectFocus = 0x8005
	p.foc.Store(int32(i + 1))
	call(pNotifyWinEvent, eventObjectFocus, p.hwnd(), objidClient, uintptr(i+1))
	if msaaOnly || call(pUiaClientsListen) == 0 {
		return
	}
	hr := call(pUiaRaiseEvent, p.obj(i).iface(ifSimple), uiaFocusChangedEvent)
	uiaLog("raise focus event for node %d: hr=%#x", i, hr)
	// Fallback for clients that only watch properties: HasKeyboardFocus false -> true.
	p.raise(i, 30008, vtBool, b2v(false), b2v(true))
}

// restructured tells clients to read the window's children again.
func (p *uiaProvider) restructured(_, _ []Node) {
	const (
		eventObjectReorder = 0x8004
		childrenInvalid    = 2 // StructureChangeType
	)
	call(pNotifyWinEvent, eventObjectReorder, p.hwnd(), objidClient, 0)
	if !msaaOnly && call(pUiaClientsListen) != 0 {
		hr := call(pUiaRaiseStructure, p.obj(-1).iface(ifSimple), childrenInvalid, 0, 0)
		uiaLog("raise structure change: hr=%#x", hr)
	}
}

// changed tells clients what differs from the last frame: WinEvents for MSAA
// clients, and property changes when UI Automation is being served.
func (p *uiaProvider) changed(cs []a11yChange) {
	const (
		eventObjectSelection   = 0x8006
		eventObjectStateChange = 0x800A
		eventObjectNameChange  = 0x800C
		eventObjectValueChange = 0x800E
	)
	uia := !msaaOnly && call(pUiaClientsListen) != 0
	for _, c := range cs {
		event := func(e uintptr) { call(pNotifyWinEvent, e, p.hwnd(), objidClient, uintptr(c.i+1)) }
		if c.what&axName != 0 {
			event(eventObjectNameChange)
		}
		if c.what&axValue != 0 {
			event(eventObjectValueChange)
		}
		if c.what&(axChecked|axSelected|axExpanded|axEnabled) != 0 {
			event(eventObjectStateChange)
		}
		if c.what&axSelected != 0 && c.now.Selected {
			event(eventObjectSelection)
		}
		if !uia {
			continue
		}
		if c.what&axName != 0 {
			p.raiseString(c.i, 30005, c.old.Name, c.now.Name)
		}
		if c.what&axValue != 0 && c.now.Role == RoleEdit {
			p.raiseString(c.i, 30045, c.old.Value, c.now.Value)
		}
		if c.what&axValue != 0 && c.now.text {
			call(pUiaRaiseEvent, p.obj(c.i).iface(ifSimple), uiaTextChangedEvent)
		}
		if c.what&(axCaret|axSelection) != 0 && c.now.text {
			call(pUiaRaiseEvent, p.obj(c.i).iface(ifSimple), uiaTextSelectionEvent)
		}
		if v, ok := rangeOf(c.now); ok && c.what&axValue != 0 {
			was, _ := rangeOf(c.old)
			p.raiseDouble(c.i, 30047, was, v)
		}
		if c.what&axSelected != 0 && selectable(c.now) {
			p.raise(c.i, 30079, vtBool, b2v(c.old.Selected), b2v(c.now.Selected))
			if c.now.Selected {
				call(pUiaRaiseEvent, p.obj(c.i).iface(ifSimple), uiaElementSelectedEvent)
			}
		}
		if c.what&axExpanded != 0 && c.now.Expandable {
			p.raise(c.i, 30070, vtI4, b2i(c.old.Expanded), b2i(c.now.Expanded))
		}
		if c.what&axChecked != 0 && (c.now.Role == RoleCheckBox || c.now.Role == RoleSwitch) {
			p.raise(c.i, 30086, vtI4, b2i(c.old.Checked), b2i(c.now.Checked))
		}
		if c.what&axEnabled != 0 {
			p.raise(c.i, 30010, vtBool, b2v(!c.old.Disabled), b2v(!c.now.Disabled))
		}
	}
}

// raise reports that property prop of node i went from was to now.
func (p *uiaProvider) raise(i int, prop uintptr, vt uint16, was, now uintptr) {
	var oldV, newV [3]uint64 // a VARIANT is 24 bytes on 64-bit Windows
	setVariant(uintptr(unsafe.Pointer(&oldV)), vt, was)
	setVariant(uintptr(unsafe.Pointer(&newV)), vt, now)
	hr := call(pUiaRaiseProp, p.obj(i).iface(ifSimple), prop,
		uintptr(unsafe.Pointer(&oldV)), uintptr(unsafe.Pointer(&newV)))
	uiaLog("raise property %d change for node %d: hr=%#x", prop, i, hr)
}

func (p *uiaProvider) raiseString(i int, prop uintptr, was, now string) {
	a, b := comBstr(was), comBstr(now)
	p.raise(i, prop, vtBSTR, a, b)
	call(pSysFreeString, a)
	call(pSysFreeString, b)
}

func b2i(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

var (
	logMu   sync.Mutex
	logFile *os.File
	logInit bool
)

// uiaLog appends a line to the file named by DEMIGLASS_A11Y_LOG, if set.
// The file stays open, so logging does not slow the calls it describes.
func uiaLog(format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	if !logInit {
		logInit = true
		if path := os.Getenv("DEMIGLASS_A11Y_LOG"); path != "" {
			logFile, _ = os.OpenFile(path, os.O_TRUNC|os.O_CREATE|os.O_WRONLY, 0o644)
		}
	}
	if logFile != nil {
		_, _ = fmt.Fprintf(logFile, format+"\n", args...)
	}
}

// nextKid is the first node after from (step 1) or before it (step -1) whose
// container is up (0 is the window), or -1.
func nextKid(nodes []Node, up, from, step int) int {
	for i := from + step; i >= 0 && i < len(nodes); i += step {
		if nodes[i].up == up {
			return i
		}
	}
	return -1
}
