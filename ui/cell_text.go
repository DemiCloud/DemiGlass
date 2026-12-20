package ui

import (
	"image/color"

	"golang.org/x/image/font"
)

// cellText is App's text for a textPainter: measured with cellFace, handed
// over whole.
func (a *App) cellText(tp textPainter, s string, x, y int32, c RGBA) int32 {
	w := int32(font.MeasureString(cellFace{}, s).Ceil())
	if a.rec {
		a.seen = append(a.seen, Seen{s, Rect{X: x, Y: y, W: w, H: cellH}})
	}
	tp.text(s, x, y, color.NRGBA(c))
	return w
}
