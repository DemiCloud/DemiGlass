package ui

import (
	"strings"
	"testing"
	"time"
)

func press(s *Sim, x, y int32) {
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
}

func TestFieldTripleClick(t *testing.T) {
	s, v, _ := newEditSim(t)
	v.f.Text = "alpha beta gamma"
	s.Frame()
	s.Move(30, 25)
	press(s, 30, 25)
	press(s, 30, 25)
	if lo, hi := v.f.span(); v.f.Text[lo:hi] != "alpha" {
		t.Fatalf("double: %q", v.f.Text[lo:hi])
	}
	press(s, 30, 25)
	if lo, hi := v.f.span(); v.f.Text[lo:hi] != v.f.Text {
		t.Fatalf("triple: %q", v.f.Text[lo:hi])
	}
	// A pause starts the count over.
	s.Advance(time.Second)
	press(s, 30, 25)
	if lo, hi := v.f.span(); lo != hi {
		t.Fatalf("slow click selected %q", v.f.Text[lo:hi])
	}
}

func TestTextAreaTripleClick(t *testing.T) {
	s, v, _ := newEditSim(t)
	v.ta.Set("one two\nthree four\nfive")
	s.Frame()
	y := int32(60 + 10 + 18 + 5) // second line
	press(s, 100, y)
	press(s, 100, y)
	press(s, 100, y)
	if got := v.ta.selected(); got != "three four" {
		t.Fatalf("triple: %q", got)
	}
}

func TestTextAreaDragAutoScroll(t *testing.T) {
	s, v, _ := newEditSim(t)
	v.ta.Set(strings.Repeat("line\n", 40) + "end")
	s.Frame()
	s.Move(40, 70)
	s.send(Event{Kind: EventMouseDown, X: 40, Y: 70, Button: 1, Clicks: 1})
	s.Move(40, 250) // held below the box
	top := v.ta.top
	for range 10 {
		s.Advance(50 * time.Millisecond)
	}
	if v.ta.top <= top || v.ta.top < 8 {
		t.Fatalf("did not scroll: top %d", v.ta.top)
	}
	if v.ta.row < v.ta.top {
		t.Fatalf("caret %d above top %d", v.ta.row, v.ta.top)
	}
	if got := strings.Count(v.ta.selected(), "\n"); got < 8 {
		t.Fatalf("selection spans %d breaks", got)
	}
	if !s.App().dirty {
		t.Fatal("not redrawing while dragging")
	}
	s.Move(40, 40) // above the box: scrolls back
	for range 40 {
		s.Advance(50 * time.Millisecond)
	}
	if v.ta.top != 0 {
		t.Fatalf("scroll back: top %d", v.ta.top)
	}
	s.send(Event{Kind: EventMouseUp, X: 40, Y: 40, Button: 1})
}
