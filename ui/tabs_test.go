package ui

import "testing"

type tabsView struct{ t *Tabs }

func (v tabsView) Draw(c *Canvas, r Rect) { v.t.Draw(c, r) }
func (v tabsView) Event(e Event) bool     { return v.t.Event(e) }

func newTabsSim(w int) (*Sim, *Tabs, *[]int) {
	var got []int
	tb := &Tabs{Titles: []string{"One", "Two", "Three"}, OnChange: func(i int) { got = append(got, i) }}
	return NewSim(Config{Root: tabsView{tb}}, w, 200), tb, &got
}

func TestTabsClickAndKeys(t *testing.T) {
	s, tb, got := newTabsSim(600)
	two, ok := s.Find("Two")
	if !ok {
		t.Fatal("no Two tab")
	}
	s.Click(two.Rect.X+2, 10)
	if tb.Selected != 1 || len(*got) != 1 {
		t.Fatalf("click: selected %d, changes %v", tb.Selected, *got)
	}
	s.Key(scRight)
	if tb.Selected != 2 {
		t.Fatalf("right: %d", tb.Selected)
	}
	s.Key(scRight)
	if tb.Selected != 2 {
		t.Fatalf("right at end moved to %d", tb.Selected)
	}
	s.Key(scHome)
	if tb.Selected != 0 {
		t.Fatalf("home: %d", tb.Selected)
	}
	s.Key(scTab, "ctrl", "shift")
	if tb.Selected != 2 {
		t.Fatalf("ctrl+shift+tab should wrap to 2, got %d", tb.Selected)
	}
	s.Key(scTab, "ctrl")
	if tb.Selected != 0 {
		t.Fatalf("ctrl+tab should wrap to 0, got %d", tb.Selected)
	}
}

func TestTabsArrowsNeedFocus(t *testing.T) {
	s, tb, _ := newTabsSim(600)
	s.Key(scRight)
	if tb.Selected != 0 {
		t.Fatalf("arrows moved an unfocused strip to %d", tb.Selected)
	}
	s.Key(scTab, "ctrl")
	if tb.Selected != 1 {
		t.Fatalf("ctrl+tab works unfocused: %d", tb.Selected)
	}
}

func TestTabsNarrowShares(t *testing.T) {
	s, tb, _ := newTabsSim(150)
	s.Frame()
	var total int32
	for _, r := range tb.rects {
		total += r.W
	}
	if total > 150 {
		t.Fatalf("tabs overflow: %d > 150", total)
	}
	s.Click(tb.rects[2].X+2, 10)
	if tb.Selected != 2 {
		t.Fatalf("narrow click: %d", tb.Selected)
	}
}
