package ui

import (
	"strings"
	"testing"
	"time"
)

// drawRoot is a view that draws with fn.
type drawRoot struct{ fn func(c *Canvas, r Rect) }

func (d drawRoot) Draw(c *Canvas, r Rect) { d.fn(c, r) }
func (drawRoot) Event(Event) bool         { return false }

// widgetSim draws fn on a 60x16 character screen and returns it.
func widgetSim(fn func(c *Canvas, r Rect)) *CellSim {
	return NewCellSim(Config{Root: drawRoot{fn}, Theme: tuiPtr(DarkTheme())}, 60, 16)
}

func rowText(s *CellSim, row int) string {
	var b strings.Builder
	for col := 0; col < 60; col++ {
		if r := s.cellAt(col, row).r; r > 0 {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func TestCellCheckAndRadio(t *testing.T) {
	rad := &Radio{Items: []string{"Alpha", "Beta"}, Selected: 1}
	s := widgetSim(func(c *Canvas, r Rect) {
		c.Checkbox(0, 0, true, "On", func() {})
		c.Checkbox(0, 16, false, "Off", func() {})
		rad.Draw(c, 0, 32, 160)
	})
	t.Logf("\n%s", s.Grid())
	for row, want := range map[int]string{0: "[x] On", 1: "[ ] Off", 2: "( ) Alpha", 3: "(•) Beta"} {
		if !strings.Contains(rowText(s, row), want) {
			t.Errorf("row %d = %q, want %q in it", row, rowText(s, row), want)
		}
	}
}

func TestCellFocusKeepsRunes(t *testing.T) {
	f := &Field{Text: "hello"}
	s := widgetSim(func(c *Canvas, r Rect) { c.a.drawField(f, 0, 0, 160) })
	before := rowText(s, 0)
	bg := s.cellAt(1, 0).bg
	s.a.focus = f
	s.Frame()
	if after := rowText(s, 0); after != before {
		t.Errorf("focus changed the text: %q -> %q", before, after)
	}
	if s.cellAt(1, 0).bg == bg {
		t.Error("focus left the field background as it was")
	}
}

func TestCellSliderThumbAndSwitch(t *testing.T) {
	sl := &Slider{Min: 0, Max: 10, Value: 5}
	s := widgetSim(func(c *Canvas, r Rect) { sl.Draw(c, 0, 0, 160) })
	t.Logf("\n%s", s.Grid())
	row := rowText(s, 0)
	if !strings.Contains(row, "•") || !strings.Contains(row, "━") || !strings.Contains(row, "─") {
		t.Errorf("slider row %q lacks thumb, fill or track", row)
	}
}

func TestCellSliderThumbAtMax(t *testing.T) {
	sl := &Slider{Min: 0, Max: 10, Value: 10}
	s := widgetSim(func(c *Canvas, r Rect) { sl.Draw(c, 0, 0, 160) })
	if row := rowText(s, 0); !strings.Contains(row, "•") {
		t.Errorf("slider at max lost its thumb: %q", row)
	}
}

func TestCellExtendedGlyphs(t *testing.T) {
	sw := &Switch{On: true}
	sl := &Slider{Min: 0, Max: 10, Value: 5}
	s := widgetSim(func(c *Canvas, r Rect) { sw.Draw(c, 0, 0); sl.Draw(c, 0, 40, 160) })
	s.p.ext = true
	s.Frame()
	if got := rowText(s, 0); !strings.ContainsRune(got, extCapL) || !strings.ContainsRune(got, extCircle) {
		t.Errorf("extended switch row %q lacks caps or circle", got)
	}
}

func TestCellExtendedProgressCaps(t *testing.T) {
	p := &Progress{Value: .5}
	s := widgetSim(func(c *Canvas, r Rect) { p.Draw(c, 0, 0, 160) })
	s.p.ext = true
	s.Frame()
	if got := rowText(s, 0); !strings.ContainsRune(got, extCapL) || !strings.ContainsRune(got, extCapR) {
		t.Errorf("extended progress row %q lacks rounded caps", got)
	}
}

func TestCellProgressDrawn(t *testing.T) {
	p := &Progress{Value: .5}
	s := widgetSim(func(c *Canvas, r Rect) { p.Draw(c, 0, 0, 160) })
	if s.cellAt(2, 0).bg == s.cellAt(17, 0).bg {
		t.Error("progress fill and track look the same")
	}
}

func TestCellTabsMarkSelected(t *testing.T) {
	tb := &Tabs{Titles: []string{"One", "Details", "Three"}, Selected: 1}
	s := widgetSim(func(c *Canvas, r Rect) { tb.Draw(c, r) })
	t.Logf("\n%s", s.Grid())
	col, row, ok := s.Find("Details")
	if !ok || row != 0 {
		t.Fatalf("Details at %d,%d (%v)", col, row, ok)
	}
	if s.cellAt(col, row).attr&attrUnder == 0 {
		t.Error("selected tab title is not marked")
	}
	if c, _, _ := s.Find("One"); s.cellAt(c, 0).attr&attrUnder != 0 {
		t.Error("an unselected tab is marked")
	}
	if strings.ContainsAny(rowText(s, 0), "─│—") {
		t.Errorf("rule runes in the tab row %q", rowText(s, 0))
	}
}

func TestCellTreeArrows(t *testing.T) {
	tr := &Tree{Roots: []*TreeNode{
		{Text: "Open", Open: true, Children: []*TreeNode{{Text: "Leaf"}}},
		{Text: "Shut", Children: []*TreeNode{{Text: "Hidden"}}},
	}}
	s := widgetSim(func(c *Canvas, r Rect) { tr.Draw(c, Rect{0, 0, 200, 80}) })
	t.Logf("\n%s", s.Grid())
	all := s.Grid()
	if !strings.Contains(all, "▾") || !strings.Contains(all, "▸") {
		t.Errorf("tree lacks ▾ and ▸:\n%s", all)
	}
	if strings.Contains(all, "—") {
		t.Error("em dash on the screen")
	}
}

func TestCellExpanderTitleVisible(t *testing.T) {
	e := &Expander{Title: "Details", Open: true}
	s := widgetSim(func(c *Canvas, r Rect) { e.Draw(c, 0, 0, 160) })
	e.focused = true
	s.Frame()
	t.Logf("\n%s", s.Grid())
	if !strings.Contains(rowText(s, 0), "Details") || !strings.Contains(rowText(s, 0), "▾") {
		t.Errorf("expander row %q", rowText(s, 0))
	}
}

func TestCellTableHeaderRowsAndSort(t *testing.T) {
	tb := &Table{
		Columns: []Column{{Title: "Name", Width: 160}, {Title: "Size", Width: 120, Align: AlignRight}},
		Len:     func() int { return 3 },
		Cell:    func(r, c int) string { return []string{"alpha", "beta", "gamma"}[r] },
	}
	s := widgetSim(func(c *Canvas, r Rect) { tb.Draw(c, Rect{0, 0, 480, 160}) })
	t.Logf("\n%s", s.Grid())
	if !strings.Contains(rowText(s, 0), "Name") || !strings.Contains(rowText(s, 0), "Size") {
		t.Errorf("header row %q lacks the titles", rowText(s, 0))
	}
	for i, w := range []string{"alpha", "beta", "gamma"} {
		if !strings.Contains(rowText(s, 1+i), w) {
			t.Errorf("row %d = %q, want %q", 1+i, rowText(s, 1+i), w)
		}
	}
	tb.SortBy(0, false)
	s.Frame()
	if !strings.Contains(rowText(s, 0), "▲") {
		t.Errorf("no sort arrow in %q", rowText(s, 0))
	}
}

func TestCellDatePickerRowsEven(t *testing.T) {
	dp := &DatePicker{Value: time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC)}
	s := widgetSim(func(c *Canvas, r Rect) { dp.Draw(c, 0, 0, 200) })
	dp.open()
	s.Frame()
	t.Logf("\n%s", s.Grid())
	var rows []int
	for row := 0; row < 16; row++ {
		if strings.Contains(rowText(s, row), "10") || strings.Contains(rowText(s, row), "17") {
			rows = append(rows, row)
		}
	}
	if len(rows) < 2 || rows[1]-rows[0] != 1 {
		t.Errorf("day rows %v, want consecutive", rows)
	}
}

func TestCellNoCaptionButtons(t *testing.T) {
	var x int32
	s := widgetSim(func(c *Canvas, r Rect) { x = c.CaptionButtons(Rect{0, 0, 480, 16}) })
	if x != 480 || strings.TrimSpace(s.Grid()) != "" {
		t.Errorf("caption buttons drawn: x=%d\n%s", x, s.Grid())
	}
}

func TestCellButtonStandsOutFromSurface(t *testing.T) {
	s := widgetSim(func(c *Canvas, r Rect) {
		c.Fill(r, c.Theme().Surface)
		c.Button("Elevate", 16, 16, 0, func() {})
	})
	col, row, ok := s.Find("Elevate")
	if !ok {
		t.Fatal("button label not drawn")
	}
	face, around := s.Bg(col, row), s.Bg(col, row+3)
	if d := int(face.R) - int(around.R); d < 12 && d > -12 {
		t.Fatalf("button face %v is lost against the surface %v", face, around)
	}
}

func TestCellStatusBarSectionsOnCellEdges(t *testing.T) {
	bar := &StatusBar{Sections: []StatusSection{{Text: "Ready", Width: 75}, {Text: "mid"}, {Text: "end", Width: 61}}}
	s := widgetSim(func(c *Canvas, r Rect) { bar.Draw(c, Rect{0, 15 * cellH, r.W, cellH}) })
	// 75 px is 9.4 cells: the first section is 9 cells, its rule in column 8.
	if r := s.Rune(8, 15); r == 0 || r == ' ' {
		t.Fatalf("no rule in column 8: %q", rowText(s, 15))
	}
	if r := s.Rune(9, 15); r == '│' {
		t.Fatalf("rule one column late: %q", rowText(s, 15))
	}
}
