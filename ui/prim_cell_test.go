package ui

import (
	"strings"
	"testing"
)

// menuRoot is a menu bar over a few controls, for the cell tests.
type menuRoot struct {
	bar MenuBar
}

func newMenuRoot() *menuRoot {
	m := &menuRoot{}
	m.bar.Menus = []Menu{
		{Label: "&File", Items: []MenuItem{{Label: "&New", Shortcut: "Ctrl+N"}, {Separator: true}, {Label: "Quit"}}},
		{Label: "&View", Items: []MenuItem{
			{Label: "&Grid", Checked: true},
			{Label: "Theme", Sub: []MenuItem{{Label: "Dark", Radio: true, Checked: true}, {Label: "Light", Radio: true}}},
			{Label: "Core"},
		}},
	}
	return m
}

func (m *menuRoot) Draw(c *Canvas, r Rect) {
	m.bar.Draw(c, Rect{r.X, r.Y, r.W, c.a.uy(c.a.metrics().MenuBarH)})
}
func (m *menuRoot) Event(e Event) bool { return m.bar.Event(e) }

func openViewMenu(t *testing.T) *CellSim {
	t.Helper()
	s := NewCellSim(Config{Root: newMenuRoot(), Theme: tuiPtr(DarkTheme())}, 50, 12)
	col, row, ok := s.Find("View")
	if !ok {
		t.Fatalf("no View label:\n%s", s.Grid())
	}
	s.Click(col, row)
	if col, row, ok = s.Find("Theme"); !ok {
		t.Fatalf("no Theme item:\n%s", s.Grid())
	}
	s.Move(col, row) // hovering a submenu item opens it
	s.Move(col+1, row)
	return s
}

func TestCellMenuLabelsIntact(t *testing.T) {
	s := openViewMenu(t)
	g := s.Grid()
	t.Logf("\n%s", g)
	for _, l := range []string{"Grid", "Theme", "Core", "Dark", "Light"} {
		if _, _, ok := s.Find(l); !ok {
			t.Errorf("label %q missing", l)
		}
	}
	if strings.ContainsAny(g, "─│—") {
		t.Errorf("stray rule runes on the screen:\n%s", g)
	}
}

func TestCellMenuRowsAreOneCellRow(t *testing.T) {
	s := openViewMenu(t)
	_, r1, _ := s.Find("Grid")
	_, r2, _ := s.Find("Theme")
	_, r3, _ := s.Find("Core")
	if r2-r1 != 1 || r3-r2 != 1 {
		t.Errorf("rows %d %d %d, want one apart", r1, r2, r3)
	}
	_, rd, _ := s.Find("Dark")
	_, rl, _ := s.Find("Light")
	if rl-rd != 1 {
		t.Errorf("submenu rows %d %d, want one apart", rd, rl)
	}
}

func tuiPtr[T any](v T) *T { return &v }
