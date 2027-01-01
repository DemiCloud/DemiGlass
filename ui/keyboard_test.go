package ui

import (
	"slices"
	"testing"
)

// clickables is a page of the controls that once took only the mouse.
type clickables struct {
	bar     StatusBar
	tile    StatTile
	chart   BarChart
	pressed []string
}

func (v *clickables) Draw(c *Canvas, r Rect) {
	c.ContextMenu(Rect{r.X, r.Y, r.W, 100}, func() []MenuItem {
		return []MenuItem{{Label: "Refresh", Do: func() { v.pressed = append(v.pressed, "menu") }}}
	})
	v.tile.Draw(c, Rect{r.X, r.Y, 200, 90})
	v.chart.Draw(c, Rect{r.X, 100, r.W, 150})
	v.bar.Draw(c, Rect{r.X, 260, r.W, 30})
}

func (v *clickables) Event(e Event) bool { return v.chart.Event(e) }

func TestKeyboardReachesClickables(t *testing.T) {
	v := &clickables{}
	press := func(s string) func() { return func() { v.pressed = append(v.pressed, s) } }
	v.tile = StatTile{Label: "Hosts", Value: "3", OnClick: press("tile")}
	v.bar.Sections = []StatusSection{{Text: "ready"}, {Text: "2 errors", OnClick: press("status")}}
	v.chart = BarChart{Categories: []string{"Mon", "Tue"}, Series: []ChartSeries{
		{Name: "up", Values: []float64{1, 2}}, {Name: "down", Values: []float64{2, 1}},
	}}
	s := NewSim(Config{Root: v}, 400, 300)
	s.Frame()

	s.Key(KeyTab) // the tile
	s.Key(KeyReturn)
	s.Key(KeyF10, "shift")
	s.Key(KeyDown)
	s.Key(KeyReturn)
	s.Key(KeyTab) // the chart
	s.Key(KeyTab) // its first legend entry
	s.Key(KeyReturn)
	if !v.chart.onlySeries.on {
		t.Error("Enter on a legend entry did not show its series alone")
	}
	for range 10 {
		if n := s.App().stopIndex(); n >= 0 {
			if k, ok := s.App().stops[n].key.(statusKey); ok && k.i == 1 {
				break
			}
		}
		s.Key(KeyTab)
	}
	s.Key(KeyReturn)
	if got, want := len(v.pressed), 3; got != want {
		t.Fatalf("pressed %q, want tile, menu, status", v.pressed)
	}
}

func TestKeyboardPanels(t *testing.T) {
	s := NewSim(Config{Root: &caretView{t: NewTextArea("")}}, 400, 300)
	a := s.App()
	first, second := &Panel{Title: "first"}, &Panel{Title: "second"}
	first.Open(a)
	second.Open(a)
	s.Frame()
	s.Key(KeyF6, "ctrl")
	if a.active != first {
		t.Fatal("Ctrl+F6 did not bring the rear panel forward")
	}
	s.Key(KeyF4, "ctrl")
	if len(a.panels) != 1 || a.panels[0] != second {
		t.Fatal("Ctrl+F4 did not close the active panel")
	}
}

func TestKeyboardPanelMoveSize(t *testing.T) {
	s := NewSim(Config{Root: &caretView{t: NewTextArea("")}}, 800, 600)
	a := s.App()
	p := &Panel{Title: "p", Size: Size{W: 200, H: 150}, Resizable: true}
	p.Open(a)
	s.Frame()
	was := p.r
	s.Key(KeyF7, "ctrl")
	s.Key(KeyRight)
	s.Key(KeyDown)
	s.Type("x") // the mode takes typing too
	s.Key(KeyReturn)
	if p.r.X <= was.X || p.r.Y <= was.Y || p.r.W != was.W || a.pkeys.p != nil {
		t.Fatalf("after moving: %+v, was %+v", p.r, was)
	}
	was = p.r
	s.Key(KeyF8, "ctrl")
	s.Key(KeyRight)
	s.Key(KeyDown)
	if p.r.W <= was.W || p.r.H <= was.H || p.r.X != was.X {
		t.Fatalf("while sizing: %+v, was %+v", p.r, was)
	}
	s.Key(KeyEscape)
	if p.r != was || a.pkeys.p != nil {
		t.Fatalf("Esc left %+v, want %+v", p.r, was)
	}
	p.Resizable = false
	s.Key(KeyF8, "ctrl")
	if a.pkeys.p != nil {
		t.Fatal("sized a panel that is not resizable")
	}
}

type menuViews struct {
	table Table
	tree  Tree
	got   []int
}

func (v *menuViews) Draw(c *Canvas, r Rect) {
	v.table.Draw(c, Rect{r.X, r.Y, r.W, 150})
	v.tree.Draw(c, Rect{r.X, 150, r.W, 150})
}

func (v *menuViews) Event(e Event) bool { return v.table.Event(e) || v.tree.Event(e) }

func TestKeyboardMenus(t *testing.T) {
	v := &menuViews{}
	v.table.Columns = []Column{{Title: "Name"}}
	v.table.Len = func() int { return 2 }
	v.table.Cell = func(row, _ int) string { return []string{"b", "a"}[row] }
	v.tree.Roots = []*TreeNode{{Text: "root"}}
	v.tree.OnMenu = func(*TreeNode) []MenuItem {
		return []MenuItem{{Label: "Open", Do: func() { v.got = append(v.got, 1) }}}
	}
	s := NewSim(Config{Root: v}, 400, 300)
	s.Frame()

	s.Key(KeyTab)
	s.Key(KeyMenu) // no row menu: Sort by, Columns
	s.Key(KeyDown)
	s.Key(KeyRight)
	s.Key(KeyReturn)
	if col, desc := v.table.SortState(); col != 0 || desc {
		t.Errorf("sort %d %v after Sort by from the keyboard", col, desc)
	}
	s.Key(KeyTab)
	s.Key(KeyMenu)
	s.Key(KeyDown)
	s.Key(KeyReturn)
	if len(v.got) != 1 {
		t.Error("the tree's menu did not open from the keyboard")
	}
}

func TestKeyboardArrangeColumns(t *testing.T) {
	v := &menuViews{}
	v.table.Columns = []Column{{Title: "A", Width: 100}, {Title: "B", Width: 100}, {Title: "C", Width: 100}}
	v.table.Len = func() int { return 1 }
	v.table.Cell = func(_, col int) string { return []string{"a", "b", "c"}[col] }
	v.tree.Roots = []*TreeNode{{Text: "root"}}
	s := NewSim(Config{Root: v}, 400, 300)
	s.Frame()
	tb := &v.table
	enter := func() {
		s.Key(KeyMenu) // Sort by, Columns, Arrange columns
		s.Key(KeyDown)
		s.Key(KeyDown)
		s.Key(KeyDown)
		s.Key(KeyReturn)
		if tb.arr == nil {
			t.Fatal("not arranging columns")
		}
	}
	s.Key(KeyTab)
	enter()
	s.Key(KeyRight, "ctrl")
	s.Key(KeyRight, "shift")
	s.Type("x") // the mode takes typing too
	s.Key(KeyReturn)
	if got := tb.ColumnOrder(); !slices.Equal(got, []int{1, 0, 2}) || tb.Columns[0].Width != 110 || tb.arr != nil {
		t.Fatalf("kept order %v, width %v", got, tb.Columns[0].Width)
	}
	enter()
	s.Key(KeyRight) // from B to A
	s.Key(KeyLeft, "ctrl")
	s.Key(KeyRight, "shift")
	s.Key(KeyEscape)
	if got := tb.ColumnOrder(); !slices.Equal(got, []int{1, 0, 2}) || tb.Columns[0].Width != 110 || tb.arr != nil {
		t.Fatalf("Esc left order %v, width %v", got, tb.Columns[0].Width)
	}
	enter()
	s.Key(KeyTab) // leaving ends the mode
	s.Frame()
	if tb.arr != nil {
		t.Fatal("still arranging after Tab")
	}
}
