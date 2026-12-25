//go:build windows

package ui

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// OLE drag source: a DragSource drag carrying files or text, handed to the
// system when the pointer leaves the window. DoDragDrop runs its own modal
// loop on this thread and returns when the button is released or Esc ends it.

var (
	pDoDragDrop          = ole32.NewProc("DoDragDrop")
	pSHCreateStdEnumFmtE = windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateStdEnumFmtEtc")
)

const (
	hrDragDrop      = 0x00040100 // DRAGDROP_S_DROP
	hrDragCancel    = 0x00040101 // DRAGDROP_S_CANCEL
	hrUseDefCursors = 0x00040102 // DRAGDROP_S_USEDEFAULTCURSORS
	hrFormatEtc     = 0x80040064 // DV_E_FORMATETC
	hrNoImpl        = 0x80004001 // E_NOTIMPL
	hrAdviseNoSup   = 0x80040003 // OLE_E_ADVISENOTSUPPORTED
	mkLButton       = 1
	tymedIStream    = 4
)

var (
	iidDataObject = comGUID{0x0000010E, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidDropSource = comGUID{0x00000121, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// dragObj is both COM objects of one drag: the data (vt) and the source (vs).
// Each starts with its vtable word, so a pointer to either is a COM pointer.
type dragObj struct {
	vt    uintptr // IDataObject
	vs    uintptr // IDropSource; must follow vt
	files []string
	text  string
	extra map[uint16]uintptr // HGLOBALs the shell stored with SetData (the drag image); owned here
	held  []uintptr          // IUnknowns (streams) the shell stored with SetData; released with extra
}

// freeExtra releases what SetData stored.
func (o *dragObj) freeExtra() {
	for cf, h := range o.extra {
		call(pGlobalFree, h)
		delete(o.extra, cf)
	}
	for _, u := range o.held {
		vcall(u, 2) // Release
	}
	o.held = nil
}

var (
	dragMu      sync.Mutex
	dragByPtr   = map[uintptr]*dragObj{}
	dragOnce    sync.Once
	dragDataVT  []uintptr
	dragSourceV []uintptr
)

func dragSelf(this uintptr) *dragObj {
	dragMu.Lock()
	defer dragMu.Unlock()
	return dragByPtr[this]
}

// formats lists the clipboard formats the drag offers.
func (o *dragObj) formats() []uint16 {
	var f []uint16
	if len(o.files) > 0 {
		f = append(f, cfHDrop)
	}
	if o.text != "" {
		f = append(f, cfUnicodeText)
	}
	return f
}

func (o *dragObj) has(cf uint16) bool {
	for _, f := range o.formats() {
		if f == cf {
			return true
		}
	}
	_, ok := o.extra[cf]
	return ok
}

// global copies b into a new movable global block.
func globalBytes(b []byte) uintptr {
	h := call(pGlobalAlloc, gmemMove, uintptr(len(b)))
	if h == 0 {
		return 0
	}
	p := call(pGlobalLock, h)
	if p == 0 {
		call(pGlobalFree, h)
		return 0
	}
	copy(unsafe.Slice((*byte)(comPtr(p)), len(b)), b)
	call(pGlobalUnlock, h)
	return h
}

// hdropBytes is a DROPFILES block: the header, then the wide paths, each
// NUL-ended, and a final NUL.
func hdropBytes(files []string) []byte {
	var w []uint16
	for _, f := range files {
		u, err := windows.UTF16FromString(f)
		if err != nil {
			continue
		}
		w = append(w, u...)
	}
	w = append(w, 0)
	b := make([]byte, 20+len(w)*2)
	b[0] = 20 // pFiles: where the paths start
	b[16] = 1 // fWide
	for i, c := range w {
		b[20+i*2] = byte(c)
		b[21+i*2] = byte(c >> 8)
	}
	return b
}

func textBytes(s string) []byte {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return nil
	}
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[i*2] = byte(c)
		b[i*2+1] = byte(c >> 8)
	}
	return b
}

func initDrag() {
	dragDataVT = []uintptr{
		windows.NewCallback(func(this, riid, out uintptr) uintptr { // QueryInterface
			g := guidAt(riid)
			if dragSelf(this) == nil || (g != iidUnknown && g != iidDataObject) {
				comPut(out, 0)
				return hrNoInterface
			}
			comPut(out, this)
			return hrOK
		}),
		windows.NewCallback(func(this uintptr) uintptr { return 2 }), // AddRef: DoDragDrop's caller owns the object
		windows.NewCallback(func(this uintptr) uintptr { return 1 }), // Release
		windows.NewCallback(func(this, fe, med uintptr) uintptr { // GetData
			o := dragSelf(this)
			if o == nil || fe == 0 || med == 0 {
				return hrFormatEtc
			}
			f := (*formatEtc)(comPtr(fe))
			if f.tymed&tymedHGlobal == 0 || !o.has(f.cf) {
				return hrFormatEtc
			}
			var h uintptr
			if s, ok := o.extra[f.cf]; ok {
				if p := call(pGlobalLock, s); p != 0 {
					n := call(pGlobalSize, s)
					h = globalBytes(append([]byte(nil), unsafe.Slice((*byte)(comPtr(p)), n)...))
					call(pGlobalUnlock, s)
				}
			} else if f.cf == cfHDrop {
				h = globalBytes(hdropBytes(o.files))
			} else {
				h = globalBytes(textBytes(o.text))
			}
			if h == 0 {
				return hrFormatEtc
			}
			*(*stgMedium)(comPtr(med)) = stgMedium{tymed: tymedHGlobal, h: h}
			return hrOK
		}),
		windows.NewCallback(func(this, fe, med uintptr) uintptr { return hrNoImpl }), // GetDataHere
		windows.NewCallback(func(this, fe uintptr) uintptr { // QueryGetData
			o := dragSelf(this)
			if o == nil || fe == 0 {
				return hrFormatEtc
			}
			f := (*formatEtc)(comPtr(fe))
			if f.tymed&tymedHGlobal == 0 || f.aspect != dvAspect || !o.has(f.cf) {
				return hrFormatEtc
			}
			return hrOK
		}),
		windows.NewCallback(func(this, in, out uintptr) uintptr { return hrNoImpl }), // GetCanonicalFormatEtc
		windows.NewCallback(func(this, fe, med, rel uintptr) uintptr { // SetData: the shell's drag image
			o := dragSelf(this)
			if o == nil || fe == 0 || med == 0 || rel == 0 {
				return hrNoImpl
			}
			f := (*formatEtc)(comPtr(fe))
			m := (*stgMedium)(comPtr(med))
			if m.tymed == tymedIStream && m.h != 0 { // keep the stream; the data object never serves it
				o.held = append(o.held, m.h)
				return hrOK
			}
			if m.tymed != tymedHGlobal || m.h == 0 || f.tymed&tymedHGlobal == 0 {
				return hrNoImpl
			}
			if o.extra == nil {
				o.extra = map[uint16]uintptr{}
			}
			if old, ok := o.extra[f.cf]; ok {
				call(pGlobalFree, old)
			}
			o.extra[f.cf] = m.h
			return hrOK
		}),
		windows.NewCallback(func(this, dir, out uintptr) uintptr { // EnumFormatEtc
			o := dragSelf(this)
			if o == nil || dir != 1 { // DATADIR_GET only
				return hrNoImpl
			}
			fs := o.formats()
			list := make([]formatEtc, len(fs))
			for i, cf := range fs {
				list[i] = formatEtc{cf: cf, aspect: dvAspect, index: -1, tymed: tymedHGlobal}
			}
			return call(pSHCreateStdEnumFmtE, uintptr(len(list)), uintptr(unsafe.Pointer(&list[0])), out)
		}),
		windows.NewCallback(func(this, fe, adv, sink, conn uintptr) uintptr { return hrAdviseNoSup }), // DAdvise
		windows.NewCallback(func(this, conn uintptr) uintptr { return hrAdviseNoSup }),                // DUnadvise
		windows.NewCallback(func(this, out uintptr) uintptr { return hrAdviseNoSup }),                 // EnumDAdvise
	}
	dragSourceV = []uintptr{
		windows.NewCallback(func(this, riid, out uintptr) uintptr { // QueryInterface
			g := guidAt(riid)
			if g != iidUnknown && g != iidDropSource {
				comPut(out, 0)
				return hrNoInterface
			}
			comPut(out, this)
			return hrOK
		}),
		windows.NewCallback(func(this uintptr) uintptr { return 2 }),
		windows.NewCallback(func(this uintptr) uintptr { return 1 }),
		windows.NewCallback(func(this, esc, keys uintptr) uintptr { // QueryContinueDrag
			switch {
			case esc != 0:
				return hrDragCancel
			case keys&mkLButton == 0:
				return hrDragDrop
			}
			return hrOK
		}),
		windows.NewCallback(func(this, eff uintptr) uintptr { return hrUseDefCursors }), // GiveFeedback
	}
}

// dragOut hands the drag to the system. It returns when the drag ends, and
// reports false if it could not start.
func (b *win32Backend) dragOut(d DragData) bool {
	if len(d.Files) == 0 && d.Text == "" {
		return false
	}
	dragOnce.Do(initDrag)
	if int32(call(pOleInitialize, 0)) < 0 {
		return false
	}
	o := &dragObj{files: d.Files, text: d.Text}
	o.vt = uintptr(unsafe.Pointer(&dragDataVT[0]))
	o.vs = uintptr(unsafe.Pointer(&dragSourceV[0]))
	data := uintptr(unsafe.Pointer(o))
	src := uintptr(unsafe.Pointer(&o.vs))
	dragMu.Lock()
	dragByPtr[data] = o
	dragMu.Unlock()
	defer func() {
		dragMu.Lock()
		delete(dragByPtr, data)
		dragMu.Unlock()
		o.freeExtra()
	}()

	applyDragImage(data, d.Image, b.dpi())
	call(pReleaseCapture) // DoDragDrop takes the mouse itself
	b.down = 0
	var eff uint32
	hr := int32(call(pDoDragDrop, data, src, dropEffectCpy, uintptr(unsafe.Pointer(&eff))))
	return hr >= 0
}

var _ dragOuter = (*win32Backend)(nil)
