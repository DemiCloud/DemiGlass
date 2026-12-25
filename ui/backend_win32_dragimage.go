//go:build windows

package ui

import (
	"image"
	"unsafe"
)

// Drag image: the shell's IDragSourceHelper draws a bitmap beside the pointer
// during DoDragDrop. It stores the image on the drag's IDataObject through
// SetData, so the data object keeps what it is given.

var pCoCreateInstance = ole32.NewProc("CoCreateInstance")

var (
	clsidDragDropHelper = comGUID{0x4657278A, 0x411B, 0x11D2, [8]byte{0x83, 0x9A, 0x00, 0xC0, 0x4F, 0xD9, 0x18, 0xD0}}
	iidDragSourceHelper = comGUID{0xDE5BF786, 0x477A, 0x11D2, [8]byte{0x83, 0x9D, 0x00, 0xC0, 0x4F, 0xD9, 0x18, 0xD0}}
)

// shDragImage is SHDRAGIMAGE.
type shDragImage struct {
	w, h, x, y int32
	bmp        uintptr
	key        uint32
}

// applyDragImage gives the shell the drag image for the data object data. It
// reports whether the shell took it; false leaves the drag as it was.
func applyDragImage(data uintptr, img image.Image, scale float64) bool {
	if img == nil {
		return false
	}
	pix, w, h := dragIconBGRA(img, int(dragImageSize*scale+0.5))
	if pix == nil {
		return false
	}
	helper := new(uintptr)
	const clsctxInproc = 1
	hr := int32(call(pCoCreateInstance, uintptr(unsafe.Pointer(&clsidDragDropHelper)), 0, clsctxInproc,
		uintptr(unsafe.Pointer(&iidDragSourceHelper)), uintptr(unsafe.Pointer(helper))))
	if hr < 0 || *helper == 0 {
		return false
	}
	hp := *helper
	defer vcall(hp, 2) // Release

	bih := &bitmapInfoHeader{size: 40, width: int32(w), height: int32(h), planes: 1, bitCount: 32} // bottom-up
	var bits uintptr
	bmp := call(pCreateDIBSect, 0, uintptr(unsafe.Pointer(bih)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == 0 {
		if bmp != 0 {
			call(pDeleteObject, bmp)
		}
		return false
	}
	dst := unsafe.Slice((*byte)(ptr(bits)), w*h*4)
	for y := 0; y < h; y++ {
		copy(dst[(h-1-y)*w*4:(h-y)*w*4], pix[y*w*4:(y+1)*w*4])
	}
	di := &shDragImage{w: int32(w), h: int32(h), x: int32(w / 2), y: int32(h / 2), bmp: bmp, key: 0xFFFFFFFF}
	dataSink = [2]any{di, helper} // heap: the shell calls SetData back, which can grow and move the stack
	r := int32(vcall(hp, 3, uintptr(unsafe.Pointer(di)), data))
	if r < 0 { // InitializeFromBitmap
		call(pDeleteObject, bmp) // the helper owns the bitmap only on success
		return false
	}
	return true
}
