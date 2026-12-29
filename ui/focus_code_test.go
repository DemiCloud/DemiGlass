package ui

import "testing"

type twoGrids struct{ a, b *VirtualGrid }

func (v twoGrids) Draw(c *Canvas, r Rect) {
	v.a.Draw(c, Rect{X: r.X, Y: r.Y, W: r.W, H: 200})
	v.b.Draw(c, Rect{X: r.X, Y: r.Y + 200, W: r.W, H: 200})
}
func (v twoGrids) Event(e Event) bool { x, y := v.a.Event(e), v.b.Event(e); return x || y }

func TestFocusFromCode(t *testing.T) {
	var a, b VirtualGrid
	for _, g := range []*VirtualGrid{&a, &b} {
		g.Len = func() int { return 4 }
		g.Selected = -1
	}
	var activated, menus int
	b.OnActivate = func(int) { activated++ }
	b.Cell = func(c *Canvas, i int, r Rect) {
		c.ContextMenu(r, func() []MenuItem { return []MenuItem{{Label: "Open", Do: func() { menus++ }}} })
	}
	s := NewSim(Config{Root: twoGrids{&a, &b}}, 400, 400)
	defer s.Close()

	s.Click(20, 20) // a has the keys by a click
	was := a.Selected
	s.App().Focus(&b)
	s.Frame()
	s.Key(scRight)
	if b.Selected != 0 || a.Selected != was {
		t.Fatalf("after Focus(b): a=%d b=%d, want a=%d b=0", a.Selected, b.Selected, was)
	}
	s.Key(scReturn)
	s.DoubleClick(20, 220)
	if activated != 2 {
		t.Errorf("activated %d times, want 2 (Enter and double click)", activated)
	}
	s.RightClick(20, 220)
	if err := s.ClickText("Open"); err != nil || menus != 1 {
		t.Errorf("context menu: menus=%d err=%v", menus, err)
	}
	s.App().Focus(nil)
	s.Frame()
	s.Key(scRight)
	if b.Selected != 0 {
		t.Errorf("b moved to %d after Focus(nil)", b.Selected)
	}
}
