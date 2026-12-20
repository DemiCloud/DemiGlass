package main

import (
	"strings"
	"testing"

	"github.com/DemiCloud/DemiGlass/ui"
)

func TestGalleryExpanderHitsItsText(t *testing.T) {
	s, sim := realGallery(0)
	r := rowOf(sim, "▸ Details")
	if r < 0 {
		t.Fatalf("no expander:\n%s", sim.Grid())
	}
	c := colOf(sim, r, "Details")
	sim.Click(c+2, r-1) // the row above the text is not the header
	sim.Click(c+2, r+1) // nor the one below
	if s.exp.Open {
		t.Fatal("a click beside the expander's text opened it")
	}
	sim.Click(c+2, r)
	if !s.exp.Open || rowOf(sim, "Hidden until expanded") < 0 {
		t.Errorf("a click on the text did not open it:\n%s", sim.Grid())
	}
	if rowOf(sim, "▾ Details") != r {
		t.Errorf("open arrow moved off row %d:\n%s", r, sim.Grid())
	}
}

func TestGalleryTreeFocusIsOnTheRow(t *testing.T) {
	_, sim := realGallery(2)
	// a blank cell of the tree pane, and the row we select
	empty := func() (int, int) { return 5, gridRows - 8 }
	ec, er := empty()
	before := sim.Bg(ec, er)
	row := rowOf(sim, "Notes.md")
	sim.Click(colOf(sim, row, "Notes.md")+1, row)
	if after := sim.Bg(ec, er); after != before {
		t.Errorf("focusing the tree changed its pane background %v -> %v", before, after)
	}
	if sim.Bg(5, row) == before {
		t.Error("the focused row is not marked")
	}
	// the corners and edges of the pane stay put too
	for _, p := range [][2]int{{1, 6}, {20, gridRows - 4}, {gridCols/3 - 4, 12}} {
		if sim.Bg(p[0], p[1]) != before && sim.Rune(p[0], p[1]) == 0 && p[1] != row {
			t.Errorf("cell %v differs from the pane background", p)
		}
	}
}

func TestGallerySpinBothArrows(t *testing.T) {
	s, sim := realGallery(2)
	r := rowOf(sim, "2.0")
	if r < 0 || !strings.Contains(sim.Line(r), "▴") || !strings.Contains(sim.Line(r), "▾") {
		t.Fatalf("spin row %d lacks both arrows: %q", r, sim.Line(r))
	}
	up, down := colOf(sim, r, "▴"), colOf(sim, r, "▾")
	if down <= up {
		t.Fatalf("arrows out of order: up %d down %d", up, down)
	}
	sim.Click(up, r)
	if s.spin.Value != 2.5 {
		t.Errorf("up arrow: value %v, want 2.5", s.spin.Value)
	}
	sim.Click(down, r)
	sim.Click(down, r)
	if s.spin.Value != 1.5 {
		t.Errorf("down arrow twice: value %v, want 1.5", s.spin.Value)
	}
}

func TestGallerySwitchOnOff(t *testing.T) {
	s, sim := realGallery(2)
	r := rowOf(sim, "Notifications")
	if r < 0 || !strings.Contains(sim.Line(r), "[ •]") {
		t.Fatalf("switch should read on: %q", sim.Line(r))
	}
	c := colOf(sim, r, "[ •]")
	sim.Click(c+1, r)
	if s.sw.On || !strings.Contains(sim.Line(r), "[• ]") {
		t.Errorf("after click: On=%v line %q", s.sw.On, sim.Line(r))
	}
	for i := 0; i < 40 && !sim.Reverse(c, r); i++ {
		sim.Key(ui.KeyTab)
	}
	if !sim.Reverse(c, r) {
		t.Errorf("switch never shows reverse video when tabbed to")
	}
}

func TestGalleryGroupFrameAndDivider(t *testing.T) {
	_, sim := realGallery(0)
	g := sim.Grid()
	for _, want := range []string{"┌Schedule", "┐", "└", "┘", "│ YYYY-MM-DD"} {
		if !strings.Contains(g, want) {
			t.Errorf("group frame lacks %q", want)
		}
	}
	_, sim = realGallery(2)
	r := rowOf(sim, "Notes.md")
	if r < 0 || !strings.Contains(sim.Line(r), "│") {
		t.Errorf("splitter divider not drawn on %q", sim.Line(r))
	}
}
