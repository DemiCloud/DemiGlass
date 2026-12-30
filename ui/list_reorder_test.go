package ui

import (
	"os"
	"slices"
	"strings"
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

func TestListButtonsAndLift(t *testing.T) {
	var edited, removed []int
	l := &List{Items: []string{"alpha", "beta", "gamma", "delta"}, Selected: -1}
	l.OnMove = func(int, int) {}
	l.OnEdit = func(i int) { edited = append(edited, i) }
	l.OnRemove = func(i int) { removed = append(removed, i) }
	s := NewSim(Config{Root: fullList{listView{l}}}, 300, 160)
	defer s.Close()
	s.Frame()
	in := l.inner()
	mid := func(i int) int32 { return in.Y + int32(i)*l.rowH + l.rowH/2 }
	s.Click(in.X+in.W-l.rowH-l.rowH/2, mid(1))
	s.Click(in.X+in.W-l.rowH/2, mid(2))
	if !slices.Equal(edited, []int{1}) || !slices.Equal(removed, []int{2}) || l.Selected != -1 {
		t.Errorf("edited %v removed %v selected %d", edited, removed, l.Selected)
	}
	s.send(Event{Kind: EventMouseDown, X: 10, Y: mid(0), Button: 1, Clicks: 1})
	s.Move(40, mid(2)-l.rowH/6)
	s.Frame()
	if y := l.liftY(); y != mid(2)-l.rowH/6-l.rowH/2 || l.target() != 2 {
		t.Errorf("lifted to %d, target %d", y, l.target())
	}
	if path := os.Getenv("SHOT"); path != "" {
		if err := s.PNG(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestListMenu(t *testing.T) {
	var asked []int
	l := &List{Items: []string{"alpha", "beta"}, Selected: -1}
	l.OnMenu = func(i int) []MenuItem {
		asked = append(asked, i)
		return []MenuItem{{Label: "Open"}}
	}
	s := NewSim(Config{Root: fullList{listView{l}}}, 300, 200)
	defer s.Close()
	s.Frame()
	in := l.inner()
	mid := func(i int) int32 { return in.Y + int32(i)*l.rowH + l.rowH/2 }
	shut := func() {
		t.Helper()
		s.Frame()
		if !s.Has("Open") {
			t.Error("no menu")
		}
		s.Key(scEscape)
		s.Frame()
	}
	s.Click(in.X+in.W-l.rowH/2, mid(1))
	shut()
	if l.Selected != -1 {
		t.Errorf("the ⋮ button selected row %d", l.Selected)
	}
	s.RightClick(20, mid(0))
	shut()
	s.Key(scF10, "shift")
	shut()
	s.RightClick(20, mid(4))
	shut()
	if !slices.Equal(asked, []int{1, 0, 0, -1}) {
		t.Errorf("menus asked for %v", asked)
	}
}

func TestListAddRow(t *testing.T) {
	cell := &List{Selected: -1, OnAdd: func(int32, int32) {}}
	term := NewCellSim(Config{Root: fullList{listView{cell}}}, 30, 8)
	term.Frame()
	if g := term.Grid(); !strings.Contains(g, "╌╌ + ╌╌") {
		t.Errorf("no add row on a terminal:\n%s", g)
	}

	var l *List
	adds := 0
	var x, y int32
	l = &List{Selected: -1, AddLabel: "Add server", OnAdd: func(px, py int32) { adds, x, y = adds+1, px, py }}
	s := NewSim(Config{Root: fullList{listView{l}}}, 240, 140)
	defer s.Close()
	s.Frame()

	// Empty: the row is the only stop, and Enter and Space use it.
	s.Key(scTab)
	s.Key(scReturn)
	s.Key(scSpace)
	if adds != 2 || x <= 0 || y <= 0 {
		t.Fatalf("keys on the empty list: %d adds at %d,%d", adds, x, y)
	}
	if err := s.Invoke(RoleButton, "Add server"); err != nil || adds != 3 {
		t.Fatalf("Invoke: %v, %d adds\n%s", err, adds, s.Dump())
	}

	l.Items, l.Selected = []string{"alpha", "beta"}, 0
	s.Key(scDown)
	s.Key(scDown) // onto the add row
	s.Key(scDown)
	if l.Selected != 1 || !l.atAdd() {
		t.Fatalf("Down: Selected %d, atAdd %v", l.Selected, l.atAdd())
	}
	s.Key(scReturn)
	if adds != 4 {
		t.Fatalf("Enter on the add row: %d adds", adds)
	}
	s.Key(scUp)
	if l.Selected != 1 || l.atAdd() {
		t.Fatalf("Up: Selected %d, atAdd %v", l.Selected, l.atAdd())
	}
	s.Key(scDown)
	l.Selected = 0 // the program's own choice takes the keys with it
	if l.atAdd() {
		t.Fatal("still on the add row after Selected changed")
	}

	r := l.rowRect(len(l.Items))
	s.Click(r.X+r.W/2, r.Y+r.H/2)
	if adds != 5 || l.Selected != 0 || x != r.X+r.W/2 {
		t.Fatalf("click: %d adds at %d, Selected %d", adds, x, l.Selected)
	}
	if path := os.Getenv("SHOT"); path != "" {
		if err := s.PNG(path); err != nil {
			t.Fatal(err)
		}
	}
}
