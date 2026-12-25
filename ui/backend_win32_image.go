//go:build windows

package ui

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/png"
	"unsafe"
)

var _ imageClip = (*win32Backend)(nil)

const cfDIB = 8

var (
	pGlobalSize = kernel32.NewProc("GlobalSize")
	// cfPNG is the "PNG" format browsers, Office and most editors use for an
	// image with alpha; 0 if the system will not register it.
	cfPNG = registerFormat("PNG")
)

// setClipboardImage puts img on the clipboard as PNG, with a plain DIB for
// programs that only know that.
func (b *win32Backend) setClipboardImage(img image.Image) {
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil || !b.openClipboard() {
		return
	}
	defer call(pCloseClipboard)
	call(pEmptyClipboard)
	if cfPNG != 0 {
		setClipData(uintptr(cfPNG), buf.Bytes())
	}
	setClipData(cfDIB, encodeDIB(img))
}

// setClipData hands the clipboard a copy of data in a format.
func setClipData(format uintptr, data []byte) {
	h := call(pGlobalAlloc, gmemMove, uintptr(len(data)))
	if h == 0 {
		return
	}
	p := call(pGlobalLock, h)
	if p == 0 {
		call(pGlobalFree, h)
		return
	}
	copy(unsafe.Slice((*byte)(ptr(p)), len(data)), data)
	call(pGlobalUnlock, h)
	if call(pSetClipboardData, format, h) == 0 {
		call(pGlobalFree, h)
	}
}

// clipData is a copy of the clipboard's data in a format, or nil. The
// clipboard must be open.
func clipData(format uintptr) []byte {
	h := call(pGetClipboardData, format)
	if h == 0 {
		return nil
	}
	n := call(pGlobalSize, h)
	p := call(pGlobalLock, h)
	if p == 0 {
		return nil
	}
	defer call(pGlobalUnlock, h)
	return append([]byte(nil), unsafe.Slice((*byte)(ptr(p)), n)...)
}

// clipboardImage is the clipboard's image, or nil if it holds none.
func (b *win32Backend) clipboardImage() image.Image {
	if !b.openClipboard() {
		return nil
	}
	defer call(pCloseClipboard)
	if cfPNG != 0 {
		if d := clipData(uintptr(cfPNG)); d != nil {
			if img, err := png.Decode(bytes.NewReader(d)); err == nil {
				return img
			}
		}
	}
	return decodeDIB(clipData(cfDIB))
}

// encodeDIB is img as a bottom-up 32-bit BI_RGB device independent bitmap.
func encodeDIB(img image.Image) []byte {
	r := img.Bounds()
	w, h := r.Dx(), r.Dy()
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(src, src.Bounds(), img, r.Min, draw.Src)
	out := make([]byte, 40+w*h*4)
	binary.LittleEndian.PutUint32(out[0:], 40)
	binary.LittleEndian.PutUint32(out[4:], uint32(w))
	binary.LittleEndian.PutUint32(out[8:], uint32(h))
	binary.LittleEndian.PutUint16(out[12:], 1)
	binary.LittleEndian.PutUint16(out[14:], 32)
	binary.LittleEndian.PutUint32(out[20:], uint32(w*h*4))
	for y := 0; y < h; y++ {
		row := src.Pix[y*src.Stride : y*src.Stride+w*4]
		dst := out[40+(h-1-y)*w*4:]
		for x := 0; x < w*4; x += 4 {
			dst[x], dst[x+1], dst[x+2], dst[x+3] = row[x+2], row[x+1], row[x], row[x+3]
		}
	}
	return out
}

// decodeDIB reads a 24 or 32-bit uncompressed device independent bitmap; nil
// for anything else. A 32-bit bitmap with no alpha anywhere is opaque.
func decodeDIB(d []byte) image.Image {
	if len(d) < 40 {
		return nil
	}
	hdr := int(binary.LittleEndian.Uint32(d[0:]))
	w := int(int32(binary.LittleEndian.Uint32(d[4:])))
	h := int(int32(binary.LittleEndian.Uint32(d[8:])))
	bpp := int(binary.LittleEndian.Uint16(d[14:]))
	comp := binary.LittleEndian.Uint32(d[16:])
	clrUsed := binary.LittleEndian.Uint32(d[32:])
	topDown := h < 0
	if topDown {
		h = -h
	}
	if hdr < 40 || w <= 0 || h <= 0 || w > 1<<15 || h > 1<<15 || (bpp != 24 && bpp != 32) ||
		(comp != 0 && comp != 3) || clrUsed != 0 {
		return nil
	}
	off := hdr
	if comp == 3 && hdr == 40 {
		off += 12 // the three colour masks; the usual BGR layout is assumed
	}
	stride := (w*bpp + 31) / 32 * 4
	if off+stride*h > len(d) {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	alpha := false
	for y := 0; y < h; y++ {
		sy := y
		if !topDown {
			sy = h - 1 - y
		}
		row := d[off+sy*stride:]
		for x := 0; x < w; x++ {
			o := img.Pix[y*img.Stride+x*4:]
			if bpp == 24 {
				o[0], o[1], o[2], o[3] = row[x*3+2], row[x*3+1], row[x*3], 255
				continue
			}
			o[0], o[1], o[2], o[3] = row[x*4+2], row[x*4+1], row[x*4], row[x*4+3]
			alpha = alpha || o[3] != 0
		}
	}
	if bpp == 32 && !alpha {
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	return img
}
