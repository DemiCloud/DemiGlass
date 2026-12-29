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

func TestClickKeepsKeyboardFocus(t *testing.T) {
	var a, b VirtualGrid
	for _, g := range []*VirtualGrid{&a, &b} {
		g.Len = func() int { return 40 }
		g.Selected = -1
	}
	b.Cell = func(c *Canvas, i int, r Rect) {
		c.ContextMenu(r, func() []MenuItem { return []MenuItem{{Label: "Open"}} })
	}
	s := NewSim(Config{Root: twoGrids{&a, &b}}, 400, 400)
	defer s.Close()

	moves := func(what string) {
		t.Helper()
		was := b.Selected
		s.Key(scRight)
		if b.Selected != was+1 || a.Selected != -1 {
			t.Errorf("%s: a=%d b=%d, want a=-1 b=%d", what, a.Selected, b.Selected, was+1)
		}
	}
	s.App().Focus(&b)
	s.Frame()
	s.Click(20, 220)
	s.Frame()
	moves("click on the focused grid")
	s.RightClick(20, 220)
	if err := s.ClickText("Open"); err != nil {
		t.Fatal(err)
	}
	moves("after a context menu item")
	s.App().Focus(&a)
	s.Frame()
	s.Key(scTab)
	s.Click(20, 220)
	moves("click after Tab")
}
