//go:build windows

package ui

import (
	"os"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	hrFalse   = 1          // S_FALSE
	hrNotImpl = 0x80004001 // E_NOTIMPL
)

// OLE drop target: files and text dragged in from other applications, with
// hover. WM_DROPFILES stays as the fallback if OLE cannot start.

var (
	ole32             = windows.NewLazySystemDLL("ole32.dll")
	pOleInitialize    = ole32.NewProc("OleInitialize")
	pRegisterDragDrop = ole32.NewProc("RegisterDragDrop")
	pRevokeDragDrop   = ole32.NewProc("RevokeDragDrop")
	pReleaseStgMedium = ole32.NewProc("ReleaseStgMedium")

	pRegisterClipboardFormat = windows.NewLazySystemDLL("user32.dll").NewProc("RegisterClipboardFormatW")
	// cfURL is the "UniformResourceLocatorW" format browsers put on a dragged
	// link; it is 0 if the system will not register it.
	cfURL = registerFormat("UniformResourceLocatorW")
	// cfFileDesc and cfFileContents are the virtual files a browser offers for a
	// dragged image: a descriptor list, and the bytes of each file.
	cfFileDesc     = registerFormat("FileGroupDescriptorW")
	cfFileContents = registerFormat("FileContents")
)

func registerFormat(name string) uint16 {
	p, _ := windows.UTF16PtrFromString(name)
	r, _, _ := pRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(p)))
	return uint16(r)
}

const (
	cfUnicodeText = 13
	cfHDrop       = 15
	tymedHGlobal  = 1
	dvAspect      = 1
	dropEffectCpy = 1
)

// formatEtc is FORMATETC.
type formatEtc struct {
	cf     uint16
	ptd    uintptr
	aspect uint32
	index  int32
	tymed  uint32
}

// stgMedium is STGMEDIUM.
type stgMedium struct {
	tymed uint32
	h     uintptr
	unk   uintptr
}

var iidDropTarget = comGUID{0x00000122, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}

// dropObj is the COM object: its first word is the vtable.
type dropObj struct {
	vt    uintptr
	b     *win32Backend
	hwnd  uintptr
	have  DropKind // what the drag over the window carries
	files []string // its paths, read as it entered
	text  string   // its text, read as it entered, if it carries files too
	tmps  []string // folders of dropped virtual files; removed with the window
}

var (
	dropMu     sync.Mutex
	dropByPtr  = map[uintptr]*dropObj{}
	dropOnce   sync.Once
	dropVtable []uintptr
)

func dropSelf(this uintptr) *dropObj {
	dropMu.Lock()
	defer dropMu.Unlock()
	return dropByPtr[this]
}

// registerDrop makes the window take drags from other applications. It
// reports false when OLE is not available; WM_DROPFILES still works then.
func (b *win32Backend) registerDrop(hwnd uintptr) bool {
	dropOnce.Do(initDrop)
	if int32(call(pOleInitialize, 0)) < 0 {
		return false
	}
	o := &dropObj{vt: uintptr(unsafe.Pointer(&dropVtable[0])), b: b, hwnd: hwnd}
	p := uintptr(unsafe.Pointer(o))
	dropMu.Lock()
	dropByPtr[p] = o
	dropMu.Unlock()
	if int32(call(pRegisterDragDrop, hwnd, p)) < 0 {
		dropMu.Lock()
		delete(dropByPtr, p)
		dropMu.Unlock()
		return false
	}
	b.drop = o
	return true
}

// revokeDrop undoes registerDrop.
func (b *win32Backend) revokeDrop(hwnd uintptr) {
	o := b.drop
	if o == nil {
		return
	}
	b.drop = nil
	for _, d := range o.tmps {
		_ = os.RemoveAll(d)
	}
	call(pRevokeDragDrop, hwnd)
	dropMu.Lock()
	delete(dropByPtr, uintptr(unsafe.Pointer(o)))
	dropMu.Unlock()
}

// vcall calls method i of the COM object obj.
func vcall(obj uintptr, i int, args ...uintptr) uintptr {
	vt := *(*uintptr)(comPtr(obj))
	fn := *(*uintptr)(comPtr(vt + uintptr(i)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

func dataHas(obj uintptr, cf uint16) bool { return dataHasAt(obj, cf, -1, tymedHGlobal) }

func dataHasAt(obj uintptr, cf uint16, index int32, tymed uint32) bool {
	f := formatEtc{cf: cf, aspect: dvAspect, index: index, tymed: tymed}
	return vcall(obj, 5, uintptr(unsafe.Pointer(&f))) == hrOK // QueryGetData
}

// dataKinds is what the IDataObject carries.
func dataKinds(obj uintptr) DropKind {
	var k DropKind
	if dataHas(obj, cfHDrop) || len(virtualFiles(obj)) > 0 {
		k |= DropFiles
	}
	if dataHas(obj, cfUnicodeText) || (cfURL != 0 && dataHas(obj, cfURL)) {
		k |= DropText
	}
	return k
}

// dataGet fetches format cf; the caller releases the medium.
func dataGet(obj uintptr, cf uint16) (stgMedium, bool) {
	return dataGetAt(obj, cf, -1, tymedHGlobal)
}

func dataGetAt(obj uintptr, cf uint16, index int32, tymed uint32) (stgMedium, bool) {
	// Heap blocks: the callee may grow this goroutine's stack and move a local.
	f := &formatEtc{cf: cf, aspect: dvAspect, index: index, tymed: tymed}
	m := &stgMedium{}
	dataSink = [2]any{f, m}
	if vcall(obj, 3, uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(m))) != hrOK { // GetData
		return *m, false
	}
	return *m, m.h != 0
}

var dataSink [2]any //nolint:unused // written only: keeps dataGet's blocks on the heap

// hdropFiles reads the paths of an HDROP.
func hdropFiles(h uintptr) []string {
	n := call(pDragQueryFile, h, 0xFFFFFFFF, 0, 0)
	var files []string
	for i := uintptr(0); i < n; i++ {
		l := call(pDragQueryFile, h, i, 0, 0)
		u := make([]uint16, l+1)
		call(pDragQueryFile, h, i, uintptr(unsafe.Pointer(&u[0])), l+1)
		files = append(files, windows.UTF16ToString(u))
	}
	return files
}

// client turns a screen point into the window's client coordinates.
func (o *dropObj) client(x, y int32) (int32, int32) {
	p := struct{ x, y int32 }{x, y}
	call(pScreenToClient, o.hwnd, uintptr(unsafe.Pointer(&p)))
	return p.x, p.y
}

// peekFiles reads the paths a drag carries as it enters, so a zone's Accept
// can judge them while the drag hovers.
func peekFiles(data uintptr, k DropKind) []string {
	if k&DropFiles == 0 {
		return nil
	}
	m, ok := dataGet(data, cfHDrop)
	if !ok { // virtual files: only their names are known until the drop
		var names []string
		for _, v := range virtualFiles(data) {
			names = append(names, v.name)
		}
		return names
	}
	files := hdropFiles(m.h)
	call(pReleaseStgMedium, uintptr(unsafe.Pointer(&m)))
	return files
}

// winEffect is the DROPEFFECT the application last asked for.
func (b *win32Backend) winEffect() uintptr {
	switch DropEffect(b.dropEff.Load()) {
	case DropMove:
		return 2
	case dropNone:
		return 0
	}
	return dropEffectCpy
}

// setDropEffect records what a drop over the window would do.
func (b *win32Backend) setDropEffect(e DropEffect) { b.dropEff.Store(uint32(e)) }

func setEffect(p, v uintptr) {
	if p != 0 {
		*(*uint32)(comPtr(p)) = uint32(v)
	}
}

// hover reports the drag at a client point, and takes it if it carries
// something.
func (o *dropObj) hover(x, y int32, eff uintptr) uintptr {
	if o.have == 0 {
		setEffect(eff, 0)
		return hrOK
	}
	o.b.push(Event{Kind: eventDragOver, drop: o.have, X: x, Y: y, Files: o.files, Text: o.text})
	setEffect(eff, o.b.winEffect())
	return hrOK
}

// take reads the dropped data and hands it to the window.
func (o *dropObj) take(data uintptr, x, y int32, eff uintptr) uintptr {
	o.have = 0
	setEffect(eff, 0)
	if m, ok := dataGet(data, cfHDrop); ok {
		files := hdropFiles(m.h)
		call(pReleaseStgMedium, uintptr(unsafe.Pointer(&m)))
		if len(files) > 0 {
			o.b.push(Event{Kind: EventDropFile, X: x, Y: y, Files: files})
			setEffect(eff, o.b.winEffect())
			return hrOK
		}
	}
	if files := o.saveVirtual(data); len(files) > 0 {
		// The link text rides along: the zone, or the page, picks what it wants.
		o.b.push(Event{Kind: EventDropFile, X: x, Y: y, Files: files, Text: readText(data)})
		setEffect(eff, o.b.winEffect())
		return hrOK
	}
	if s := readText(data); s != "" {
		o.b.push(Event{Kind: EventDropText, X: x, Y: y, Text: s})
		setEffect(eff, o.b.winEffect())
	}
	return hrOK
}

// readText reads the text a drag carries: plain text, else a link's URL.
func readText(data uintptr) string {
	cf := uint16(cfUnicodeText)
	if !dataHas(data, cfUnicodeText) && cfURL != 0 {
		cf = cfURL
	}
	m, ok := dataGet(data, cf)
	if !ok {
		return ""
	}
	var s string
	if p := call(pGlobalLock, m.h); p != 0 {
		s = windows.UTF16PtrToString((*uint16)(comPtr(p)))
		call(pGlobalUnlock, m.h)
	}
	call(pReleaseStgMedium, uintptr(unsafe.Pointer(&m)))
	return s
}

func initDrop() {
	// A POINTL argument is one 64-bit word on 64-bit Windows, two words on
	// 32-bit. xy gives the x and y of the words that carry it.
	var enter, over, drop uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		xy := func(pt uintptr) (int32, int32) { return int32(uint32(pt)), int32(uint32(pt >> 32)) }
		enter = windows.NewCallback(func(this, data, keys, pt, eff uintptr) uintptr {
			o := dropSelf(this)
			if o == nil {
				return hrOK
			}
			o.have = dataKinds(data)
			o.files, o.text = peekFiles(data, o.have), ""
			if o.have == DropFiles|DropText { // a browser's image: the link too, for Accept
				o.text = readText(data)
			}
			o.b.dropEff.Store(uint32(DropCopy))
			x, y := xy(pt)
			x, y = o.client(x, y)
			return o.hover(x, y, eff)
		})
		over = windows.NewCallback(func(this, keys, pt, eff uintptr) uintptr {
			o := dropSelf(this)
			if o == nil {
				return hrOK
			}
			x, y := xy(pt)
			x, y = o.client(x, y)
			return o.hover(x, y, eff)
		})
		drop = windows.NewCallback(func(this, data, keys, pt, eff uintptr) uintptr {
			o := dropSelf(this)
			if o == nil {
				return hrOK
			}
			x, y := xy(pt)
			x, y = o.client(x, y)
			return o.take(data, x, y, eff)
		})
	} else {
		enter = windows.NewCallback(func(this, data, keys, px, py, eff uintptr) uintptr {
			o := dropSelf(this)
			if o == nil {
				return hrOK
			}
			o.have = dataKinds(data)
			o.files, o.text = peekFiles(data, o.have), ""
			if o.have == DropFiles|DropText { // a browser's image: the link too, for Accept
				o.text = readText(data)
			}
			o.b.dropEff.Store(uint32(DropCopy))
			x, y := o.client(int32(px), int32(py))
			return o.hover(x, y, eff)
		})
		over = windows.NewCallback(func(this, keys, px, py, eff uintptr) uintptr {
			o := dropSelf(this)
			if o == nil {
				return hrOK
			}
			x, y := o.client(int32(px), int32(py))
			return o.hover(x, y, eff)
		})
		drop = windows.NewCallback(func(this, data, keys, px, py, eff uintptr) uintptr {
			o := dropSelf(this)
			if o == nil {
				return hrOK
			}
			x, y := o.client(int32(px), int32(py))
			return o.take(data, x, y, eff)
		})
	}
	dropVtable = []uintptr{
		windows.NewCallback(func(this, riid, out uintptr) uintptr { // QueryInterface
			g := guidAt(riid)
			if dropSelf(this) == nil || (g != iidUnknown && g != iidDropTarget) {
				comPut(out, 0)
				return hrNoInterface
			}
			comPut(out, this)
			return hrOK
		}),
		windows.NewCallback(func(this uintptr) uintptr { return 2 }), // AddRef: the backend owns the object
		windows.NewCallback(func(this uintptr) uintptr { return 1 }), // Release
		enter,
		over,
		windows.NewCallback(func(this uintptr) uintptr { // DragLeave
			if o := dropSelf(this); o != nil {
				o.have = 0
				o.b.push(Event{Kind: eventDragLeave})
			}
			return hrOK
		}),
		drop,
	}
}
