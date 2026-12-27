//go:build windows

package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// fakeData is an IDataObject holding files, or text.
type fakeData struct {
	vt    uintptr
	files []string
	text  string
	vname string // a virtual file, as a browser offers a dragged image
	vdata []byte
}

var fakeVtable []uintptr

func (f *fakeData) has(cf uint16) bool {
	return (cf == cfHDrop && len(f.files) > 0) || (cf == cfUnicodeText && f.text != "") ||
		(f.vname != "" && (cf == cfFileDesc || cf == cfFileContents))
}

func initFakeData() {
	nop := windows.NewCallback(func(this uintptr) uintptr { return hrNotImpl })
	self := func(this uintptr) *fakeData { return (*fakeData)(comPtr(this)) }
	fakeVtable = []uintptr{
		windows.NewCallback(func(this, riid, out uintptr) uintptr { comPut(out, this); return hrOK }),
		windows.NewCallback(func(this uintptr) uintptr { return 2 }),
		windows.NewCallback(func(this uintptr) uintptr { return 1 }),
		windows.NewCallback(func(this, fe, med uintptr) uintptr { // GetData
			f := self(this)
			cf := (*formatEtc)(comPtr(fe)).cf
			if !f.has(cf) {
				return hrNotImpl
			}
			var u []uint16
			var head int
			if f.vname != "" && (cf == cfFileDesc || cf == cfFileContents) {
				var b []byte
				if cf == cfFileContents {
					b = f.vdata
				} else {
					b = make([]byte, 4+descSize)
					b[0] = 1
					n, _ := windows.UTF16FromString(f.vname)
					copy(unsafe.Slice((*uint16)(unsafe.Pointer(&b[4+descNameOff])), len(n)), n)
				}
				h := call(pGlobalAlloc, gmemMove, uintptr(len(b)))
				copy(unsafe.Slice((*byte)(comPtr(call(pGlobalLock, h))), len(b)), b)
				call(pGlobalUnlock, h)
				*(*stgMedium)(comPtr(med)) = stgMedium{tymed: tymedHGlobal, h: h}
				return hrOK
			}
			if cf == cfHDrop {
				head = 20
				for _, p := range f.files {
					w, _ := windows.UTF16FromString(p)
					u = append(u, w...)
				}
				u = append(u, 0)
			} else {
				u, _ = windows.UTF16FromString(f.text)
			}
			h := call(pGlobalAlloc, gmemMove, uintptr(head+len(u)*2))
			p := call(pGlobalLock, h)
			if head > 0 {
				*(*uint32)(comPtr(p)) = uint32(head) // pFiles
				*(*int32)(comPtr(p + 16)) = 1        // fWide
			}
			copy(unsafe.Slice((*uint16)(comPtr(p+uintptr(head))), len(u)), u)
			call(pGlobalUnlock, h)
			*(*stgMedium)(comPtr(med)) = stgMedium{tymed: tymedHGlobal, h: h}
			return hrOK
		}),
		nop,
		windows.NewCallback(func(this, fe uintptr) uintptr { // QueryGetData
			if self(this).has((*formatEtc)(comPtr(fe)).cf) {
				return hrOK
			}
			return hrFalse
		}),
		nop, nop, nop, nop, nop, nop,
	}
}

// The OLE drop target reports hover and drop positions in client pixels, and
// reads files and text from the data object.
func TestWin32DropTarget(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w := &win32Backend{}
	b := newSoftBackend(w)
	if err := b.open(windowOpts{title: "drop", size: Size{200, 100}, minSize: Size{100, 50}}); err != nil {
		t.Fatal(err)
	}
	defer b.close()
	if w.drop == nil {
		t.Skip("OLE drop target not registered")
	}
	initFakeData()
	target := uintptr(unsafe.Pointer(w.drop))
	hw := w.hwnd.Load()
	origin := struct{ x, y int32 }{} // the screen point of client (0, 0), negated
	call(pScreenToClient, hw, uintptr(unsafe.Pointer(&origin)))
	pt := func(x, y int32) uintptr { // client to screen, packed as a POINTL
		return uintptr(uint32(x-origin.x)) | uintptr(uint32(y-origin.y))<<32
	}
	var eff uint32
	enter := func(d *fakeData) {
		d.vt = uintptr(unsafe.Pointer(&fakeVtable[0]))
		w.events = w.events[:0]
		if vcall(target, 3, uintptr(unsafe.Pointer(d)), 0, pt(12, 34), uintptr(unsafe.Pointer(&eff))) != hrOK { // DragEnter
			t.Fatal("DragEnter failed")
		}
	}

	files := &fakeData{files: []string{`C:\a\one.txt`, `C:\b.txt`}}
	enter(files)
	if len(w.events) != 1 || w.events[0].Kind != eventDragOver || w.events[0].drop != DropFiles ||
		w.events[0].X != 12 || w.events[0].Y != 34 || eff != dropEffectCpy {
		t.Fatalf("enter: %+v effect %d", w.events, eff)
	}
	vcall(target, 4, 0, pt(20, 30), uintptr(unsafe.Pointer(&eff))) // DragOver
	if e := w.events[len(w.events)-1]; e.Kind != eventDragOver || e.X != 20 || e.Y != 30 {
		t.Fatalf("over: %+v", e)
	}
	vcall(target, 5) // DragLeave
	if e := w.events[len(w.events)-1]; e.Kind != eventDragLeave {
		t.Fatalf("leave: %+v", e)
	}
	enter(files)
	w.events = w.events[:0]
	vcall(target, 6, uintptr(unsafe.Pointer(files)), 0, pt(5, 6), uintptr(unsafe.Pointer(&eff))) // Drop
	if len(w.events) != 1 || w.events[0].Kind != EventDropFile || w.events[0].X != 5 || w.events[0].Y != 6 ||
		!slices.Equal(w.events[0].Files, files.files) {
		t.Fatalf("drop files: %+v", w.events)
	}

	text := &fakeData{text: "hello"}
	enter(text)
	if w.events[0].drop != DropText {
		t.Fatalf("text hover: %+v", w.events[0])
	}
	w.events = w.events[:0]
	vcall(target, 6, uintptr(unsafe.Pointer(text)), 0, pt(7, 8), uintptr(unsafe.Pointer(&eff)))
	if len(w.events) != 1 || w.events[0].Kind != EventDropText || w.events[0].Text != "hello" {
		t.Fatalf("drop text: %+v", w.events)
	}

	// A browser's dragged image arrives as a virtual file: saved, and delivered
	// as a path, ahead of the link text that rides along.
	img := &fakeData{text: "https://example.com/page", vname: "pic.png", vdata: []byte("\x89PNGdata")}
	enter(img)
	if w.events[0].drop&DropFiles == 0 || len(w.events[0].Files) != 1 || w.events[0].Files[0] != "pic.png" ||
		w.events[0].Text != "https://example.com/page" {
		t.Fatalf("image hover: %+v", w.events[0])
	}
	w.events = w.events[:0]
	vcall(target, 6, uintptr(unsafe.Pointer(img)), 0, pt(1, 2), uintptr(unsafe.Pointer(&eff)))
	if len(w.events) != 1 || w.events[0].Kind != EventDropFile || len(w.events[0].Files) != 1 ||
		w.events[0].Text != "https://example.com/page" {
		t.Fatalf("drop image: %+v", w.events)
	}
	got, err := os.ReadFile(w.events[0].Files[0])
	if err != nil || string(got) != "\x89PNGdata" || filepath.Base(w.events[0].Files[0]) != "pic.png" {
		t.Fatalf("saved image: %q %v", got, err)
	}
}

func TestDataURIImage(t *testing.T) {
	v, ok := dataURI("data:image/png;base64,aGk=")
	if !ok || v.name != "image.png" || string(v.data) != "hi" {
		t.Fatalf("%+v %v", v, ok)
	}
	if _, ok := dataURI("data:text/plain,hi"); ok {
		t.Fatal("took a non-image")
	}
}
