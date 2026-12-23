package ui

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestSixelEncodes(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 2; x++ { // the right half stays transparent
			img.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	out := sixel(img, 8, 24)
	if !bytes.HasPrefix(out, []byte("\x1bP0;1;0q\"1;1;")) || !bytes.HasSuffix(out, []byte("\x1b\\")) {
		t.Fatalf("framing wrong: %q", out)
	}
	if !bytes.Contains(out, []byte(";2;")) || !bytes.Contains(out, []byte("-")) {
		t.Fatalf("no palette or band: %q", out)
	}
	if sixel(img, 0, 5) != nil {
		t.Fatal("empty target should encode nothing")
	}
}

func TestPlaceImageKeepsOnlyWholePlacements(t *testing.T) {
	p := newCellPainter()
	p.resize(20, 10)
	p.clear(color.NRGBA{0, 0, 0, 255})
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	r := Rect{X: 2 * cellW, Y: cellH, W: 4 * cellW, H: 4 * cellW}
	p.placeImage(img, r)
	if len(p.places) != 1 {
		t.Fatalf("places = %d", len(p.places))
	}
	pl := p.places[0]
	if _, ok := p.intact(pl); !ok {
		t.Fatal("fresh placement not intact")
	}
	p.cells[pl.r0*p.cols+pl.c0].r = 'x' // something drawn over it
	if _, ok := p.intact(pl); ok {
		t.Fatal("covered placement still intact")
	}
	p.setClip(Rect{0, 0, 3 * cellW, 3 * cellH})
	p.placeImage(img, r)
	if len(p.places) != 1 {
		t.Fatal("a clipped placement should not be recorded")
	}
}
