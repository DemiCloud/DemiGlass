package ui

import "image"

// dragIconBGRA scales img to fit a size by size square, keeping its aspect
// ratio, and returns it as premultiplied BGRA bytes (w*h*4): the layout of an
// X11 ARGB32 image, a wl_shm ARGB8888 buffer and a Win32 32-bit DIB on a
// little-endian machine. It returns nil, 0, 0 for a nil or empty image or a
// size below 1.
func dragIconBGRA(img image.Image, size int) (pix []byte, w, h int) {
	if img == nil || size <= 0 {
		return nil, 0, 0
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, 0, 0
	}
	if sw >= sh {
		w, h = size, max(sh*size/sw, 1)
	} else {
		w, h = max(sw*size/sh, 1), size
	}
	pix = make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		sy := b.Min.Y + (2*y+1)*sh/(2*h)
		for x := 0; x < w; x++ {
			sx := b.Min.X + (2*x+1)*sw/(2*w)
			// RGBA returns alpha-premultiplied 16-bit channels.
			r, g, bl, a := img.At(sx, sy).RGBA()
			i := (y*w + x) * 4
			pix[i], pix[i+1], pix[i+2], pix[i+3] = byte(bl>>8), byte(g>>8), byte(r>>8), byte(a>>8)
		}
	}
	return pix, w, h
}
