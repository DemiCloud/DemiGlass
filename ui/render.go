package ui

import (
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
	images   map[imageKey]*texture // app icons by source image, see Canvas.Image
	circle   *texture
	small    map[int32]*texture // exact-size circles by radius
}
