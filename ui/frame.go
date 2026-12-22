package ui

import (
	"image/color"
	"sync"
)

// FrameFormat is the byte order of the pixels given to Frame.Update.
type FrameFormat uint8

const (
	FrameRGBA FrameFormat = iota // R, G, B, A bytes; alpha is used
	FrameXRGB                    // B, G, R, X bytes (a little-endian 0x00RRGGBB word); opaque
)

// Frame is a fixed-size picture the app rewrites as often as it likes, such
// as a video or an emulated screen. Unlike Canvas.Image it never allocates
// per update. Update may be called from any goroutine; Canvas.Frame draws it.
// A Frame belongs to one App.
type Frame struct {
	w, h  int32
	mu    sync.Mutex
	pix   []byte // w*h*4, R, G, B, A
	dirty bool
	rn    *renderer
	tex   *texture
}

// NewFrame makes a w by h frame, black and transparent until Update.
func NewFrame(w, h int) *Frame {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return &Frame{w: int32(w), h: int32(h), pix: make([]byte, w*h*4), dirty: true}
}

// Size returns the frame's width and height in pixels.
func (f *Frame) Size() (w, h int) { return int(f.w), int(f.h) }

// Update replaces the picture with pix, rows stride bytes apart (0: tightly
// packed). It copies, so pix may be reused at once.
func (f *Frame) Update(pix []byte, stride int, format FrameFormat) {
	w, h := int(f.w), int(f.h)
	if stride <= 0 {
		stride = w * 4
	}
	if len(pix) < stride*(h-1)+w*4 {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for y := 0; y < h; y++ {
		src, dst := pix[y*stride:y*stride+w*4], f.pix[y*w*4:(y+1)*w*4]
		if format == FrameXRGB {
			for x := 0; x < len(src); x += 4 {
				dst[x], dst[x+1], dst[x+2], dst[x+3] = src[x+2], src[x+1], src[x], 255
			}
		} else {
			copy(dst, src)
		}
	}
	f.dirty = true
}

// Close releases the frame's picture memory held by the display.
func (f *Frame) Close() {
	if f.rn != nil && f.tex != nil {
		f.rn.pnt.free(f.tex.img)
	}
	f.rn, f.tex = nil, nil
}

// FrameOpts are the options of Canvas.Frame.
type FrameOpts struct {
	Nearest bool // scale with hard pixels, else smoothly
}

// Frame draws f scaled to fit r, keeping its aspect ratio and centred. A
// terminal draws nothing; check Cells and fall back to text.
func (c *Canvas) Frame(f *Frame, r Rect, o FrameOpts) {
	rn := &c.a.rd
	if f == nil || rn.cell || r.W <= 0 || r.H <= 0 {
		return
	}
	f.mu.Lock()
	if f.tex == nil {
		if id := rn.pnt.newImage(f.w, f.h); id != 0 {
			f.rn = rn
			f.tex = &texture{img: id, w: f.w, h: f.h, mod: color.NRGBA{255, 255, 255, 255}}
			f.dirty = true
		}
	}
	if f.tex != nil && f.dirty {
		rn.pnt.update(f.tex.img, f.pix, int(f.w)*4)
		f.dirty = false
	}
	f.mu.Unlock()
	if f.tex == nil {
		return
	}
	f.tex.used = rn.frame
	w, h := r.W, r.W*f.h/f.w
	if h > r.H {
		w, h = r.H*f.w/f.h, r.H
	}
	rn.pnt.draw(f.tex.img, nil, Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, f.tex.mod, !o.Nearest)
}
