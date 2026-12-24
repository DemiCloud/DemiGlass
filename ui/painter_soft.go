package ui

// A pure-Go software painter. The frame is one w*h buffer of 8-bit R, G, B, A
// bytes in memory order (Go's image.RGBA layout, ABGR8888 on
// little-endian), STRAIGHT (not premultiplied) like the colours the painter
// interface takes. The frame is always opaque: clear writes alpha 255 and
// blending over an opaque pixel keeps it opaque, so blends assume a destination
// alpha of 255 and write 255. Images are stored as straight NRGBA.
//
// Blending is source-over, out = dst + (src-dst)*a/255, with the division
// rounded to nearest. Modulation: colour = c*mod.RGB/255 and
// alpha = a*mod.A/255, each rounded.

import (
	"bytes"
	"image/color"
)

// softPainter implements painter on an in-memory frame; a driver presents it.
type softPainter struct {
	buf   []byte
	w, h  int
	clip  Rect // always inside the frame
	imgs  []softImage
	spare []imageID
	xs    []tapAt // scratch: per-column source taps
	ys    []tapAt // scratch: per-row source taps
}

type softImage struct {
	w, h int
	pix  []byte // w*h*4, tight rows
}

// tapAt is where one destination column or row samples the source: pixels i0
// and i1, with weight f/256 on i1 (nearest uses i0 and f 0).
type tapAt struct{ i0, i1, f int32 }

func newSoftPainter() *softPainter { return &softPainter{} }

// resize makes the frame w x h device pixels and removes the clip. The frame's
// contents are undefined afterwards; callers redraw it whole.
func (p *softPainter) resize(w, h int) {
	w, h = max(w, 0), max(h, 0)
	if w != p.w || h != p.h || p.buf == nil {
		p.w, p.h = w, h
		p.buf = make([]byte, w*h*4)
	}
	p.noClip()
}

// div255 is x/255 rounded to nearest, for 0 <= x <= 255*255.
func div255(x uint32) uint32 {
	x += 128
	return (x + x>>8) >> 8
}

func (p *softPainter) clear(c color.NRGBA) {
	b := p.buf
	if len(b) < 4 {
		return
	}
	b[0], b[1], b[2], b[3] = c.R, c.G, c.B, 255
	for n := 4; n < len(b); n *= 2 {
		copy(b[n:], b[:n])
	}
}

func (p *softPainter) setClip(r Rect) {
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, int32(p.w)), min(r.Y+r.H, int32(p.h))
	x1, y1 = max(x1, x0), max(y1, y0)
	p.clip = Rect{x0, y0, x1 - x0, y1 - y0}
}

func (p *softPainter) noClip() { p.clip = Rect{0, 0, int32(p.w), int32(p.h)} }

// intersect is r limited to the clip, as x0, y0, x1, y1.
func (p *softPainter) intersect(r Rect) (x0, y0, x1, y1 int32) {
	c := p.clip
	x0, y0 = max(r.X, c.X), max(r.Y, c.Y)
	x1, y1 = min(r.X+r.W, c.X+c.W), min(r.Y+r.H, c.Y+c.H)
	return
}

func (p *softPainter) fillRect(r Rect, c color.NRGBA) {
	x0, y0, x1, y1 := p.intersect(r)
	if x0 >= x1 || y0 >= y1 || c.A == 0 {
		return
	}
	stride := p.w * 4
	if c.A == 255 {
		row := p.buf[int(y0)*stride+int(x0)*4 : int(y0)*stride+int(x1)*4]
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, 255
		}
		for y := y0 + 1; y < y1; y++ {
			copy(p.buf[int(y)*stride+int(x0)*4:], row)
		}
		return
	}
	a := uint32(c.A)
	r8, g8, b8 := uint32(c.R)*a, uint32(c.G)*a, uint32(c.B)*a
	ia := 255 - a
	for y := y0; y < y1; y++ {
		row := p.buf[int(y)*stride+int(x0)*4 : int(y)*stride+int(x1)*4]
		for i := 0; i < len(row); i += 4 {
			row[i] = uint8(div255(r8 + uint32(row[i])*ia))
			row[i+1] = uint8(div255(g8 + uint32(row[i+1])*ia))
			row[i+2] = uint8(div255(b8 + uint32(row[i+2])*ia))
			row[i+3] = 255
		}
	}
}

func (p *softPainter) newImage(w, h int32) imageID {
	if w <= 0 || h <= 0 {
		return 0
	}
	im := softImage{w: int(w), h: int(h), pix: make([]byte, int(w)*int(h)*4)}
	if n := len(p.spare); n > 0 {
		id := p.spare[n-1]
		p.spare = p.spare[:n-1]
		p.imgs[id-1] = im
		return id
	}
	p.imgs = append(p.imgs, im)
	return imageID(len(p.imgs))
}

func (p *softPainter) image(id imageID) *softImage {
	if id == 0 || int(id) > len(p.imgs) || p.imgs[id-1].pix == nil {
		return nil
	}
	return &p.imgs[id-1]
}

func (p *softPainter) update(id imageID, pix []byte, stride int) {
	im := p.image(id)
	if im == nil {
		return
	}
	for y := 0; y < im.h; y++ {
		copy(im.pix[y*im.w*4:(y+1)*im.w*4], pix[y*stride:])
	}
}

func (p *softPainter) free(id imageID) {
	if p.image(id) == nil {
		return
	}
	p.imgs[id-1] = softImage{}
	p.spare = append(p.spare, id)
}

// present does nothing: the driver shows the frame (see softBackend).
func (p *softPainter) present() {}

// modulate returns the colour- and alpha-modulated straight pixel.
func modulate(r, g, b, a uint32, mod color.NRGBA) (uint32, uint32, uint32, uint32) {
	if mod.R != 255 {
		r = div255(r * uint32(mod.R))
	}
	if mod.G != 255 {
		g = div255(g * uint32(mod.G))
	}
	if mod.B != 255 {
		b = div255(b * uint32(mod.B))
	}
	if mod.A != 255 {
		a = div255(a * uint32(mod.A))
	}
	return r, g, b, a
}

// over blends the straight pixel r, g, b, a over the opaque pixel d[0:4].
func over(d []byte, r, g, b, a uint32) {
	switch a {
	case 0:
	case 255:
		d[0], d[1], d[2], d[3] = uint8(r), uint8(g), uint8(b), 255
	default:
		ia := 255 - a
		d[0] = uint8(div255(r*a + uint32(d[0])*ia))
		d[1] = uint8(div255(g*a + uint32(d[1])*ia))
		d[2] = uint8(div255(b*a + uint32(d[2])*ia))
		d[3] = 255
	}
}

func (p *softPainter) draw(id imageID, src *Rect, dst Rect, mod color.NRGBA, smooth bool) {
	im := p.image(id)
	if im == nil || dst.W <= 0 || dst.H <= 0 || mod.A == 0 {
		return
	}
	s := Rect{0, 0, int32(im.w), int32(im.h)}
	if src != nil {
		sx0, sy0 := max(src.X, 0), max(src.Y, 0)
		sx1, sy1 := min(src.X+src.W, s.W), min(src.Y+src.H, s.H)
		if sx1 <= sx0 || sy1 <= sy0 {
			return
		}
		s = Rect{sx0, sy0, sx1 - sx0, sy1 - sy0}
	}
	x0, y0, x1, y1 := p.intersect(dst)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	stride := p.w * 4
	istride := im.w * 4

	// Unscaled: the glyph case.
	if s.W == dst.W && s.H == dst.H {
		for y := y0; y < y1; y++ {
			sp := im.pix[int(s.Y+y-dst.Y)*istride+int(s.X+x0-dst.X)*4:]
			dp := p.buf[int(y)*stride+int(x0)*4:]
			for i, n := 0, int(x1-x0)*4; i < n; i += 4 {
				a := uint32(sp[i+3])
				if a == 0 {
					continue
				}
				r, g, b, a := modulate(uint32(sp[i]), uint32(sp[i+1]), uint32(sp[i+2]), a, mod)
				over(dp[i:], r, g, b, a)
			}
		}
		return
	}

	// Scaled: per-column and per-row taps, then one blend per pixel.
	p.xs = taps(p.xs[:0], x0-dst.X, x1-dst.X, s.W, dst.W, smooth)
	p.ys = taps(p.ys[:0], y0-dst.Y, y1-dst.Y, s.H, dst.H, smooth)
	for y := y0; y < y1; y++ {
		ty := p.ys[y-y0]
		r0 := im.pix[int(s.Y+ty.i0)*istride:]
		r1 := im.pix[int(s.Y+ty.i1)*istride:]
		dp := p.buf[int(y)*stride+int(x0)*4:]
		for x := x0; x < x1; x++ {
			tx := p.xs[x-x0]
			var r, g, b, a uint32
			if !smooth {
				o := int(s.X+tx.i0) * 4
				r, g, b, a = uint32(r0[o]), uint32(r0[o+1]), uint32(r0[o+2]), uint32(r0[o+3])
			} else {
				o0, o1 := int(s.X+tx.i0)*4, int(s.X+tx.i1)*4
				fx, fy := uint32(tx.f), uint32(ty.f)
				var c [4]uint32
				for k := 0; k < 4; k++ {
					top := uint32(r0[o0+k])*(256-fx) + uint32(r0[o1+k])*fx
					bot := uint32(r1[o0+k])*(256-fx) + uint32(r1[o1+k])*fx
					c[k] = (top*(256-fy) + bot*fy + 1<<15) >> 16
				}
				r, g, b, a = c[0], c[1], c[2], c[3]
			}
			if a != 0 {
				r, g, b, a = modulate(r, g, b, a, mod)
				over(dp[int(x-x0)*4:], r, g, b, a)
			}
		}
	}
}

// taps appends the taps of destination pixels from..to-1 of a span of dn
// pixels that shows sn source pixels. Nearest samples the source pixel under
// the destination pixel's centre; linear interpolates between the two source
// pixel centres around it, clamped to the source rect's edge.
func taps(m []tapAt, from, to, sn, dn int32, smooth bool) []tapAt {
	for d := from; d < to; d++ {
		if !smooth {
			i := int32(int64(2*d+1) * int64(sn) / (2 * int64(dn)))
			m = append(m, tapAt{i, i, 0})
			continue
		}
		// Position in 1/256 source pixels, relative to pixel centres.
		pos := int64(2*d+1)*int64(sn)*256/(2*int64(dn)) - 128
		switch i := int32(pos >> 8); {
		case pos <= 0:
			m = append(m, tapAt{0, 0, 0})
		case i >= sn-1:
			m = append(m, tapAt{sn - 1, sn - 1, 0})
		default:
			m = append(m, tapAt{i, i + 1, int32(pos & 255)})
		}
	}
	return m
}

// softBackend is a driver whose frames a softPainter draws, shown with the
// driver's presentRGBA.
type softBackend struct {
	driver
	*softPainter
	prev []byte // the frame as last presented, to find what changed
}

// bandPresenter is a driver that can show a frame of which only rows y0 to y1
// changed since the last presentRGBA or presentBand.
type bandPresenter interface {
	presentBand(buf []byte, w, h, stride, y0, y1 int)
}

func newSoftBackend(d driver) backend { return &softBackend{driver: d, softPainter: newSoftPainter()} }

// size follows the driver's, and keeps the frame the window's pixel size.
func (s *softBackend) size() (winW, winH, pixW, pixH int32, dpi float64) {
	winW, winH, pixW, pixH, dpi = s.driver.size()
	if int(pixW) != s.w || int(pixH) != s.h {
		s.resize(int(pixW), int(pixH))
	}
	return
}

// present shows the frame. A driver that takes bands gets only the rows that
// differ from the last frame, and nothing when none do.
func (s *softBackend) present() {
	bp, ok := s.driver.(bandPresenter)
	if !ok {
		s.driver.presentRGBA(s.buf, s.w, s.h, s.w*4)
		return
	}
	row := s.w * 4
	if len(s.prev) != len(s.buf) || row == 0 {
		s.prev = append(s.prev[:0], s.buf...)
		bp.presentBand(s.buf, s.w, s.h, row, 0, s.h)
		return
	}
	y0, y1 := 0, s.h
	for y0 < y1 && bytes.Equal(s.buf[y0*row:(y0+1)*row], s.prev[y0*row:(y0+1)*row]) {
		y0++
	}
	for y1 > y0 && bytes.Equal(s.buf[(y1-1)*row:y1*row], s.prev[(y1-1)*row:y1*row]) {
		y1--
	}
	if y0 == y1 {
		return
	}
	copy(s.prev[y0*row:y1*row], s.buf[y0*row:y1*row])
	bp.presentBand(s.buf, s.w, s.h, row, y0, y1)
}
