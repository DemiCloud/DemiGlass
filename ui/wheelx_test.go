package ui

import "testing"

// The horizontal wheel scrolls a table sideways, right for positive, and
// stops at both ends.
func TestWheelXTable(t *testing.T) {
	tb := &Table{
		Columns: []Column{{Title: "Name", Width: 100}, {Title: "Size", Width: 100}, {Title: "Tag", Width: 100}},
		Len:     func() int { return len(tblData) },
		Cell:    func(r, c int) string { return tblData[r][c] },
	}
	s := NewSim(Config{Root: tblView{tb}}, 200, 200)
	s.Frame()
	s.Move(50, 60)
	s.send(Event{Kind: EventWheelX, Wheel: 1})
	if tb.scrollX <= 0 {
		t.Fatalf("scrollX = %d after a right turn", tb.scrollX)
	}
	s.send(Event{Kind: EventWheelX, Wheel: 50})
	if max := tb.total - tb.rect.W; tb.scrollX != max {
		t.Fatalf("scrollX = %d, want the end %d", tb.scrollX, max)
	}
	s.send(Event{Kind: EventWheelX, Wheel: -50})
	if tb.scrollX != 0 {
		t.Fatalf("scrollX = %d, want 0", tb.scrollX)
	}
}

// The horizontal wheel pans a timeline without zooming it.
func TestWheelXTimeline(t *testing.T) {
	s, tl, _ := newTimelineSim(tlEvents(50), 800, 300)
	s.Frame()
	lo, hi := tl.lo, tl.hi
	s.Move(400, 150)
	s.send(Event{Kind: EventWheelX, Wheel: 1})
	if tl.lo <= lo || tl.hi-tl.lo != hi-lo {
		t.Fatalf("view %d..%d from %d..%d: want a pan to the right", tl.lo, tl.hi, lo, hi)
	}
}
