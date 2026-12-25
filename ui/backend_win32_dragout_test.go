//go:build windows

package ui

import (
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
