package ui

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"
)

func TestCellSimImage(t *testing.T) {
	s := widgetSim(func(c *Canvas, r Rect) { c.Checkbox(0, 0, true, "Hi", func() {}) })
	img := s.Image()
	if b := img.Bounds(); b.Dx() != 60*cellW || b.Dy() != 16*cellH {
		t.Fatalf("bounds %v", b)
	}
	lit := false
	for y := 0; y < cellH; y++ {
		for x := 0; x < 2*cellW; x++ {
			if img.At(x, y) != img.At(59*cellW, 15*cellH) {
				lit = true
			}
		}
	}
	if !lit {
		t.Error("text left no pixels")
	}
	if err := s.PNG(filepath.Join(t.TempDir(), "a.png")); err != nil {
		t.Fatal(err)
	}
	im := image.NewNRGBA(image.Rect(0, 0, cellW, cellH))
	if !drawCellShape(im, '─', 0, 0, color.NRGBA{255, 0, 0, 255}) || im.NRGBAAt(0, cellH/2-1).R != 255 {
		t.Error("box line not drawn")
	}
}
