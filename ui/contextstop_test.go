package ui

import "testing"

type ctxView struct{ draw func(*Canvas) }

func (v *ctxView) Draw(c *Canvas, _ Rect) { v.draw(c) }
func (v *ctxView) Event(Event) bool       { return false }

// A context area with nothing to focus is a Tab stop in draw order.
func TestContextAreaStop(t *testing.T) {
	var picked string
	menu := func() []MenuItem {
		return []MenuItem{{Label: "Reset", Do: func() { picked = "reset" }}}
	}
	s := NewSim(Config{Root: &ctxView{func(c *Canvas) {
		c.Button("Before", 10, 10, ButtonNormal, func() {})
		c.ContextMenu(Rect{10, 60, 200, 100}, menu)
		c.Button("After", 10, 200, ButtonNormal, func() {})
		// Around a button, so no stop of its own.
		c.ContextMenu(Rect{0, 190, 400, 100}, menu)
	}}}, 400, 300)
	a := s.App()
	if n := len(a.stops); n != 3 {
		t.Fatalf("%d stops, want 3", n)
	}
	s.Key(scTab)
	s.Key(scTab)
	if a.focusKey != any(areaStop(0)) {
		t.Fatalf("focus %v, want the area", a.focusKey)
	}
	s.Key(scReturn)
	s.Key(scDown)
	s.Key(scReturn)
	if picked != "reset" {
		t.Errorf("picked %q", picked)
	}
}
