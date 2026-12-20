package main

import (
	"testing"

	"github.com/DemiCloud/DemiGlass/ui"
)

// grab remembers the Canvas of the last frame, so a test can measure.
type grab struct {
	lazy
	c **ui.Canvas
}

func (g grab) Draw(c *ui.Canvas, r ui.Rect) { *g.c = c; g.lazy.Draw(c, r) }

// The date picker must stay whole at large OS text sizes with no per-size
// geometry in the gallery: the layout negotiates it, so the picker is at
// least as wide as its own minimum.
func TestOverviewDateAtLargeText(t *testing.T) {
	for _, f := range []float64{1, 1.5, 2.25} {
		var c *ui.Canvas
		s := &gallery{}
		sim := ui.NewSim(ui.Config{Root: grab{lazy{s}, &c}}, 1400, 900)
		s.app = sim.App()
		s.page, s.tabs.Selected = 2, 0
		sim.SetTextScale(f)

		date, ok := sim.FindNode(ui.RoleEdit, "Date")
		if !ok {
			t.Fatalf("%.2fx: date picker not drawn", f)
		}
		need, _ := s.date.Measure(c)
		if date.R.W < need.Min {
			t.Errorf("%.2fx: date picker is %dpx wide, needs %dpx", f, date.R.W, need.Min)
		}
	}
}
