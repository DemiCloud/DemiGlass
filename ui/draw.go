package ui

import (
	"image"
	"image/color"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// RGBA is a colour.
type RGBA struct{ R, G, B, A uint8 }

// texture is a painter image, its size in pixels, and how it is drawn.
type texture struct {
	img    imageID
	w, h   int32
	used   int         // frame it was last drawn in
	mod    color.NRGBA // colour and alpha multiplied into each draw
	smooth bool        // scaled linearly, else nearest-neighbour
}

var (
	regularFont, _ = opentype.Parse(goregular.TTF)
	boldFont, _    = opentype.Parse(gobold.TTF)
	monoFont, _    = opentype.Parse(gomono.TTF)
)

type faceKey struct {
	px   int
	bold bool
	mono bool
}

type textKey struct {
	s string
	faceKey
}

// face returns the font face of px pixels.
func (rn *renderer) face(px int, bold bool) font.Face { return rn.faceOf(faceKey{px: px, bold: bold}) }

func (rn *renderer) faceOf(k faceKey) font.Face {
	if _, ok := rn.pnt.(textPainter); ok {
		return cellFace{} // a terminal: every rune is whole cells
	}
	if f, ok := rn.faces[k]; ok {
		return f
	}
	f := regularFont
	if rn.fontRegular != nil {
		f = rn.fontRegular
	}
	switch {
	case k.mono:
		f = monoFont
	case k.bold && rn.fontBold != nil:
		f = rn.fontBold
	case k.bold && rn.fontRegular == nil:
		f = boldFont
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(k.px), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err) // the embedded Go fonts always parse
	}
	rn.faces[k] = face
	return face
}

// tscale is the OS text size factor: 1 unless following the OS in a window.
func (rn *renderer) tscale() float64 {
	if rn.osText != nil && !rn.cell {
		if f := rn.osText(); f > 0 {
			return f
		}
	}
	return 1
}

// fpx is a font size of n logical pixels, in device pixels: it follows the
// OS text size where the window does.
func (rn *renderer) fpx(n float64) int {
	return int(math.Round(n * rn.scale * rn.tscale()))
}

// px is n logical pixels at the window's scale.
func (rn *renderer) px(n float64) int32 { return int32(math.Round(n * rn.scale)) }

// textWidth measures s in pixels.
func (rn *renderer) textWidth(s string, size float64, bold bool) int32 {
	return int32(font.MeasureString(rn.face(rn.fpx(size), bold), s).Ceil())
}

// text draws s with its top left at x, y, in size logical pixels, and
// returns its width. Rendered strings are cached as textures.
func (rn *renderer) text(s string, x, y int32, size float64, bold bool, c RGBA) int32 {
	if s == "" {
		return 0
	}
	return rn.drawText(textKey{s, faceKey{px: rn.fpx(size), bold: bold}}, x, y, c)
}

// text is renderer.text, also noting the text for accessibility.
func (a *App) text(s string, x, y int32, size float64, bold bool, c RGBA) int32 {
	w := a.rd.text(s, x, y, size, bold, c)
	if s != "" && a.ax.on {
		a.note(Node{Role: RoleText, Name: s, R: Rect{X: x, Y: y, W: w, H: a.rd.lineHeight(size, bold)}})
	}
	return w
}

// monoText draws s in the monospaced face, 12 logical pixels.
func (rn *renderer) monoText(s string, x, y int32, c RGBA) int32 {
	if s == "" {
		return 0
	}
	return rn.drawText(textKey{s, faceKey{px: rn.fpx(12), mono: true}}, x, y, c)
}

func (rn *renderer) drawText(k textKey, x, y int32, c RGBA) int32 {
	if tp, ok := rn.pnt.(textPainter); ok {
		return rn.cellText(tp, k.s, x, y, c)
	}
	t, ok := rn.texts[k]
	if !ok {
		t = rn.renderText(k)
		rn.texts[k] = t
	}
	if t == nil {
		return 0
	}
	t.used = rn.frame
	t.mod = color.NRGBA(c)
	if rn.rec {
		rn.seen = append(rn.seen, Seen{k.s, Rect{X: x, Y: y, W: t.w, H: t.h}})
	}
	rn.pnt.draw(t.img, nil, Rect{X: x, Y: y, W: t.w, H: t.h}, t.mod, t.smooth)
	return t.w
}

// textRight draws s ending at x.
func (a *App) textRight(s string, x, y int32, size float64, bold bool, c RGBA) {
	a.text(s, x-a.rd.textWidth(s, size, bold), y, size, bold, c)
}

// lineHeight is a face's height in pixels.
func (rn *renderer) lineHeight(size float64, bold bool) int32 {
	m := rn.face(rn.fpx(size), bold).Metrics()
	return int32((m.Ascent + m.Descent).Ceil())
}

func (rn *renderer) renderText(k textKey) *texture {
	face := rn.faceOf(k.faceKey)
	m := face.Metrics()
	w := font.MeasureString(face, k.s).Ceil()
	h := (m.Ascent + m.Descent).Ceil()
	if w <= 0 || h <= 0 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: img, Src: image.NewUniform(color.White), Face: face, Dot: fixed.Point26_6{Y: m.Ascent}}
	d.DrawString(k.s)
	return rn.upload(img, false)
}

// upload makes a texture of img, scaled linearly if linear.
func (rn *renderer) upload(img *image.NRGBA, linear bool) *texture {
	b := img.Bounds()
	id := rn.pnt.newImage(int32(b.Dx()), int32(b.Dy()))
	if id == 0 {
		return nil
	}
	rn.pnt.update(id, img.Pix, img.Stride)
	return &texture{img: id, w: int32(b.Dx()), h: int32(b.Dy()), used: rn.frame,
		mod: color.NRGBA{255, 255, 255, 255}, smooth: linear}
}

// ellipsize shortens s with "…" to fit width pixels.
func (rn *renderer) ellipsize(s string, width int32, size float64, bold bool) string {
	if rn.textWidth(s, size, bold) <= width {
		return s
	}
	r := []rune(s)
	lo, hi := 0, len(r)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if rn.textWidth(string(r[:mid])+"…", size, bold) <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(r[:lo]) + "…"
}

// fill fills a rectangle.
func (rn *renderer) fill(x, y, w, h int32, c RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	rn.pnt.fillRect(Rect{X: x, Y: y, W: w, H: h}, color.NRGBA(c))
}

// circleRadius is the radius of the circle texture rounded corners are
// cut from.
const circleRadius = 64

// round fills a rectangle with corners of radius r pixels.
func (rn *renderer) round(x, y, w, h, r int32, c RGBA) {
	r = min(r, w/2, h/2)
	if rn.square || r <= 0 || rn.circle == nil {
		rn.fill(x, y, w, h, c)
		return
	}
	rn.fill(x+r, y, w-2*r, h, c)
	rn.fill(x, y+r, r, h-2*r, c)
	rn.fill(x+w-r, y+r, r, h-2*r, c)
	tex, q := rn.circle, int32(circleRadius)
	if r <= smallRadius {
		if t := rn.smallCircle(r); t != nil {
			tex, q = t, r
		}
	}
	tex.mod = color.NRGBA(c)
	corners := [4][4]int32{{0, 0, x, y}, {q, 0, x + w - r, y}, {0, q, x, y + h - r}, {q, q, x + w - r, y + h - r}}
	for _, k := range corners {
		src := Rect{X: k[0], Y: k[1], W: q, H: q}
		dst := Rect{X: k[2], Y: k[3], W: r, H: r}
		rn.pnt.draw(tex.img, &src, dst, tex.mod, tex.smooth)
	}
}

// outline draws a rounded rectangle's border, thickness t.
func (rn *renderer) outline(x, y, w, h, r, t int32, c, inside RGBA) {
	rn.round(x, y, w, h, r, c)
	rn.round(x+t, y+t, w-2*t, h-2*t, max(r-t, 0), inside)
}

// smallRadius is the largest corner radius drawn from a texture of its own
// size; scaling the big circle down to a few pixels skips samples and looks
// jagged.
const smallRadius = 32

// smallCircle returns the anti-aliased circle of radius r, drawn at exactly
// that size, so round copies it 1:1.
func (rn *renderer) smallCircle(r int32) *texture {
	if t := rn.small[r]; t != nil {
		return t
	}
	d := int(2 * r)
	img := image.NewNRGBA(image.Rect(0, 0, d, d))
	for y := range d {
		for x := range d {
			dx, dy := float64(x)+0.5-float64(r), float64(y)+0.5-float64(r)
			cov := math.Max(0, math.Min(1, float64(r)-math.Hypot(dx, dy)+0.5))
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = 255, 255, 255, uint8(cov*255)
		}
	}
	t := rn.upload(img, false)
	if t != nil {
		if rn.small == nil {
			rn.small = map[int32]*texture{}
		}
		rn.small[r] = t
	}
	return t
}

// makeCircle renders the white anti-aliased circle round cuts corners from.
func (rn *renderer) makeCircle() {
	const d = 2 * circleRadius
	img := image.NewNRGBA(image.Rect(0, 0, d, d))
	for y := range d {
		for x := range d {
			dx, dy := float64(x)+0.5-circleRadius, float64(y)+0.5-circleRadius
			cov := math.Max(0, math.Min(1, circleRadius-math.Hypot(dx, dy)+0.5))
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = 255, 255, 255, uint8(cov*255)
		}
	}
	rn.circle = rn.upload(img, true)
}

// image draws t scaled to a size x size square at x, y, keeping its
// aspect ratio: nearest-neighbour when enlarged (icons are pixel art),
// linear when reduced.
func (rn *renderer) image(t *texture, x, y, size int32) {
	if t == nil {
		return
	}
	t.used = rn.frame
	t.smooth = t.w >= size
	w, h := size, size
	if t.w > t.h {
		h = size * t.h / t.w
	} else if t.h > t.w {
		w = size * t.w / t.h
	}
	rn.pnt.draw(t.img, nil, Rect{X: x + (size-w)/2, Y: y + (size-h)/2, W: w, H: h}, t.mod, t.smooth)
}

// evict destroys cached text textures not drawn for a while.
func (rn *renderer) evict() {
	for k, t := range rn.texts {
		if t == nil || rn.frame-t.used > 600 {
			if t != nil {
				rn.pnt.free(t.img)
			}
			delete(rn.texts, k)
		}
	}
}

// clearCaches destroys every cached texture and face, after the scale
// changes.
func (rn *renderer) clearCaches() {
	for k, t := range rn.texts {
		if t != nil {
			rn.pnt.free(t.img)
		}
		delete(rn.texts, k)
	}
	for k, f := range rn.faces {
		f.Close()
		delete(rn.faces, k)
	}
}

// wrap breaks s into lines of at most width pixels, at spaces.
func (rn *renderer) wrap(s string, width int32, size float64) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, w := range strings.Fields(para) {
			try := w
			if line != "" {
				try = line + " " + w
			}
			if line != "" && rn.textWidth(try, size, false) > width {
				out = append(out, line)
				line = w
				continue
			}
			line = try
		}
		out = append(out, line)
	}
	return out
}

// monoWidth is the monospaced face's character width in pixels.
func (rn *renderer) monoWidth() int32 {
	return max(1, int32(font.MeasureString(rn.faceOf(faceKey{px: rn.fpx(12), mono: true}), "M").Ceil()))
}

// wrapAny is wrap, also breaking a word longer than width (a path) by
// characters.
func (rn *renderer) wrapAny(s string, width int32, size float64) []string {
	var out []string
	for _, l := range rn.wrap(s, width, size) {
		for rn.textWidth(l, size, false) > width {
			r := []rune(l)
			n := len(r)
			for n > 1 && rn.textWidth(string(r[:n]), size, false) > width {
				n--
			}
			out = append(out, string(r[:n]))
			l = string(r[n:])
		}
		out = append(out, l)
	}
	return out
}

// scrollbar draws a thin bar for lines first..first+visible of total at
// x, y, h tall, when they don't all fit.
func (a *App) scrollbar(x, y, h int32, first, visible, total int) {
	if total <= visible || total == 0 {
		return
	}
	w := a.scrollW()
	th := max(a.thumbMinV(), h*int32(visible)/int32(total))
	ty := y + (h-th)*int32(first)/int32(max(1, total-visible))
	a.scrollbarTrack(Rect{x, y, w, h}, true, Rect{x, ty, w, th})
}

// checkMark is a white anti-aliased check mark, the size of a checkbox,
// drawn once per scale.
func (a *App) checkMark() *texture {
	return a.rd.checkMark(int(a.ux(a.metrics().CheckSize)))
}

func (rn *renderer) checkMark(s int) *texture {
	if rn.checkTex != nil && int(rn.checkTex.w) == s {
		return rn.checkTex
	}
	if rn.checkTex != nil {
		rn.pnt.free(rn.checkTex.img)
	}
	img := image.NewNRGBA(image.Rect(0, 0, s, s))
	f := float64(s)
	// Two strokes: (0.25,0.52)-(0.42,0.70)-(0.76,0.32), in box fractions.
	segs := [][4]float64{{0.25, 0.52, 0.42, 0.70}, {0.42, 0.70, 0.76, 0.32}}
	half := math.Max(1, f*0.07)
	for y := 0; y < s; y++ {
		for x := 0; x < s; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			d := math.Inf(1)
			for _, sg := range segs {
				ax, ay, bx, by := sg[0]*f, sg[1]*f, sg[2]*f, sg[3]*f
				vx, vy := bx-ax, by-ay
				t := math.Max(0, math.Min(1, ((px-ax)*vx+(py-ay)*vy)/(vx*vx+vy*vy)))
				d = math.Min(d, math.Hypot(px-(ax+t*vx), py-(ay+t*vy)))
			}
			cov := math.Max(0, math.Min(1, half-d+0.5))
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = 255, 255, 255, uint8(cov*255)
		}
	}
	rn.checkTex = rn.upload(img, true)
	return rn.checkTex
}

func colorMod(t *texture, c RGBA) {
	if t != nil {
		t.mod.R, t.mod.G, t.mod.B = c.R, c.G, c.B
	}
}

// MonoWidth is the width MonoText would draw s at.
func (c *Canvas) MonoWidth(s string) int32 {
	return int32(font.MeasureString(c.a.rd.faceOf(faceKey{px: c.a.rd.fpx(12), mono: true}), s).Ceil())
}

// MonoHeight is the line height of the monospaced face.
func (c *Canvas) MonoHeight() int32 {
	m := c.a.rd.faceOf(faceKey{px: c.a.rd.fpx(12), mono: true}).Metrics()
	return int32((m.Ascent + m.Descent).Ceil())
}
