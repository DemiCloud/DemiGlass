package ui

import "testing"

type countView struct{ n *int }

func (v countView) Draw(c *Canvas, r Rect) { c.Button("Go", 10, 10, 0, func() { *v.n++ }) }
func (countView) Event(Event) bool         { return false }

// A button acts when the mouse is released over it, not when it goes down,
// and moving off before the release takes the press back.
func TestButtonActsOnRelease(t *testing.T) {
	var n int
	s := NewSim(Config{Root: countView{&n}}, 300, 100)
	b, _ := s.FindNode(RoleButton, "Go")
	x, y := b.R.X+b.R.W/2, b.R.Y+b.R.H/2
	s.Move(x, y)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	if n != 0 {
		t.Fatal("acted on press")
	}
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
	if n != 1 {
		t.Fatalf("release over the button: %d actions, want 1", n)
	}
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.Move(250, 90)
	s.send(Event{Kind: EventMouseUp, X: 250, Y: 90, Button: 1})
	if n != 1 {
		t.Fatalf("release away from the button acted: %d", n)
	}
	s.Click(x, y)
	if n != 2 {
		t.Fatalf("click: %d actions, want 2", n)
	}
}
