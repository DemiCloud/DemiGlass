package ui

import "testing"

func TestSpinScrub(t *testing.T) {
	s, sp, got := newSpinSim()
	x, y := sp.rect.X+20, sp.rect.Y+5
	s.Move(x, y)
	if s.App().win.cursor != CursorResizeH {
		t.Fatalf("cursor over text: %v", s.App().win.cursor)
	}
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.Move(x+2, y) // under the threshold
	if sp.Value != 0 || sp.scrub {
		t.Fatalf("tiny move scrubbed: %v", sp.Value)
	}
	s.Move(x+12, y) // 12px: two steps of 0.5
	s.Move(x+30, y) // 30px in all: five steps
	if sp.Value != 2.5 || sp.editing {
		t.Fatalf("scrub right: %v editing %v", sp.Value, sp.editing)
	}
	s.Move(x+300, y) // beyond the box and on: clamps at Max
	if sp.Value != 10 {
		t.Fatalf("scrub past the box: %v", sp.Value)
	}
	s.Move(x+300-12, y)
	if sp.Value != 9 {
		t.Fatalf("scrub back: %v", sp.Value)
	}
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
	if sp.editing || sp.pressed {
		t.Fatal("a scrub should not start editing")
	}
	n := len(*got)
	s.Move(x+50, y)
	if sp.Value != 9 || len(*got) != n {
		t.Fatalf("moved after release: %v", sp.Value)
	}
	// Shift is ten times as fast.
	sp.Value = 0
	shiftHeld = true
	defer func() { shiftHeld = false }()
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.Move(x+6, y)
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
	if sp.Value != 5 {
		t.Fatalf("shift scrub: %v", sp.Value)
	}
}

func TestSpinScrubVersusClick(t *testing.T) {
	s, sp, _ := newSpinSim()
	x, y := sp.rect.X+20, sp.rect.Y+5
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.Move(x+1, y)
	s.send(Event{Kind: EventMouseUp, X: x + 1, Y: y, Button: 1})
	if !sp.editing || sp.Value != 0 {
		t.Fatalf("press without movement should edit: %v", sp.editing)
	}
	s.Move(x, y)
	if s.App().win.cursor == CursorResizeH {
		t.Fatal("resize cursor while editing")
	}
	// Scrubbing while editing drops the text.
	s.Type("7")
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.Move(x+12, y)
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
	if sp.editing || sp.Value != 1 {
		t.Fatalf("scrub while editing: %v %v", sp.editing, sp.Value)
	}
}
