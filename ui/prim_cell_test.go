package ui

import (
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

func TestCellMenuDump(t *testing.T) {
	s := openViewMenu(t)
	t.Logf("\n%s", s.Grid())
}
