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
func (a *App) face(px int, bold bool) font.Face { return a.faceOf(faceKey{px: px, bold: bold}) }

func (a *App) faceOf(k faceKey) font.Face {
	if _, ok := a.pnt.(textPainter); ok {
		return cellFace{} // a terminal: every rune is whole cells
	}
	if f, ok := a.faces[k]; ok {
		return f
	}
	f := regularFont
	if a.fontRegular != nil {
		f = a.fontRegular
	}
	switch {
	case k.mono:
		f = monoFont
	case k.bold && a.fontBold != nil:
		f = a.fontBold
	case k.bold && a.fontRegular == nil:
		f = boldFont
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(k.px), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err) // the embedded Go fonts always parse
	}
	a.faces[k] = face
	return face
}

// tscale is the OS text size factor: 1 unless following the OS in a window.
func (a *App) tscale() float64 {
	if a.follow && !a.cell && a.textScale > 0 {
		return a.textScale
	}
	return 1
}

// fpx is a font size of n logical pixels, in device pixels: it follows the
// OS text size where the window does.
func (a *App) fpx(n float64) int {
	return int(math.Round(n * a.win.scale * a.tscale()))
}

// px is n logical pixels at the window's scale.
func (a *App) px(n float64) int32 { return int32(math.Round(n * a.win.scale)) }

// textWidth measures s in pixels.
func (a *App) textWidth(s string, size float64, bold bool) int32 {
	return int32(font.MeasureString(a.face(a.fpx(size), bold), s).Ceil())
}

// text draws s with its top left at x, y, in size logical pixels, and
// returns its width. Rendered strings are cached as textures.
func (a *App) text(s string, x, y int32, size float64, bold bool, c RGBA) int32 {
	if s == "" {
		return 0
	}
	w := a.drawText(textKey{s, faceKey{px: a.fpx(size), bold: bold}}, x, y, c)
	if a.ax.on {
		a.note(Node{Role: RoleText, Name: s, R: Rect{X: x, Y: y, W: w, H: a.lineHeight(size, bold)}})
	}
	return w
}

// monoText draws s in the monospaced face, 12 logical pixels.
func (a *App) monoText(s string, x, y int32, c RGBA) int32 {
	if s == "" {
		return 0
	}
	return a.drawText(textKey{s, faceKey{px: a.fpx(12), mono: true}}, x, y, c)
}

func (a *App) drawText(k textKey, x, y int32, c RGBA) int32 {
	if tp, ok := a.pnt.(textPainter); ok {
		return a.cellText(tp, k.s, x, y, c)
	}
	t, ok := a.texts[k]
	if !ok {
		t = a.renderText(k)
		a.texts[k] = t
	}
	if t == nil {
		return 0
	}
	t.used = a.frame
	t.mod = color.NRGBA(c)
	if a.rec {
		a.seen = append(a.seen, Seen{k.s, Rect{X: x, Y: y, W: t.w, H: t.h}})
	}
	a.pnt.draw(t.img, nil, Rect{X: x, Y: y, W: t.w, H: t.h}, t.mod, t.smooth)
	return t.w
}

// textRight draws s ending at x.
func (a *App) textRight(s string, x, y int32, size float64, bold bool, c RGBA) {
	a.text(s, x-a.textWidth(s, size, bold), y, size, bold, c)
}

// lineHeight is a face's height in pixels.
func (a *App) lineHeight(size float64, bold bool) int32 {
	m := a.face(a.fpx(size), bold).Metrics()
	return int32((m.Ascent + m.Descent).Ceil())
}

func (a *App) renderText(k textKey) *texture {
	face := a.faceOf(k.faceKey)
	m := face.Metrics()
	w := font.MeasureString(face, k.s).Ceil()
	h := (m.Ascent + m.Descent).Ceil()
	if w <= 0 || h <= 0 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: img, Src: image.NewUniform(color.White), Face: face, Dot: fixed.Point26_6{Y: m.Ascent}}
	d.DrawString(k.s)
	return a.upload(img, false)
}

// upload makes a texture of img, scaled linearly if linear.
func (a *App) upload(img *image.NRGBA, linear bool) *texture {
	b := img.Bounds()
	id := a.pnt.newImage(int32(b.Dx()), int32(b.Dy()))
	if id == 0 {
		return nil
	}
	a.pnt.update(id, img.Pix, img.Stride)
	return &texture{img: id, w: int32(b.Dx()), h: int32(b.Dy()), used: a.frame,
		mod: color.NRGBA{255, 255, 255, 255}, smooth: linear}
}

// ellipsize shortens s with "…" to fit width pixels.
func (a *App) ellipsize(s string, width int32, size float64, bold bool) string {
	if a.textWidth(s, size, bold) <= width {
		return s
	}
	r := []rune(s)
	lo, hi := 0, len(r)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if a.textWidth(string(r[:mid])+"…", size, bold) <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(r[:lo]) + "…"
}

// fill fills a rectangle.
func (a *App) fill(x, y, w, h int32, c RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	a.pnt.fillRect(Rect{X: x, Y: y, W: w, H: h}, color.NRGBA(c))
}

// circleRadius is the radius of the circle texture rounded corners are
// cut from.
const circleRadius = 64

// round fills a rectangle with corners of radius r pixels.
func (a *App) round(x, y, w, h, r int32, c RGBA) {
	r = min(r, w/2, h/2)
	if a.square || r <= 0 || a.circle == nil {
		a.fill(x, y, w, h, c)
		return
	}
	a.fill(x+r, y, w-2*r, h, c)
	a.fill(x, y+r, r, h-2*r, c)
	a.fill(x+w-r, y+r, r, h-2*r, c)
	tex, q := a.circle, int32(circleRadius)
	if r <= smallRadius {
		if t := a.smallCircle(r); t != nil {
			tex, q = t, r
		}
	}
	tex.mod = color.NRGBA(c)
	corners := [4][4]int32{{0, 0, x, y}, {q, 0, x + w - r, y}, {0, q, x, y + h - r}, {q, q, x + w - r, y + h - r}}
	for _, k := range corners {
		src := Rect{X: k[0], Y: k[1], W: q, H: q}
		dst := Rect{X: k[2], Y: k[3], W: r, H: r}
		a.pnt.draw(tex.img, &src, dst, tex.mod, tex.smooth)
	}
}

// outline draws a rounded rectangle's border, thickness t.
func (a *App) outline(x, y, w, h, r, t int32, c, inside RGBA) {
	a.round(x, y, w, h, r, c)
	a.round(x+t, y+t, w-2*t, h-2*t, max(r-t, 0), inside)
}

// smallRadius is the largest corner radius drawn from a texture of its own
// size; scaling the big circle down to a few pixels skips samples and looks
// jagged.
const smallRadius = 32

// smallCircle returns the anti-aliased circle of radius r, drawn at exactly
// that size, so round copies it 1:1.
func (a *App) smallCircle(r int32) *texture {
	if t := a.small[r]; t != nil {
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
	t := a.upload(img, false)
	if t != nil {
		if a.small == nil {
			a.small = map[int32]*texture{}
		}
		a.small[r] = t
	}
	return t
}

// makeCircle renders the white anti-aliased circle round cuts corners from.
func (a *App) makeCircle() {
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
	a.circle = a.upload(img, true)
}

// image draws t scaled to a size x size square at x, y, keeping its
// aspect ratio: nearest-neighbour when enlarged (icons are pixel art),
// linear when reduced.
func (a *App) image(t *texture, x, y, size int32) {
	if t == nil {
		return
	}
	t.used = a.frame
	t.smooth = t.w >= size
	w, h := size, size
	if t.w > t.h {
		h = size * t.h / t.w
	} else if t.h > t.w {
		w = size * t.w / t.h
	}
	a.pnt.draw(t.img, nil, Rect{X: x + (size-w)/2, Y: y + (size-h)/2, W: w, H: h}, t.mod, t.smooth)
}

// evict destroys cached text textures not drawn for a while.
func (a *App) evict() {
	for k, t := range a.texts {
		if t == nil || a.frame-t.used > 600 {
			if t != nil {
				a.pnt.free(t.img)
			}
			delete(a.texts, k)
		}
	}
}

// clearCaches destroys every cached texture and face, after the scale
// changes.
func (a *App) clearCaches() {
	for k, t := range a.texts {
		if t != nil {
			a.pnt.free(t.img)
		}
		delete(a.texts, k)
	}
	for k, f := range a.faces {
		f.Close()
		delete(a.faces, k)
	}
}

// wrap breaks s into lines of at most width pixels, at spaces.
func (a *App) wrap(s string, width int32, size float64) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, w := range strings.Fields(para) {
			try := w
			if line != "" {
				try = line + " " + w
			}
			if line != "" && a.textWidth(try, size, false) > width {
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
func (a *App) monoWidth() int32 {
	return max(1, int32(font.MeasureString(a.faceOf(faceKey{px: a.fpx(12), mono: true}), "M").Ceil()))
}

// wrapAny is wrap, also breaking a word longer than width (a path) by
// characters.
func (a *App) wrapAny(s string, width int32, size float64) []string {
	var out []string
	for _, l := range a.wrap(s, width, size) {
		for a.textWidth(l, size, false) > width {
			r := []rune(l)
			n := len(r)
			for n > 1 && a.textWidth(string(r[:n]), size, false) > width {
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
	s := int(a.ux(a.metrics().CheckSize))
	if a.checkTex != nil && int(a.checkTex.w) == s {
		return a.checkTex
	}
	if a.checkTex != nil {
		a.pnt.free(a.checkTex.img)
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
	a.checkTex = a.upload(img, true)
	return a.checkTex
}

func colorMod(t *texture, c RGBA) {
	if t != nil {
		t.mod.R, t.mod.G, t.mod.B = c.R, c.G, c.B
	}
}

// MonoWidth is the width MonoText would draw s at.
func (c *Canvas) MonoWidth(s string) int32 {
	return int32(font.MeasureString(c.a.faceOf(faceKey{px: c.a.fpx(12), mono: true}), s).Ceil())
}

// MonoHeight is the line height of the monospaced face.
func (c *Canvas) MonoHeight() int32 {
	m := c.a.faceOf(faceKey{px: c.a.fpx(12), mono: true}).Metrics()
	return int32((m.Ascent + m.Descent).Ceil())
}

// renderCache is what drawing keeps between frames: loaded faces, rendered
// text, icons and the shared check and circle shapes. App embeds it; evict
// trims it.
type renderCache struct {
	faces    map[faceKey]font.Face
	texts    map[textKey]*texture
	icons    map[string]*texture
	checkTex *texture
	circle   *texture
	small    map[int32]*texture // exact-size circles by radius
}
