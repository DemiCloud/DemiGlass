package ui

import "testing"

type btnView struct{}

func (btnView) Draw(c *Canvas, r Rect) {
	c.Button("Scan", 10, 10, 0, func() {})
	c.Button("A label longer than the minimum width", 10, 60, 0, func() {})
	c.Button("Go ▼", 10, 110, 0, func() {})
}
func (btnView) Event(Event) bool { return false }

// A label is centred in its button, also when the width is the minimum.
func TestButtonLabelCentred(t *testing.T) {
	s := NewSim(Config{Root: btnView{}}, 500, 200)
	for _, name := range []string{"Scan", "A label longer than the minimum width", "Go"} {
		n, ok := s.FindNode(RoleButton, name)
		if !ok {
			t.Fatalf("no button %q", name)
		}
		seen, ok := s.Find(name)
		if !ok {
			t.Fatalf("no text %q", name)
		}
		l, r := seen.Rect.X-n.R.X, n.R.X+n.R.W-(seen.Rect.X+seen.Rect.W)
		if name == "Go" { // the arrow shares the right-hand side
			continue
		}
		if d := l - r; d < -1 || d > 1 {
			t.Errorf("%q: %d left, %d right of the label", name, l, r)
		}
	}
}

// A held left button over a button darkens it; letting go restores it.
func TestButtonPressedShade(t *testing.T) {
	s := NewSim(Config{Root: btnView{}}, 500, 200)
	n, _ := s.FindNode(RoleButton, "Scan")
	x, y := n.R.X+n.R.W/2, n.R.Y+2
	px := func() [3]uint8 {
		i := (int(y)*s.p.w + int(x)) * 4
		return [3]uint8{s.p.buf[i], s.p.buf[i+1], s.p.buf[i+2]}
	}
	s.Move(x, y)
	hover := px()
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	down := px()
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
	if down[0] >= hover[0] && down[1] >= hover[1] && down[2] >= hover[2] {
		t.Fatalf("pressed %v not darker than hovered %v", down, hover)
	}
	if px() != hover {
		t.Fatalf("after release %v, want hovered %v", px(), hover)
	}
}
