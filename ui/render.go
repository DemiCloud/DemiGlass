package ui

import (
	"image"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

// renderer draws: the painter, the fonts and what is cached from them (faces,
// rendered text, shapes) and the primitives built on them (fill, round, text,
// images). It holds no *App and knows nothing of focus, hit regions or the
// accessibility tree; what it needs from the app is a field or a callback.
type renderer struct {
	pnt painter

	fontRegular, fontBold *opentype.Font // Settings.Font and FontBold; nil is the built-in
	cell                  bool           // a character grid: metrics are in cells
	square                bool           // Settings.Rounded is false: corners are square

	scale  float64        // device pixels per logical pixel
	osText func() float64 // the OS text size factor, 0 when not following it
	frame  int            // frames drawn; textures record the one they were used in

	rec  bool   // record drawn text in seen (Sim)
	seen []Seen // text drawn this frame, in order

	// What drawing keeps between frames: loaded faces, rendered text, icons
	// and the shared check and circle shapes. evict trims it.
	faces    map[faceKey]font.Face
	texts    map[textKey]*texture
	icons    map[string]*texture
	checkTex *texture
	circle   *texture
	small    map[int32]*texture // exact-size circles by radius
}

// rescale takes the window's new scale into the renderer, which drops what
// it cached at the old one.
func (a *App) rescale() {
	a.rd.scale = a.win.scale
	a.rd.clearCaches()
}

// osTextScale is the OS text size factor while following the OS, else 0.
func (a *App) osTextScale() float64 {
	if a.follow {
		return a.textScale
	}
	return 0
}

// The drawing primitives, forwarded to the renderer.
func (a *App) textWidth(s string, size float64, bold bool) int32 {
	return a.rd.textWidth(s, size, bold)
}
func (a *App) lineHeight(size float64, bold bool) int32 { return a.rd.lineHeight(size, bold) }
func (a *App) fill(x, y, w, h int32, c RGBA)            { a.rd.fill(x, y, w, h, c) }
func (a *App) round(x, y, w, h, r int32, c RGBA)        { a.rd.round(x, y, w, h, r, c) }
func (a *App) outline(x, y, w, h, r, t int32, c, inside RGBA) {
	a.rd.outline(x, y, w, h, r, t, c, inside)
}
func (a *App) ellipsize(s string, width int32, size float64, bold bool) string {
	return a.rd.ellipsize(s, width, size, bold)
}
func (a *App) wrap(s string, width int32, size float64) []string { return a.rd.wrap(s, width, size) }
func (a *App) wrapAny(s string, width int32, size float64) []string {
	return a.rd.wrapAny(s, width, size)
}
func (a *App) image(t *texture, x, y, size int32) { a.rd.image(t, x, y, size) }
func (a *App) px(n float64) int32                 { return a.rd.px(n) }
func (a *App) fpx(n float64) int                  { return a.rd.fpx(n) }
func (a *App) monoWidth() int32                   { return a.rd.monoWidth() }
func (a *App) monoText(s string, x, y int32, c RGBA) int32 {
	return a.rd.monoText(s, x, y, c)
}
func (a *App) upload(img *image.NRGBA, linear bool) *texture { return a.rd.upload(img, linear) }
func (a *App) face(px int, bold bool) font.Face              { return a.rd.face(px, bold) }
func (a *App) evict()                                        { a.rd.evict() }
func (a *App) clearCaches()                                  { a.rd.clearCaches() }
