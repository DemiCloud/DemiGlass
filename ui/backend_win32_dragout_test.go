//go:build windows

package ui

import (
	"image"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The drag's IDataObject answers GetData and QueryGetData for its formats.
func TestWin32DragOutDataObject(t *testing.T) {
	dragOnce.Do(initDrag)
	o := &dragObj{files: []string{`C:\tmp\a b.txt`, `C:\tmp\c.txt`}, text: "hello"}
	o.vt = uintptr(unsafe.Pointer(&dragDataVT[0]))
	p := uintptr(unsafe.Pointer(o))
	dragMu.Lock()
	dragByPtr[p] = o
	dragMu.Unlock()

	if !dataHas(p, cfHDrop) || !dataHas(p, cfUnicodeText) {
		t.Fatal("QueryGetData must accept HDROP and unicode text")
	}
	if dataHas(p, 2) { // CF_BITMAP
		t.Fatal("QueryGetData accepted a format the drag lacks")
	}
	if got := dataKinds(p); got != DropFiles|DropText {
		t.Fatalf("kinds = %v", got)
	}

	m, ok := dataGet(p, cfHDrop)
	if !ok {
		t.Fatal("GetData(HDROP) failed")
	}
	if got := hdropFiles(m.h); !slices.Equal(got, o.files) {
		t.Fatalf("files = %q", got)
	}
	call(pReleaseStgMedium, uintptr(unsafe.Pointer(&m)))

	m, ok = dataGet(p, cfUnicodeText)
	if !ok {
		t.Fatal("GetData(text) failed")
	}
	s := windows.UTF16PtrToString((*uint16)(comPtr(call(pGlobalLock, m.h))))
	call(pGlobalUnlock, m.h)
	call(pReleaseStgMedium, uintptr(unsafe.Pointer(&m)))
	if s != "hello" {
		t.Fatalf("text = %q", s)
	}

	// The enumerator lists both formats.
	var en uintptr
	if int32(vcall(p, 8, 1, uintptr(unsafe.Pointer(&en)))) < 0 || en == 0 {
		t.Fatal("EnumFormatEtc failed")
	}
	var got []uint16
	for {
		var f formatEtc
		var n uint32
		if vcall(en, 3, 1, uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(&n))) != hrOK {
			break
		}
		got = append(got, f.cf)
	}
	vcall(en, 2)
	if !slices.Equal(got, []uint16{cfHDrop, cfUnicodeText}) {
		t.Fatalf("formats = %v", got)
	}
}

func TestWin32DragOutSource(t *testing.T) {
	dragOnce.Do(initDrag)
	o := &dragObj{text: "x"}
	o.vs = uintptr(unsafe.Pointer(&dragSourceV[0]))
	src := uintptr(unsafe.Pointer(&o.vs))
	for _, c := range []struct{ esc, keys, want uintptr }{
		{1, mkLButton, hrDragCancel},
		{0, 0, hrDragDrop},
		{0, mkLButton, hrOK},
	} {
		if got := vcall(src, 3, c.esc, c.keys); got != c.want {
			t.Fatalf("QueryContinueDrag(%d,%d) = %#x, want %#x", c.esc, c.keys, got, c.want)
		}
	}
}

// SetData keeps a released HGLOBAL, and GetData hands back a copy of it.
func TestWin32DragOutSetData(t *testing.T) {
	dragOnce.Do(initDrag)
	o := &dragObj{text: "x"}
	o.vt = uintptr(unsafe.Pointer(&dragDataVT[0]))
	p := uintptr(unsafe.Pointer(o))
	dragMu.Lock()
	dragByPtr[p] = o
	dragMu.Unlock()
	defer o.freeExtra()

	const cf = 0xC123
	if dataHas(p, cf) {
		t.Fatal("format present before SetData")
	}
	f := formatEtc{cf: cf, aspect: dvAspect, index: -1, tymed: tymedHGlobal}
	m := stgMedium{tymed: tymedHGlobal, h: globalBytes([]byte{1, 2, 3, 4})}
	if vcall(p, 7, uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(&m)), 0) == hrOK {
		t.Fatal("SetData without fRelease must be refused")
	}
	if vcall(p, 7, uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(&m)), 1) != hrOK {
		t.Fatal("SetData failed")
	}
	if !dataHas(p, cf) {
		t.Fatal("stored format not offered")
	}
	g, ok := dataGet(p, cf)
	if !ok {
		t.Fatal("GetData of stored format failed")
	}
	if g.h == m.h {
		t.Fatal("GetData returned the stored handle, not a copy")
	}
	if n := call(pGlobalSize, g.h); n < 4 {
		t.Fatalf("size = %d", n)
	}
	call(pReleaseStgMedium, uintptr(unsafe.Pointer(&g)))
}

// A drag image goes to the shell helper and lands on the data object.
func TestWin32DragOutImage(t *testing.T) {
	dragOnce.Do(initDrag)
	if int32(call(pOleInitialize, 0)) < 0 {
		t.Skip("no OLE")
	}
	o := &dragObj{text: "x"}
	o.vt = uintptr(unsafe.Pointer(&dragDataVT[0]))
	p := uintptr(unsafe.Pointer(o))
	dragMu.Lock()
	dragByPtr[p] = o
	dragMu.Unlock()
	defer o.freeExtra()

	if applyDragImage(p, nil, 1) {
		t.Fatal("a nil image must not start a drag image")
	}
	img := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	for i := range img.Pix {
		img.Pix[i] = 0xFF
	}
	if !applyDragImage(p, img, 1) {
		t.Skip("shell drag helper unavailable")
	}
	if len(o.extra) == 0 {
		t.Fatal("the shell stored no drag image on the data object")
	}
}
