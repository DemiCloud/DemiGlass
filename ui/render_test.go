package ui

import (
	"image/color"
	"testing"
)

// fillLog is a painter that records the rectangles filled.
type fillLog struct {
	painter
	fills []Rect
}

func (f *fillLog) fillRect(r Rect, _ color.NRGBA) { f.fills = append(f.fills, r) }

func TestRendererWithoutApp(t *testing.T) {
	p := &fillLog{}
	r := &renderer{pnt: p, scale: 2, square: true}
	if got := r.px(3); got != 6 {
		t.Fatal("px follows the scale:", got)
	}
	r.fill(1, 2, 3, 4, RGBA{})
	r.fill(1, 2, 0, 4, RGBA{}) // empty: nothing drawn
	r.round(0, 0, 10, 10, 4, RGBA{})
	if len(p.fills) != 2 || p.fills[0] != (Rect{1, 2, 3, 4}) || p.fills[1] != (Rect{0, 0, 10, 10}) {
		t.Fatal("square corners are a plain fill:", p.fills)
	}
}

func TestRendererTextScaleFollowsOS(t *testing.T) {
	r := &renderer{scale: 1}
	if r.fpx(10) != 10 {
		t.Fatal("no OS factor is 1")
	}
	f := 1.5
	r.osText = func() float64 { return f }
	if r.fpx(10) != 15 {
		t.Fatal("OS text size applies:", r.fpx(10))
	}
	r.cell = true
	if r.fpx(10) != 10 {
		t.Fatal("a character grid ignores it")
	}
}
