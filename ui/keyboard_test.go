package ui

import "testing"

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
