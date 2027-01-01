//go:build windows && amd64

package ui

// An MSAA (IAccessible) provider for the window's client area. Screen
// readers such as NVDA and JAWS read it, and Windows bridges it to UI
// Automation too. The tree is the same flat frame the UIA provider reads:
// child id n (1-based) is node n-1, and child id 0 is the window itself.
//
// VARIANT arguments arrive by reference on amd64, which is why this file is
// amd64 only.

import (
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	oleacc               = windows.NewLazySystemDLL("oleacc.dll")
	pLresultFromObject   = oleacc.NewProc("LresultFromObject")
	pCreateStdAccessible = oleacc.NewProc("CreateStdAccessibleObject")

	iidDispatch   = comGUID{0x00020400, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidAccessible = comGUID{0x618736e0, 0x3c3d, 0x11cf, [8]byte{0x81, 0x0c, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
)

const (
	hrInvalid = 0x80070057

	// Slots of the standard accessible object that this one borrows for the
	// window itself.
	stdParent = 7
	stdState  = 14
	stdLoc    = 22
	stdNav    = 23
)

// msaaObj is the client object: a COM object with one vtable.
type msaaObj struct {
	vt  uintptr
	p   *uiaProvider
	std uintptr // the system's accessible for the window, made on demand
}

var (
	msaaMu     sync.Mutex
	msaaByPtr  = map[uintptr]*msaaObj{}
	msaaOnce   sync.Once
	msaaVtable []uintptr
)

func msaaSelf(this uintptr) *msaaObj {
	msaaMu.Lock()
	defer msaaMu.Unlock()
	return msaaByPtr[this]
}

// msaa returns the provider's client object.
func (p *uiaProvider) msaa() *msaaObj {
	msaaOnce.Do(initMsaa)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ma == nil {
		p.ma = &msaaObj{vt: uintptr(unsafe.Pointer(&msaaVtable[0])), p: p}
		msaaMu.Lock()
		msaaByPtr[uintptr(unsafe.Pointer(p.ma))] = p.ma
		msaaMu.Unlock()
	}
	return p.ma
}

// stdObj is the system's accessible object for the window, for what it
// knows best (the parent, the window's own state and place).
func (m *msaaObj) stdObj() uintptr {
	if m.std == 0 {
		var out uintptr
		call(pCreateStdAccessible, m.p.hwnd(), objidClient,
			uintptr(unsafe.Pointer(&iidAccessible)), uintptr(unsafe.Pointer(&out)))
		m.std = out
	}
	return m.std
}

// stdCall calls slot s of the standard object.
func (m *msaaObj) stdCall(s int, args ...uintptr) uintptr {
	o := m.stdObj()
	if o == 0 {
		return hrUnavailable
	}
	vt := *(*uintptr)(comPtr(o))
	fn := *(*uintptr)(comPtr(vt + uintptr(s)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{o}, args...)...)
	return r
}

// childID reads the child id out of a VARIANT: 0 is the object itself.
func childID(v uintptr) int {
	if v == 0 || *(*uint16)(comPtr(v)) != vtI4 {
		return 0
	}
	return int(*(*int32)(comPtr(v + 8)))
}

// nodeOf finds the node for a child id.
func (m *msaaObj) nodeOf(id int) (Node, bool) {
	if id == alertChild {
		m.p.mu.Lock()
		defer m.p.mu.Unlock()
		return Node{Role: RoleAlert, Name: m.p.live}, true
	}
	nodes, _ := m.p.br.nodes()
	if id < 1 || id > len(nodes) {
		return Node{}, false
	}
	return nodes[id-1], true
}

func msaaRole(r Role) uintptr {
	switch r {
	case RoleButton:
		return 0x2B
	case RoleCheckBox, RoleSwitch:
		return 0x2C
	case RoleRadio:
		return 0x2D
	case RoleEdit:
		return 0x2A
	case RoleLink:
		return 0x1E
	case RoleListItem:
		return 0x22
	case RoleMenuItem:
		return 0x0C
	case RoleProgress:
		return 0x30
	case RoleSlider:
		return 0x33
	case RoleTab:
		return 0x25
	case RoleColumnHeader:
		return 0x19
	case RoleText:
		return 0x29
	case RoleSplitter:
		return 0x15
	case RoleAlert:
		return 0x08
	case RoleList:
		return 0x21
	case RoleTabList:
		return 0x3C
	case RoleTable:
		return 0x18
	case RoleMenuBar:
		return 0x02
	}
	return 0x0A // client
}

func msaaState(n Node) uintptr {
	var s uintptr
	if n.Disabled {
		s |= 0x1
	}
	if n.Selected {
		s |= 0x2
	}
	if n.Focused {
		s |= 0x4
	}
	if n.Checked {
		s |= 0x10
	}
	if n.Expandable {
		if n.Expanded {
			s |= 0x200
		} else {
			s |= 0x400
		}
	}
	if !n.Disabled && (n.Invoke != nil || n.Role == RoleEdit || n.Role == RoleSplitter) {
		s |= 0x100000 // focusable
	}
	return s
}

func initMsaa() {
	notImpl := func() uintptr {
		return syscall.NewCallback(func(this uintptr) uintptr { return hrNotImpl })
	}
	// strProp makes a get_accX(varChild, BSTR*) from a text function.
	strProp := func(f func(m *msaaObj, id int) string) uintptr {
		return syscall.NewCallback(func(this, child, ret uintptr) uintptr {
			m := msaaSelf(this)
			comPut(ret, 0)
			if m == nil {
				return hrUnavailable
			}
			s := f(m, childID(child))
			uiaLog("msaa str prop child %d -> %q", childID(child), s)
			if s == "" {
				return hrFalse
			}
			comPut(ret, comBstr(s))
			return hrOK
		})
	}
	empty := func(m *msaaObj, id int) string { return "" }

	msaaVtable = []uintptr{
		// IUnknown
		syscall.NewCallback(func(this, riid, out uintptr) uintptr {
			m := msaaSelf(this)
			g := guidAt(riid)
			uiaLog("msaa QI %v", g)
			if m == nil || (g != iidUnknown && g != iidDispatch && g != iidAccessible) {
				comPut(out, 0)
				return hrNoInterface
			}
			comPut(out, this)
			return hrOK
		}),
		syscall.NewCallback(func(this uintptr) uintptr { return 2 }),
		syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
		// IDispatch: clients use the vtable directly
		syscall.NewCallback(func(this, ret uintptr) uintptr { // GetTypeInfoCount
			*(*uint32)(comPtr(ret)) = 0
			return hrOK
		}),
		notImpl(), notImpl(), notImpl(),

		// get_accParent
		syscall.NewCallback(func(this, ret uintptr) uintptr {
			m := msaaSelf(this)
			comPut(ret, 0)
			if m == nil {
				return hrUnavailable
			}
			return m.stdCall(stdParent, ret)
		}),
		// get_accChildCount
		syscall.NewCallback(func(this, ret uintptr) uintptr {
			m := msaaSelf(this)
			*(*int32)(comPtr(ret)) = 0
			if m != nil {
				nodes, _ := m.p.br.nodes()
				*(*int32)(comPtr(ret)) = int32(len(nodes))
			}
			return hrOK
		}),
		// get_accChild: the children are simple elements
		syscall.NewCallback(func(this, child, ret uintptr) uintptr {
			comPut(ret, 0)
			return hrFalse
		}),
		// get_accName
		strProp(func(m *msaaObj, id int) string {
			if id == 0 {
				return m.p.title
			}
			if n, ok := m.nodeOf(id); ok {
				return n.Name
			}
			return ""
		}),
		// get_accValue
		strProp(func(m *msaaObj, id int) string {
			if n, ok := m.nodeOf(id); ok {
				return n.Value
			}
			return ""
		}),
		// get_accDescription
		strProp(func(m *msaaObj, id int) string {
			if n, ok := m.nodeOf(id); ok {
				return n.Describe
			}
			return ""
		}),
		// get_accRole
		syscall.NewCallback(func(this, child, ret uintptr) uintptr {
			m := msaaSelf(this)
			if m == nil {
				return hrUnavailable
			}
			id := childID(child)
			uiaLog("msaa role child %d", id)
			if id == 0 {
				setVariant(ret, vtI4, 0x0A)
				return hrOK
			}
			n, ok := m.nodeOf(id)
			if !ok {
				setVariant(ret, 0, 0)
				return hrInvalid
			}
			setVariant(ret, vtI4, msaaRole(n.Role))
			return hrOK
		}),
		// get_accState
		syscall.NewCallback(func(this, child, ret uintptr) uintptr {
			m := msaaSelf(this)
			if m == nil {
				return hrUnavailable
			}
			id := childID(child)
			uiaLog("msaa state child %d", id)
			if id == 0 {
				return m.stdCall(stdState, child, ret)
			}
			n, ok := m.nodeOf(id)
			if !ok {
				setVariant(ret, 0, 0)
				return hrInvalid
			}
			st := msaaState(n)
			if int32(id) == m.p.foc.Load() {
				st |= 0x4 | 0x100000
			}
			uiaLog("msaa state child %d -> %#x", id, st)
			setVariant(ret, vtI4, st)
			return hrOK
		}),
		// get_accHelp
		strProp(empty),
		// get_accHelpTopic
		syscall.NewCallback(func(this, file, child, topic uintptr) uintptr { return hrFalse }),
		// get_accKeyboardShortcut
		strProp(empty),
		// get_accFocus
		syscall.NewCallback(func(this, ret uintptr) uintptr {
			m := msaaSelf(this)
			setVariant(ret, 0, 0)
			uiaLog("msaa accFocus")
			if m == nil {
				return hrOK
			}
			if f := m.p.foc.Load(); f > 0 {
				setVariant(ret, vtI4, uintptr(f))
				return hrOK
			}
			nodes, _ := m.p.br.nodes()
			for i, n := range nodes {
				if n.Focused {
					setVariant(ret, vtI4, uintptr(i+1))
					return hrOK
				}
			}
			setVariant(ret, vtI4, 0) // the window itself
			return hrOK
		}),
		// get_accSelection
		syscall.NewCallback(func(this, ret uintptr) uintptr {
			setVariant(ret, 0, 0)
			return hrFalse
		}),
		// get_accDefaultAction
		strProp(func(m *msaaObj, id int) string {
			if n, ok := m.nodeOf(id); ok && n.Invoke != nil {
				if n.Role == RoleCheckBox || n.Role == RoleSwitch {
					return "Toggle"
				}
				return "Press"
			}
			return ""
		}),
		// accSelect(flags, varChild)
		syscall.NewCallback(func(this, flags, child uintptr) uintptr {
			const takeFocus = 1 // SELFLAG_TAKEFOCUS
			m := msaaSelf(this)
			if m == nil || flags&takeFocus == 0 {
				return hrFalse
			}
			if n, ok := m.nodeOf(childID(child)); ok && m.p.br.grab(n) {
				return hrOK
			}
			return hrFalse
		}),
		// accLocation(left, top, width, height, varChild)
		syscall.NewCallback(func(this, l, t, w, h, child uintptr) uintptr {
			m := msaaSelf(this)
			if m == nil {
				return hrUnavailable
			}
			id := childID(child)
			if id == 0 {
				return m.stdCall(stdLoc, l, t, w, h, child)
			}
			n, ok := m.nodeOf(id)
			if !ok {
				return hrInvalid
			}
			pt := point{n.R.X, n.R.Y}
			call(pClientToScreen, m.p.hwnd(), uintptr(unsafe.Pointer(&pt)))
			*(*int32)(comPtr(l)) = pt.x
			*(*int32)(comPtr(t)) = pt.y
			*(*int32)(comPtr(w)) = n.R.W
			*(*int32)(comPtr(h)) = n.R.H
			return hrOK
		}),
		// accNavigate(dir, varStart, *varEnd)
		syscall.NewCallback(func(this, dir, start, end uintptr) uintptr {
			m := msaaSelf(this)
			if m == nil {
				return hrUnavailable
			}
			nodes, _ := m.p.br.nodes()
			id := childID(start)
			to := -1
			switch int32(dir) {
			case 5: // next
				if id >= 1 && id < len(nodes) {
					to = id + 1
				}
			case 6: // previous
				if id > 1 {
					to = id - 1
				}
			case 7: // first child
				if id == 0 && len(nodes) > 0 {
					to = 1
				}
			case 8: // last child
				if id == 0 && len(nodes) > 0 {
					to = len(nodes)
				}
			default:
				if id == 0 {
					return m.stdCall(stdNav, dir, start, end)
				}
			}
			if to < 0 {
				setVariant(end, 0, 0)
				return hrFalse
			}
			setVariant(end, vtI4, uintptr(to))
			return hrOK
		}),
		// accHitTest(x, y, *varChild)
		syscall.NewCallback(func(this, x, y, ret uintptr) uintptr {
			m := msaaSelf(this)
			setVariant(ret, 0, 0)
			if m == nil {
				return hrOK
			}
			org := point{}
			call(pClientToScreen, m.p.hwnd(), uintptr(unsafe.Pointer(&org)))
			px, py := int32(x)-org.x, int32(y)-org.y
			nodes, _ := m.p.br.nodes()
			setVariant(ret, vtI4, uintptr(hitNode(nodes, px, py)+1))
			return hrOK
		}),
		// accDoDefaultAction(varChild)
		syscall.NewCallback(func(this, child uintptr) uintptr {
			m := msaaSelf(this)
			if m == nil {
				return hrUnavailable
			}
			n, ok := m.nodeOf(childID(child))
			if !ok || n.Invoke == nil {
				return hrFalse
			}
			m.p.br.post(n.Invoke)
			return hrOK
		}),
		// put_accName, put_accValue
		syscall.NewCallback(func(this, child, s uintptr) uintptr { return hrNotImpl }),
		syscall.NewCallback(func(this, child, s uintptr) uintptr { return hrNotImpl }),
	}
}

// clientObject answers WM_GETOBJECT for OBJID_CLIENT.
func (p *uiaProvider) clientObject(wp uintptr) uintptr {
	m := p.msaa()
	r := call(pLresultFromObject, uintptr(unsafe.Pointer(&iidAccessible)), wp, uintptr(unsafe.Pointer(m)))
	uiaLog("msaa LresultFromObject -> %#x", r)
	return r
}
