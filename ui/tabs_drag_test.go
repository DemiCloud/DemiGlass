package ui

import "testing"

func TestTabsDragReorder(t *testing.T) {
	s, tb, _ := newTabsSim(600)
	var moves [][2]int
	tb.Reorderable = true
	tb.OnMove = func(from, to int) { moves = append(moves, [2]int{from, to}) }
	one, _ := s.Find("One")
	three, _ := s.Find("Three")
	s.send(Event{Kind: EventMouseDown, X: one.Rect.X + 2, Y: 10, Button: 1, Clicks: 1})
	s.Move(three.Rect.X+2, 10)
	s.send(Event{Kind: EventMouseUp, X: three.Rect.X + 2, Y: 10, Button: 1})
	if got := tb.Titles; got[0] != "Two" || got[1] != "Three" || got[2] != "One" {
		t.Fatalf("titles %v", got)
	}
	if tb.Selected != 2 || len(moves) == 0 || moves[len(moves)-1][1] != 2 {
		t.Fatalf("selected %d moves %v", tb.Selected, moves)
	}
}

func TestTabsNoDragUnlessReorderable(t *testing.T) {
	s, tb, _ := newTabsSim(600)
	one, _ := s.Find("One")
	three, _ := s.Find("Three")
	s.send(Event{Kind: EventMouseDown, X: one.Rect.X + 2, Y: 10, Button: 1, Clicks: 1})
	s.Move(three.Rect.X+2, 10)
	s.send(Event{Kind: EventMouseUp, X: three.Rect.X + 2, Y: 10, Button: 1})
	if tb.Titles[0] != "One" {
		t.Fatalf("titles %v", tb.Titles)
	}
}

func TestTabsContextMenu(t *testing.T) {
	s, tb, _ := newTabsSim(600)
	var asked []int
	tb.OnMenu = func(i int) []MenuItem {
		asked = append(asked, i)
		return []MenuItem{{Label: "Close tab"}}
	}
	two, _ := s.Find("Two")
	s.send(Event{Kind: EventMouseDown, X: two.Rect.X + 2, Y: 10, Button: 3, Clicks: 1})
	if len(asked) != 1 || asked[0] != 1 || tb.Selected != 0 {
		t.Fatalf("asked %v selected %d", asked, tb.Selected)
	}
	if !s.Has("Close tab") {
		t.Fatal("menu not shown")
	}
}
