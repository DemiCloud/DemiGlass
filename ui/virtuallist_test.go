package ui

import (
	"fmt"
	"testing"
)

type vlView struct{ l *VirtualList }

func (v vlView) Draw(c *Canvas, r Rect) { v.l.Draw(c, Rect{r.X + 10, r.Y + 10, 200, 120}) }
func (v vlView) Event(e Event) bool     { return v.l.Event(e) }

func newVLSim(n int, rowH func(int) int32) (*Sim, *VirtualList, *[]int, *map[int]int) {
	var changed []int
	drawn := map[int]int{}
	l := &VirtualList{
		Selected: -1,
		Len:      func() int { return n },
		RowH:     rowH,
		OnChange: func(i int) { changed = append(changed, i) },
		Name:     func(i int) string { return fmt.Sprintf("Row #%d", i) },
		Row: func(c *Canvas, i int, r Rect) {
			drawn[i]++
			c.Text(fmt.Sprintf("Card %d", i), r.X+4, r.Y+2, 13, false, c.a.theme.Text)
		},
	}
	return NewSim(Config{Root: vlView{l}}, 300, 200), l, &changed, &drawn
}

func TestVirtualListDrawsOnlyVisibleRows(t *testing.T) {
	_, l, _, drawn := newVLSim(1_000_000, nil)
	if len(*drawn) == 0 || len(*drawn) > 20 {
		t.Fatalf("drew %d rows of a million", len(*drawn))
	}
	if l.drawn != len(*drawn) {
		t.Fatalf("drawn %d, rows %d", l.drawn, len(*drawn))
	}
	if _, ok := (*drawn)[0]; !ok {
		t.Fatal("first row missing")
	}
}

func TestVirtualListKeysAndEnd(t *testing.T) {
	s, l, changed, _ := newVLSim(1000, nil)
	s.ClickText("Card 0")
	if l.Selected != 0 {
		t.Fatalf("selected %d", l.Selected)
	}
	s.Key(scEnd)
	if l.Selected != 999 || l.top+l.fit(l.top, l.inner().H) != 1000 {
		t.Fatalf("end: selected %d top %d", l.Selected, l.top)
	}
	s.Key(scHome)
	if l.Selected != 0 || l.top != 0 {
		t.Fatalf("home: selected %d top %d", l.Selected, l.top)
	}
	s.Key(scPageDown)
	if l.Selected < 2 || l.Selected >= l.top+l.fit(l.top, l.inner().H)+l.page() {
		t.Fatalf("page down: selected %d top %d", l.Selected, l.top)
	}
	if len(*changed) < 3 {
		t.Fatalf("changes %v", *changed)
	}
}

func TestVirtualListVariableHeights(t *testing.T) {
	rh := func(i int) int32 {
		if i%2 == 0 {
			return 20
		}
		return 50
	}
	s, l, _, drawn := newVLSim(100, rh)
	if _, ok := (*drawn)[3]; ok && len(*drawn) > 5 {
		t.Fatalf("drew too many tall rows: %d", len(*drawn))
	}
	for i := 0; i < 100; i++ {
		l.Select(i)
		first := l.top
		if i < first || l.fit(first, l.inner().H) <= i-first {
			t.Fatalf("row %d not in view (top %d)", i, first)
		}
	}
	l.focused = true
	s.Key(scHome)
	if l.top != 0 {
		t.Fatalf("top %d", l.top)
	}
	if got := l.rowAt(l.inner().Y + 5); got != 0 {
		t.Fatalf("rowAt first = %d", got)
	}
	if got := l.rowAt(l.inner().Y + l.height(0) + 5); got != 1 {
		t.Fatalf("rowAt second = %d", got)
	}
}

func TestVirtualListKeyFollowsRow(t *testing.T) {
	data := []string{"a", "b", "c", "d"}
	l := &VirtualList{Selected: -1, Len: func() int { return len(data) }, Key: func(i int) string { return data[i] }}
	s := NewSim(Config{Root: vlView{l}}, 300, 200)
	l.Select(2) // "c"
	data = append([]string{"x", "y"}, data...)
	l.Refresh()
	if l.Selected != 4 {
		t.Fatalf("selected %d, want 4", l.Selected)
	}
	data = data[2:] // x and y go, c is back at 2
	l.Refresh()
	if l.Selected != 2 {
		t.Fatalf("selected %d, want 2", l.Selected)
	}
	_ = s
}

func TestVirtualListScreenReader(t *testing.T) {
	s, _, _, _ := newVLSim(5, nil)
	if _, ok := s.FindNode(RoleListItem, "Row #1"); !ok {
		t.Fatal("row not in the accessibility tree")
	}
}
