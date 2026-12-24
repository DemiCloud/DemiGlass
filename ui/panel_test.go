package ui

import "testing"

type panelBody struct{ keys int }

func (b *panelBody) Draw(c *Canvas, r Rect) {
	c.Text("Hello Alice", r.X+8, r.Y+8, 13, false, c.a.theme.Text)
}
func (b *panelBody) Event(e Event) bool {
	if e.Kind == EventKey {
		b.keys++
		return true
	}
	return false
}

func newPanelSim(t *testing.T) (*Sim, *Panel, *panelBody) {
	t.Helper()
	s := NewSim(Config{}, 800, 600)
	body := &panelBody{}
	p := &Panel{Title: "Sensor", Body: body, Size: Size{300, 200}, Resizable: true}
	p.Open(s.App())
	s.Frame()
	return s, p, body
}

func drag(s *Sim, x0, y0, x1, y1 int32) {
	s.Move(x0, y0)
	s.send(Event{Kind: EventMouseDown, X: x0, Y: y0, Button: 1, Clicks: 1})
	s.Move(x1, y1)
	s.send(Event{Kind: EventMouseUp, X: x1, Y: y1, Button: 1})
}

func TestPanelDrawsAndMovesByTitle(t *testing.T) {
	s, p, _ := newPanelSim(t)
	if !s.Has("Hello Alice") || !s.Has("Sensor") {
		t.Fatalf("panel not drawn:\n%s", s.Dump())
	}
	r := p.r
	if r.W != 300 || r.H != 200 {
		t.Fatalf("size %v", r)
	}
	drag(s, r.X+50, r.Y+10, r.X+90, r.Y+50)
	if p.r.X != r.X+40 || p.r.Y != r.Y+40 || p.r.W != r.W {
		t.Fatalf("moved to %v from %v", p.r, r)
	}
}

func TestPanelResizeAndClamp(t *testing.T) {
	s, p, _ := newPanelSim(t)
	r := p.r
	drag(s, r.X+r.W-1, r.Y+r.H/2, r.X+r.W+49, r.Y+r.H/2)
	if p.r.W != r.W+50 || p.r.X != r.X {
		t.Fatalf("resized to %v from %v", p.r, r)
	}
	drag(s, p.r.X+p.r.W/2, p.r.Y+10, 5000, -500)
	if p.r.X >= 800 || p.r.Y < 0 {
		t.Fatalf("not clamped: %v", p.r)
	}
}

func TestPanelCloseAndRaise(t *testing.T) {
	s, p, _ := newPanelSim(t)
	closed := 0
	p.OnClose = func() { closed++ }
	q := &Panel{Title: "Other", Body: &panelBody{}, Size: Size{200, 150}, Pos: Point{10, 10}}
	q.Open(s.App())
	s.Frame()
	a := s.App()
	if a.panels[1] != q || a.active != q {
		t.Fatal("q should be in front")
	}
	s.Click(p.r.X+p.r.W-5, p.r.Y+p.r.H-30) // body of p, clear of q
	if a.panels[1] != p || a.active != p {
		t.Fatal("click should raise p")
	}
	s.Click(p.r.X+p.r.W-5, p.r.Y+5) // close button
	if closed != 1 || len(a.panels) != 1 {
		t.Fatalf("closed=%d panels=%d", closed, len(a.panels))
	}
	p.Close()
	if closed != 1 {
		t.Fatal("second Close must do nothing")
	}
}

func TestPanelKeysAndHoverBlock(t *testing.T) {
	s, p, body := newPanelSim(t)
	s.Key(0x04)
	if body.keys != 1 {
		t.Fatal("active panel should get keys")
	}
	a := s.App()
	a.mx, a.my = p.r.X+20, p.r.Y+60
	a.cover = []Rect{p.r}
	if a.hovered(0, 0, 800, 600) {
		t.Fatal("page under a panel must not see the pointer")
	}
}
