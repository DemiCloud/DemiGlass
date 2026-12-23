package ui

import (
	"testing"
	"time"
)

type tipView struct{ l *Label }

func (v tipView) Draw(c *Canvas, r Rect) {
	c.Tooltip(Rect{20, 20, 80, 30}, "Hint text")
	v.l.Draw(c, 20, 100, 60)
}
func (v tipView) Event(e Event) bool { return false }

func TestTooltipDelayAndDismiss(t *testing.T) {
	s := NewSim(Config{Root: tipView{&Label{Text: "x"}}}, 300, 200)
	s.Move(30, 30)
	if s.Has("Hint text") {
		t.Fatal("tooltip shows at once")
	}
	s.Advance(300 * time.Millisecond)
	if s.Has("Hint text") {
		t.Fatal("tooltip shows early")
	}
	s.Advance(300 * time.Millisecond)
	if !s.Has("Hint text") {
		t.Fatal("tooltip missing after the delay")
	}
	s.Move(31, 31)
	if s.Has("Hint text") {
		t.Fatal("moving should dismiss")
	}
	s.Advance(600 * time.Millisecond)
	if !s.Has("Hint text") {
		t.Fatal("tooltip should return after resting")
	}
	s.Key(scDown)
	if s.Has("Hint text") {
		t.Fatal("a key should dismiss")
	}
	s.Advance(600 * time.Millisecond)
	if s.Has("Hint text") {
		t.Fatal("stays dismissed until the pointer moves")
	}
	s.Move(31, 32)
	s.Advance(600 * time.Millisecond)
	s.Click(31, 32)
	if s.Has("Hint text") {
		t.Fatal("a click should dismiss")
	}
	s.Move(250, 150)
	s.Advance(600 * time.Millisecond)
	if s.Has("Hint text") {
		t.Fatal("no tooltip off the rectangle")
	}
}

func TestTooltipClippedInWindow(t *testing.T) {
	s := NewSim(Config{Root: tipView{&Label{Text: "x"}}}, 110, 60)
	s.Move(95, 45)
	s.Advance(600 * time.Millisecond)
	h, ok := s.Find("Hint text")
	if !ok || h.Rect.X < 0 || h.Rect.X+h.Rect.W > 110 {
		t.Fatalf("tooltip outside the window: %v", h.Rect)
	}
}

func TestLabel(t *testing.T) {
	l := &Label{Text: "one two three four five six seven", Wrap: true}
	s := NewSim(Config{Root: tipView{l}}, 300, 200)
	var wrapped, flat int32
	s.Frame()
	c := &Canvas{s.App()}
	wrapped = l.Draw(c, 0, 0, 60)
	l.Wrap = false
	flat = l.Draw(c, 0, 0, 60)
	if wrapped <= flat || flat != c.LineHeight(13, false) {
		t.Fatalf("heights: wrapped %d flat %d", wrapped, flat)
	}
	if _, ok := s.Find("…"); !ok {
		s.Frame()
	}
	found := false
	for _, x := range s.Texts() {
		if len(x.Text) > 0 && x.Text[len(x.Text)-len("…"):] == "…" {
			found = true
		}
	}
	if !found {
		t.Fatalf("not ellipsized: %s", s.Dump())
	}
}

type longTipView struct{ text string }

func (v longTipView) Draw(c *Canvas, r Rect) { c.Tooltip(Rect{20, 20, 80, 30}, v.text) }
func (v longTipView) Event(e Event) bool     { return false }

func TestTooltipWrapsAndBreaks(t *testing.T) {
	s := NewSim(Config{Root: longTipView{"First line\nthen a long second sentence that cannot fit on one line of the tip, so it wraps at a maximum width instead of leaving the window"}}, 500, 300)
	s.Move(30, 30)
	s.Advance(600 * time.Millisecond)
	if !s.Has("First line") || s.Has("First line\nthen") {
		t.Fatal("a newline must break the tip into lines")
	}
	if s.Has("then a long second sentence that cannot fit on one line of the tip, so it wraps at a maximum width instead of leaving the window") {
		t.Fatal("a long line must wrap")
	}
}
