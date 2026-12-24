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

	pre      *texture // the picture enlarged by whole pixels, for FrameOpts.Prescale
	preK     int32    // pre's scale factor
	preDirty bool     // pix changed since pre was built
	prePix   []byte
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
	f.dirty, f.preDirty = true, true
}

// Close releases the frame's picture memory held by the display.
func (f *Frame) Close() {
	if f.rn != nil && f.tex != nil {
		f.rn.pnt.free(f.tex.img)
	}
	if f.rn != nil && f.pre != nil {
		f.rn.pnt.free(f.pre.img)
	}
	f.rn, f.tex, f.pre, f.prePix, f.preK = nil, nil, nil, nil, 0
}

// FrameOpts are the options of Canvas.Frame.
type FrameOpts struct {
	Nearest bool // scale with hard pixels, else smoothly
	// Prescale, with smooth scaling, first enlarges the picture by a whole
	// number with hard pixels and then scales that smoothly, which keeps a
	// low-resolution picture sharp without the uneven pixels of Nearest. It
	// costs memory and a copy per update, and has no effect with Nearest.
	Prescale bool
	// Aspect, when positive, is the width over height the picture is
	// displayed at, for a picture whose pixels are not square (320x200
	// shown as 4:3 is 1.3333). Zero keeps the picture's own ratio.
	Aspect float64
}

// maxPrescale caps the whole-number enlargement of FrameOpts.Prescale.
const maxPrescale = 8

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
	// The size at which the picture is shown, before it is fitted to r.
	dw, dh := float64(f.w), float64(f.h)
	if o.Aspect > 0 {
		dw = dh * o.Aspect
	}
	w, h := r.W, int32(float64(r.W)*dh/dw+0.5)
	if h > r.H {
		w, h = int32(float64(r.H)*dw/dh+0.5), r.H
	}
	dst := Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
	if o.Prescale && !o.Nearest {
		if k := min((w+f.w-1)/f.w, maxPrescale); k > 1 {
			if t := f.prescaled(rn, k); t != nil {
				t.used = rn.frame
				rn.pnt.draw(t.img, nil, dst, f.tex.mod, true)
				return
			}
		}
	}
	rn.pnt.draw(f.tex.img, nil, dst, f.tex.mod, !o.Nearest)
}

// prescaled returns the picture enlarged k times with hard pixels, rebuilding
// it when the picture or k changed, or nil if there is no memory for it.
func (f *Frame) prescaled(rn *renderer, k int32) *texture {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pre == nil || f.preK != k {
		if f.pre != nil {
			rn.pnt.free(f.pre.img)
			f.pre = nil
		}
		id := rn.pnt.newImage(f.w*k, f.h*k)
		if id == 0 {
			return nil
		}
		f.pre = &texture{img: id, w: f.w * k, h: f.h * k, mod: color.NRGBA{255, 255, 255, 255}}
		f.preK, f.preDirty = k, true
		f.prePix = make([]byte, int(f.w*k)*int(f.h*k)*4)
	}
	if f.preDirty {
		w, kk := int(f.w), int(k)
		stride := w * kk * 4
		for y := 0; y < int(f.h); y++ {
			row := f.prePix[y*kk*stride : y*kk*stride+stride]
			for x := 0; x < w; x++ {
				px := f.pix[(y*w+x)*4 : (y*w+x)*4+4]
				for i := 0; i < kk; i++ {
					copy(row[(x*kk+i)*4:], px)
				}
			}
			for i := 1; i < kk; i++ {
				copy(f.prePix[(y*kk+i)*stride:], row)
			}
		}
		rn.pnt.update(f.pre.img, f.prePix, stride)
		f.preDirty = false
	}
	return f.pre
}
