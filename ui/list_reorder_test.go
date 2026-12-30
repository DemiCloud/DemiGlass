package ui

import (
	"slices"
	"testing"
)

type fullList struct{ listView }

func (v fullList) Draw(c *Canvas, r Rect) { v.l.Draw(c, r) }

func TestListReorderAndRemove(t *testing.T) {
	var removed []int
	opened := 0
	l := &List{Items: []string{"a", "b", "c", "d"}}
	l.OnMove = func(from, to int) {
		v := l.Items[from]
		l.Items = slices.Insert(slices.Delete(l.Items, from, from+1), to, v)
	}
	l.OnRemove = func(i int) { removed = append(removed, i) }
	s := NewSim(Config{Root: fullList{listView{l}}}, 300, 300)
	defer s.Close()
	s.Frame()
	mid := func(i int) int32 { return l.inner().Y + int32(i)*l.rowH + l.rowH/2 }
	want := func(what string, sel int, items ...string) {
		t.Helper()
		if !slices.Equal(l.Items, items) || l.Selected != sel {
			t.Errorf("%s: %v selected %d, want %v selected %d", what, l.Items, l.Selected, items, sel)
		}
	}
	drag := func(from, to int32) {
		s.send(Event{Kind: EventMouseDown, X: 20, Y: from, Button: 1, Clicks: 1})
		s.Move(20, to)
		s.Frame()
		s.send(Event{Kind: EventMouseUp, X: 20, Y: to, Button: 1})
		s.Frame()
	}
	drag(mid(0), mid(2)+l.rowH/4)
	want("drag down", 2, "b", "c", "a", "d")
	drag(mid(3), mid(0)-l.rowH/4)
	want("drag up", 0, "d", "b", "c", "a")
	s.Key(scDown, "alt")
	want("Alt+Down", 1, "b", "d", "c", "a")
	s.Key(scUp, "alt")
	want("Alt+Up", 0, "d", "b", "c", "a")

	s.Key(scDelete)
	s.Click(l.inner().X+l.inner().W-l.rowH/2, mid(2))
	if !slices.Equal(removed, []int{0, 2}) {
		t.Errorf("removed %v, want [0 2]", removed)
	}
	want("removal asks only", 0, "d", "b", "c", "a")

	// Double click opens a dialog; moving afterwards must not drag the row.
	l.OnActivate = func(int) { opened++; s.App().PushModal(&Dialog{Title: "Rename"}) }
	s.DoubleClick(20, mid(1))
	s.App().PopModal()
	s.Frame()
	s.Move(20, mid(3))
	s.Frame()
	s.Click(20, mid(1))
	if opened != 1 {
		t.Errorf("opened %d times, want 1", opened)
	}
	want("after the dialog", 1, "d", "b", "c", "a")
}

func TestListReorderCell(t *testing.T) {
	l := &List{Items: []string{"one", "two", "six"}}
	var moved [2]int
	l.OnMove = func(from, to int) { moved = [2]int{from, to} }
	l.OnRemove = func(int) {}
	s := NewCellSim(Config{Root: fullList{listView{l}}}, 30, 10)
	s.Frame()
	y := int(l.inner().Y) / cellH
	s.send(Event{Kind: EventMouseDown, X: cellW * 3, Y: int32(y*cellH + cellH/2), Button: 1, Clicks: 1})
	s.Move(3, y+2)
	s.Frame()
	preview := s.Grid()
	s.send(Event{Kind: EventMouseUp, X: cellW * 3, Y: int32((y+2)*cellH + cellH/2), Button: 1})
	if moved != [2]int{0, 2} {
		t.Errorf("moved %v, want [0 2]", moved)
	}
	t.Log("\n" + preview)
}
