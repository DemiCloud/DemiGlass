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
