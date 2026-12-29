package ui

import (
	"fmt"
	"testing"
)

type vgView struct {
	g    *VirtualGrid
	size *Rect
}

func (v vgView) Draw(c *Canvas, r Rect) { v.g.Draw(c, *v.size) }
func (v vgView) Event(e Event) bool     { return v.g.Event(e) }

// newVGSim shows a grid with room for 3 columns of 80x60 cells and 2 whole
// rows.
func newVGSim(n *int) (*Sim, *VirtualGrid, *Rect, map[int]Rect) {
	drawn := map[int]Rect{}
	g := &VirtualGrid{
		Selected: -1,
		CellW:    80,
		CellH:    60,
		Len:      func() int { return *n },
		Name:     func(i int) string { return fmt.Sprintf("Tile #%d", i) },
		Cell: func(c *Canvas, i int, r Rect) {
			drawn[i] = r
			c.Text(fmt.Sprintf("T%d", i), r.X+4, r.Y+2, 13, false, c.a.theme.Text)
		},
	}
	size := &Rect{10, 10, 270, 142}
	return NewSim(Config{Root: vgView{g, size}}, 500, 400), g, size, drawn
}

func TestVirtualGridLayoutAndCost(t *testing.T) {
	n := 1_000_000
	_, g, _, drawn := newVGSim(&n)
	if m := g.geom(); m.cols != 3 || m.page != 2 || !m.scroll {
		t.Fatalf("%+v", m)
	}
	if len(drawn) == 0 || len(drawn) > 12 {
		t.Fatalf("drew %d cells", len(drawn))
	}
	if a, b := drawn[0], drawn[4]; b.X != a.X+a.W || b.Y != a.Y+a.H {
		t.Fatalf("cell 0 %v, cell 4 %v", a, b)
	}
}

func TestVirtualGridKeys(t *testing.T) {
	n := 100
	s, g, _, _ := newVGSim(&n)
	s.ClickText("T1")
	steps := []struct {
		key  int32
		want int
	}{
		{scRight, 2}, {scRight, 3}, {scLeft, 2}, {scDown, 5}, {scUp, 2}, {scUp, 2},
		{scPageDown, 8}, {scPageUp, 2}, {scEnd, 99}, {scDown, 99}, {scUp, 96},
		{scRight, 97}, {scDown, 99}, {scHome, 0}, {scLeft, 0},
	}
	for k, st := range steps {
		s.Key(st.key)
		m := g.geom()
		if row := g.Selected / m.cols; g.Selected != st.want || row < g.top(m) || row >= g.top(m)+m.page {
			t.Fatalf("step %d: selected %d want %d, top %d", k, g.Selected, st.want, g.top(m))
		}
	}
	g.Selected = -1
	s.Key(scDown)
	if g.Selected != 0 {
		t.Fatalf("first press chose %d", g.Selected)
	}
}

func TestVirtualGridMouse(t *testing.T) {
	n := 100
	s, g, _, drawn := newVGSim(&n)
	activated := -1
	g.OnActivate = func(i int) { activated = i }
	r := drawn[4]
	s.send(Event{Kind: EventMouseDown, X: r.X + 5, Y: r.Y + 5, Button: 1, Clicks: 2})
	if g.Selected != 4 || activated != 4 {
		t.Fatalf("selected %d activated %d", g.Selected, activated)
	}
	s.send(Event{Kind: EventWheel, X: r.X, Y: r.Y, Wheel: -1})
	if m := g.geom(); g.top(m) != 1 || g.cellAt(m, r.X+5, r.Y+5) != 7 {
		t.Fatalf("top %d", g.top(m))
	}
	// Right of the last column is no cell.
	if i := g.cellAt(g.geom(), drawn[2].X+drawn[2].W+2, r.Y); i != -1 {
		t.Fatalf("cell %d past the last column", i)
	}
}

func TestVirtualGridZoomAndResizeKeepPlace(t *testing.T) {
	n := 1000
	s, g, size, _ := newVGSim(&n)
	g.ScrollTo(300)
	for _, w := range []int32{40, 130, 80} {
		g.CellW = w
		s.Frame()
		if m := g.geom(); g.top(m) != 300/m.cols {
			t.Fatalf("width %d: top %d cols %d", w, g.top(m), m.cols)
		}
	}
	size.W = 30 // narrower than a cell
	s.Frame()
	if m := g.geom(); m.cols != 1 || g.top(m) != 300 {
		t.Fatalf("narrow: %+v", m)
	}
	n = 2
	s.Frame()
	if m := g.geom(); g.top(m) != 0 {
		t.Fatalf("after shrink: top %d", g.top(m))
	}
}

func TestVirtualGridFocus(t *testing.T) {
	n := 10
	s, g, _, _ := newVGSim(&n)
	s.Key(scTab)
	s.Key(scRight)
	if g.Selected != 0 {
		t.Fatalf("Tab then Right chose %d", g.Selected)
	}
}

func TestVirtualGridKeyFollowsCell(t *testing.T) {
	data := []string{"a", "b", "c", "d"}
	g := &VirtualGrid{Selected: -1, Len: func() int { return len(data) }, Key: func(i int) string { return data[i] }}
	NewSim(Config{Root: vgView{g, &Rect{0, 0, 300, 200}}}, 300, 200)
	g.Select(2)
	data = append([]string{"x", "y"}, data...)
	g.Refresh()
	if g.Selected != 4 {
		t.Fatalf("selected %d, want 4", g.Selected)
	}
}

func TestVirtualGridScreenReader(t *testing.T) {
	n := 5
	s, _, _, _ := newVGSim(&n)
	if _, ok := s.FindNode(RoleListItem, "Tile #1"); !ok {
		t.Fatal("cell not in the accessibility tree")
	}
}

func TestVirtualGridCellClicksAndMenus(t *testing.T) {
	n, clicked := 10, -1
	s, g, _, drawn := newVGSim(&n)
	g.Cell = func(c *Canvas, i int, r Rect) {
		drawn[i] = r
		c.ContextMenu(r, func() []MenuItem { return []MenuItem{{Label: fmt.Sprintf("Open %d", i)}} })
		c.OnClick(Rect{r.X + 4, r.Y + 30, 20, 20}, func(bool) { clicked = i })
		c.Tooltip(r, fmt.Sprintf("Tip %d", i))
	}
	s.Frame()
	r := drawn[1]
	s.Click(r.X+10, r.Y+40)
	if clicked != 1 {
		t.Fatalf("clicked %d", clicked)
	}
	s.send(Event{Kind: EventMouseDown, X: r.X + 40, Y: r.Y + 10, Button: 3, Clicks: 1})
	s.Frame()
	if _, ok := s.Find("Open 1"); !ok {
		t.Fatalf("no menu: %q", s.Texts())
	}
}
