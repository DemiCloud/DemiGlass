package ui

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

type tblView struct{ t *Table }

func (v tblView) Draw(c *Canvas, r Rect) { v.t.Draw(c, r) }
func (v tblView) Event(e Event) bool     { return v.t.Event(e) }

var tblData = [][]string{
	{"carol", "1,200", "x"},
	{"alice", "9", "y"},
	{"Bob", "30", "z"},
	{"dave", "n/a", "w"},
}

func newTblSim(t *testing.T) (*Sim, *Table) {
	tb := &Table{
		Columns: []Column{{Title: "Name", Width: 100}, {Title: "Size", Width: 100, Align: AlignRight}, {Title: "Tag", Width: 100}},
		Len:     func() int { return len(tblData) },
		Cell:    func(r, c int) string { return tblData[r][c] },
	}
	return NewSim(Config{Root: tblView{tb}}, 600, 300), tb
}

// rowY is the pixel centre of the shown row i at scale 1.
func rowY(i int) int32 { return 26 + 24*int32(i) + 12 }

func TestTableSort(t *testing.T) {
	s, tb := newTblSim(t)
	if tb.Shown() != 4 {
		t.Fatal(tb.Shown())
	}
	s.Click(50, 13) // Name
	if got := tb.order; !reflect.DeepEqual(got, []int{1, 2, 0, 3}) {
		t.Fatalf("name asc %v", got)
	}
	s.Click(50, 13)
	if got := tb.order; !reflect.DeepEqual(got, []int{3, 0, 2, 1}) {
		t.Fatalf("name desc %v", got)
	}
	s.Click(50, 13) // third click: neutral
	if got := tb.order; !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatalf("name neutral %v", got)
	}
	if c, _ := tb.SortState(); c != -1 {
		t.Fatalf("sort col %d", c)
	}
	s.Click(150, 13) // Size: numbers as numbers, text last
	if got := tb.order; !reflect.DeepEqual(got, []int{1, 2, 0, 3}) {
		t.Fatalf("size asc %v", got)
	}
	tb.SortBy(-1, false)
	if got := tb.order; !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatalf("data order %v", got)
	}
}

// TestTableScrollbarDrag: a press on the scrollbar scrolls instead of
// selecting a row, and dragging the thumb follows the pointer.
func TestTableScrollbarDrag(t *testing.T) {
	tb := &Table{
		Columns: []Column{{Title: "A", Width: 100}},
		Len:     func() int { return 500 },
		Cell:    func(r, c int) string { return strconv.Itoa(r) },
	}
	s := NewSim(Config{Root: tblView{tb}}, 600, 300)
	x := int32(600 - 4)
	s.send(Event{Kind: EventMouseDown, Button: 1, X: x, Y: 290})
	if len(tb.sel) != 0 {
		t.Fatalf("selected %v", tb.sel)
	}
	if tb.top == 0 {
		t.Fatal("press on the track did not scroll")
	}
	s.send(Event{Kind: EventMouseMove, X: x, Y: 100})
	mid := tb.top
	s.send(Event{Kind: EventMouseMove, X: x, Y: 5})
	s.send(Event{Kind: EventMouseUp, Button: 1, X: x, Y: 5})
	if tb.top != 0 || mid <= 0 || len(tb.sel) != 0 {
		t.Fatalf("top %d mid %d sel %v", tb.top, mid, tb.sel)
	}
}

func TestTableFilter(t *testing.T) {
	_, tb := newTblSim(t)
	tb.SetFilter("  A")
	if got := tb.order; !reflect.DeepEqual(got, []int{0, 1, 3}) { // carol, alice, dave
		t.Fatalf("filter %v", got)
	}
	tb.SetFilter("zzz")
	if tb.Shown() != 0 {
		t.Fatal(tb.Shown())
	}
	tb.SetFilter("")
	if tb.Shown() != 4 {
		t.Fatal(tb.Shown())
	}
}

// TestTableKeep: Keep narrows the rows together with the text filter.
func TestTableKeep(t *testing.T) {
	_, tb := newTblSim(t)
	tb.Keep = func(r int) bool { return tblData[r][2] != "y" } // not alice
	tb.Refresh()
	if got := tb.order; !reflect.DeepEqual(got, []int{0, 2, 3}) {
		t.Fatalf("keep %v", got)
	}
	tb.SetFilter("a") // carol, dave
	if got := tb.order; !reflect.DeepEqual(got, []int{0, 3}) {
		t.Fatalf("keep+filter %v", got)
	}
}

func TestTableSelect(t *testing.T) {
	s, tb := newTblSim(t)
	s.Click(50, rowY(1))
	if !reflect.DeepEqual(tb.Selected(), []int{1}) {
		t.Fatal(tb.Selected())
	}
	ctrlHeld = true
	s.Click(50, rowY(3))
	ctrlHeld = false
	if !reflect.DeepEqual(tb.Selected(), []int{1, 3}) {
		t.Fatal(tb.Selected())
	}
	s.Click(50, rowY(0))
	shiftHeld = true
	s.Click(50, rowY(2))
	shiftHeld = false
	if !reflect.DeepEqual(tb.Selected(), []int{0, 1, 2}) {
		t.Fatal(tb.Selected())
	}
	s.Click(50, rowY(0))
	s.Key(scDown)
	s.Key(scDown, "shift")
	if !reflect.DeepEqual(tb.Selected(), []int{1, 2}) {
		t.Fatalf("shift-down %v", tb.Selected())
	}
	s.Key(scEnd)
	if !reflect.DeepEqual(tb.Selected(), []int{3}) || tb.Cursor() != 3 {
		t.Fatal(tb.Selected())
	}
	s.Key(scA, "ctrl")
	if len(tb.Selected()) != 4 {
		t.Fatal(tb.Selected())
	}
	s.Key(scEscape)
	if len(tb.Selected()) != 0 {
		t.Fatal(tb.Selected())
	}
}

func TestTableOpenAndText(t *testing.T) {
	s, tb := newTblSim(t)
	opened := -1
	tb.OnActivate = func(r int) { opened = r }
	s.Click(50, rowY(2))
	s.Key(scReturn)
	if opened != 2 {
		t.Fatal(opened)
	}
	tb.Select(0, 3)
	if got, want := tb.Rows(true), [][]string{{"carol", "1,200", "x"}, {"dave", "n/a", "w"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	s.Click(50, 13) // sort by Name; the export follows the shown order
	if got, want := tb.Export(ExportTSV, true), "Name\tSize\tTag\nalice\t9\ty\nBob\t30\tz\ncarol\t1,200\tx\ndave\tn/a\tw\n"; got != want {
		t.Fatalf("%q", got)
	}
	tb.SetFilter("a")
	if got, want := tb.Export(ExportCSV, true), "Name,Size,Tag\nalice,9,y\ncarol,\"1,200\",x\ndave,n/a,w\n"; got != want {
		t.Fatalf("%q", got)
	}
	if got, want := tb.Export(ExportCSV, false), "alice,9,y\ncarol,\"1,200\",x\ndave,n/a,w\n"; got != want {
		t.Fatalf("%q", got)
	}
}

func TestTableColumns(t *testing.T) {
	s, tb := newTblSim(t)
	// resize: drag the right edge of Name (x=100) by +50
	s.Move(100, 13)
	s.send(Event{Kind: EventMouseDown, X: 100, Y: 13, Button: 1, Clicks: 1})
	s.send(Event{Kind: EventMouseMove, X: 150, Y: 13})
	s.send(Event{Kind: EventMouseUp, X: 150, Y: 13, Button: 1})
	if w := tb.Columns[0].Width; w != 150 {
		t.Fatalf("width %v", w)
	}
	if c, _ := tb.SortState(); c != -1 {
		t.Fatal("resize sorted")
	}
	// reorder: drag Tag (x 250..350) to the left of Name
	s.Move(300, 13)
	s.send(Event{Kind: EventMouseDown, X: 300, Y: 13, Button: 1, Clicks: 1})
	s.send(Event{Kind: EventMouseMove, X: 200, Y: 13})
	s.send(Event{Kind: EventMouseMove, X: 5, Y: 13})
	s.send(Event{Kind: EventMouseUp, X: 5, Y: 13, Button: 1})
	if got := tb.ColumnOrder(); !reflect.DeepEqual(got, []int{2, 0, 1}) {
		t.Fatalf("order %v", got)
	}
	if c, _ := tb.SortState(); c != -1 {
		t.Fatal("reorder sorted")
	}
	tb.SetColumnOrder([]int{0, 1, 2})
	tb.SetColumnOrder([]int{0, 0, 2}) // invalid: ignored
	if got := tb.ColumnOrder(); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatalf("order %v", got)
	}
	// hide via the header menu
	s.send(Event{Kind: EventMouseDown, X: 50, Y: 13, Button: 3})
	if s.App().popup == nil {
		t.Fatal("no column menu")
	}
	if err := s.ClickText("Size"); err != nil {
		t.Fatal(err)
	}
	if !tb.Columns[1].Hidden {
		t.Fatal("not hidden")
	}
	if got, want := tb.Export(ExportTSV, false), "carol\tx\nalice\ty\nBob\tz\ndave\tw\n"; got != want {
		t.Fatalf("%q", got)
	}
}

func TestTableCopy(t *testing.T) {
	s, tb := newTblSim(t)
	s.Click(50, rowY(0)) // focus
	tb.Select(0, 1)
	tb.Columns[1].Hidden = true
	s.Key(scC, "ctrl")
	if got, want := s.App().Clipboard(), tb.text(tb.Rows(true), true, "\t", false); got != want || !strings.HasPrefix(got, "Name\tTag\n") || strings.Count(got, "\n") != 3 {
		t.Fatalf("%q", got)
	}
}

func TestTableWheel(t *testing.T) {
	n := 100
	tb := &Table{
		Columns: []Column{{Title: "N"}},
		Len:     func() int { return n },
		Cell:    func(r, c int) string { return "row" },
	}
	s := NewSim(Config{Root: tblView{tb}}, 400, 200)
	s.send(Event{Kind: EventWheel, X: 50, Y: 100, Wheel: -1})
	if tb.top != 3 {
		t.Fatalf("top %d", tb.top)
	}
	s.send(Event{Kind: EventWheel, X: 50, Y: 100, Wheel: 5})
	if tb.top != 0 {
		t.Fatalf("top %d", tb.top)
	}
	s.Click(50, rowY(0))
	s.Key(scEnd)
	if tb.Cursor() != 99 || tb.top != 100-tb.pageRows() {
		t.Fatalf("cursor %d top %d", tb.Cursor(), tb.top)
	}
	n = 10 // shrinking data is noticed on the next frame
	s.Frame()
	if tb.Shown() != 10 || tb.Cursor() != -1 {
		t.Fatalf("shown %d cursor %d", tb.Shown(), tb.Cursor())
	}
}

func TestTableResizeCursor(t *testing.T) {
	s, _ := newTblSim(t)
	s.Move(99, 13) // the Name column's right edge
	if s.App().win.cursor != CursorResizeH {
		t.Fatal("no resize cursor over the edge")
	}
	s.Move(50, 13)
	if s.App().win.cursor != CursorArrow {
		t.Fatal("resize cursor away from the edge")
	}
	s.Move(99, 100) // the same x, in the rows
	if s.App().win.cursor != CursorArrow {
		t.Fatal("resize cursor over a row")
	}
}

func TestTableLabelStaysPut(t *testing.T) {
	s, _ := newTblSim(t)
	before, _ := s.Find("Size")
	s.Click(150, 13) // sort by Size
	after, _ := s.Find("Size")
	if before.Rect.X != after.Rect.X {
		t.Fatalf("label moved %d -> %d", before.Rect.X, after.Rect.X)
	}
}

func TestTableSelectionFollowsKey(t *testing.T) {
	data := []string{"a", "b", "c", "d"}
	tb := &Table{
		Columns: []Column{{Title: "N"}},
		Len:     func() int { return len(data) },
		Cell:    func(r, c int) string { return data[r] },
		Key:     func(r int) string { return data[r] },
	}
	NewSim(Config{Root: tblView{tb}}, 300, 300)
	tb.Select(2)                        // "c"
	data = []string{"x", "a", "c", "d"} // a row inserted before it
	tb.Refresh()
	if got := tb.Selected(); !reflect.DeepEqual(got, []int{2}) || data[got[0]] != "c" {
		t.Fatalf("selected %v", got)
	}
	data = []string{"d", "c", "x"} // reordered, shorter
	tb.Refresh()
	if got := tb.Selected(); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("after reorder %v", got)
	}
	data = []string{"d", "x"} // selected row gone
	tb.Refresh()
	if len(tb.Selected()) != 0 || tb.Cursor() != -1 {
		t.Fatalf("gone: %v cur %d", tb.Selected(), tb.Cursor())
	}
}

func TestTableAutosizeAndLayout(t *testing.T) {
	_, tb := newTblSim(t)
	tb.Columns[2].Width = 300
	l := tb.Layout()
	tb.Columns[0].Width, tb.Columns[1].Hidden = 55, true
	tb.SortBy(1, true)
	tb.SetLayout(l)
	if tb.Layout() != l {
		t.Fatalf("layout did not round-trip:\n%s\n%s", l, tb.Layout())
	}
	tb.SetLayout("not json") // ignored
	if tb.Layout() != l {
		t.Fatal("bad layout changed the table")
	}
	tb.autosize(0)
	if w := tb.Columns[0].Width; w < 24 || w >= 100 {
		t.Fatalf("autosize width %v", w)
	}
}

func TestTableKeys(t *testing.T) {
	data := make([]string, 100)
	for i := range data {
		data[i] = "r"
	}
	tb := &Table{Columns: []Column{{Title: "N"}}, Len: func() int { return len(data) }, Cell: func(r, c int) string { return data[r] }}
	s := NewSim(Config{Root: tblView{tb}}, 300, 300)
	s.Click(50, 40) // focus the table
	s.Key(scEnd)
	if tb.Cursor() != 99 {
		t.Fatalf("End %d", tb.Cursor())
	}
	s.Key(scPageUp)
	c := tb.Cursor()
	if c >= 99 || c < 80 {
		t.Fatalf("PageUp %d", c)
	}
	s.Key(scHome)
	if tb.Cursor() != 0 {
		t.Fatalf("Home %d", tb.Cursor())
	}
	s.Key(scPageDown)
	if tb.Cursor() <= 0 {
		t.Fatal("PageDown did not move")
	}
	from := tb.Cursor() // the anchor
	s.Key(scEnd, "shift")
	if got := len(tb.Selected()); got != 100-from {
		t.Fatalf("Shift+End selected %d", got)
	}
	s.Key(scHome, "ctrl")
	if tb.Cursor() != 0 {
		t.Fatalf("Ctrl+Home %d", tb.Cursor())
	}
}

func TestTableLarge(t *testing.T) {
	const n = 50000
	tb := &Table{
		Columns: []Column{{Title: "Name"}, {Title: "N"}},
		Len:     func() int { return n },
		Cell: func(r, c int) string {
			if c == 0 {
				return "proc" + strconv.Itoa((r*7919)%n)
			}
			return strconv.Itoa(r)
		},
	}
	s := NewSim(Config{Root: tblView{tb}}, 600, 400)
	t0 := time.Now()
	tb.SortBy(0, false)
	tb.SortBy(1, true)
	tb.SetFilter("proc4")
	tb.SetFilter("")
	s.Key(scEnd)
	if d := time.Since(t0); d > 3*time.Second {
		t.Fatalf("50k rows: sort, sort, filter, filter, End took %v", d)
	} else {
		t.Logf("50k rows: %v", d)
	}
}

func TestTableEdgeHitbox(t *testing.T) {
	s, _ := newTblSim(t)
	for _, x := range []int32{96, 97, 99, 100, 101, 103} { // the Name/Size divider is at 100
		s.Move(x, 13)
		if s.App().win.cursor != CursorResizeH {
			t.Fatalf("x=%d is not on the divider's hitbox", x)
		}
	}
	for _, x := range []int32{90, 105} {
		s.Move(x, 13)
		if s.App().win.cursor != CursorArrow {
			t.Fatalf("x=%d is on the hitbox", x)
		}
	}
}

func TestTableLastColumnResizes(t *testing.T) {
	s, tb := newTblSim(t) // 600 wide: the last column stretches from 200 to 600
	if c := tb.cols[2]; c.w != 400 {
		t.Fatalf("not stretched: %d", c.w)
	}
	s.Move(599, 13)
	s.send(Event{Kind: EventMouseDown, X: 599, Y: 13, Button: 1, Clicks: 1})
	s.send(Event{Kind: EventMouseMove, X: 499, Y: 13})
	s.send(Event{Kind: EventMouseUp, X: 499, Y: 13, Button: 1})
	if w := tb.Columns[2].Width; w != 300 {
		t.Fatalf("width %v", w)
	}
	if c := tb.cols[2]; c.w != 300 {
		t.Fatalf("still stretched: %d", c.w)
	}
}

func TestTableLastEdgeIsEasyToHit(t *testing.T) {
	s, tb := newTblSim(t)
	w := tb.cols[2].x + tb.cols[2].w
	s.Move(w-9, 13)
	if s.App().win.cursor != CursorResizeH {
		t.Fatal("the table's right edge is too thin to grab")
	}
}

func TestTableShownRows(t *testing.T) {
	_, tb := newTblSim(t)
	if got := tb.ShownRows(); !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatal(got)
	}
	tb.SortBy(0, false)
	if got := tb.ShownRows(); !reflect.DeepEqual(got, []int{1, 2, 0, 3}) {
		t.Fatal(got)
	}
	tb.SetFilter("a")
	got := tb.ShownRows()
	rows := tb.Rows(false)
	if len(got) != len(rows) {
		t.Fatal(got, rows)
	}
	for i, r := range got {
		if rows[i][0] != tblData[r][0] {
			t.Fatal(i, r, rows[i])
		}
	}
	got[0] = 99 // a copy: the table is unchanged
	if tb.ShownRows()[0] == 99 {
		t.Fatal("ShownRows aliases the table's order")
	}
}

// In a terminal the modifiers ride on the mouse event, and Alt+click extends
// like Shift+click (terminals keep Shift+click for their own selection).
func TestTableCellModifierClicks(t *testing.T) {
	tb := &Table{
		Columns: []Column{{Title: "Name", Width: 100}},
		Len:     func() int { return len(tblData) },
		Cell:    func(r, c int) string { return tblData[r][c] },
	}
	s := NewCellSim(Config{Root: tblView{tb}}, 40, 10)
	press := func(row int, ctrl, shift, alt bool) {
		y := int32((1+row)*cellH + cellH/2)
		s.App().event(Event{Kind: EventMouseDown, X: 40, Y: y, Button: 1, Clicks: 1, Ctrl: ctrl, Shift: shift, Alt: alt})
		s.App().event(Event{Kind: EventMouseUp, X: 40, Y: y, Button: 1, Ctrl: ctrl, Shift: shift, Alt: alt})
		s.Frame()
	}
	press(0, false, false, false)
	press(2, false, false, true) // Alt extends from row 0
	if got := tb.Selected(); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatal("alt:", got)
	}
	press(3, true, false, false) // Ctrl adds
	if got := tb.Selected(); !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatal("ctrl:", got)
	}
	press(1, false, false, false) // plain selects one
	if got := tb.Selected(); !reflect.DeepEqual(got, []int{1}) {
		t.Fatal("plain:", got)
	}
}

func TestTableOpenCellAndColumnItems(t *testing.T) {
	s, tb := newTblSim(t)
	row, col := -1, -2
	tb.OnActivateCell = func(r, c int) { row, col = r, c }
	s.Click(250, rowY(1)) // the Tag cell
	s.Key(scReturn)
	if row != 1 || col != 2 {
		t.Fatalf("enter: row %d col %d", row, col)
	}
	tb.Columns[0].Hidden = true
	tb.curCol = 0
	s.Key(scReturn) // the column last clicked is hidden: the first shown
	if col != 1 {
		t.Fatalf("hidden: col %d", col)
	}
	tb.Columns[0].Hidden = false
	items := tb.ColumnItems()
	if len(items) != 3 || items[1].Label != "Size" || !items[1].Checked {
		t.Fatalf("items %+v", items)
	}
	items[1].Do()
	if !tb.Columns[1].Hidden {
		t.Fatal("item did not hide the column")
	}
}

func TestTableLayoutSurvivesNewColumn(t *testing.T) {
	_, tb := newTblSim(t)
	tb.Columns[2].Width, tb.Columns[1].Hidden = 222, true
	tb.SetColumnOrder([]int{2, 0, 1})
	l := tb.Layout()
	tb.Columns = []Column{{Title: "Name", Width: 100}, {Title: "New", Width: 77}, {Title: "Size", Width: 100}, {Title: "Tag", Width: 100}}
	tb.colOrder = nil
	tb.SetLayout(l)
	if tb.Columns[3].Width != 222 || !tb.Columns[2].Hidden || tb.Columns[1].Width != 77 {
		t.Fatalf("columns %+v", tb.Columns)
	}
	if got := tb.ColumnOrder(); !reflect.DeepEqual(got, []int{3, 0, 2, 1}) {
		t.Fatalf("order %v", got)
	}
}

func TestFilterSyntax(t *testing.T) {
	cells := []string{"res-web", "Web Admin", "ops"}
	for _, c := range []struct {
		q    string
		want bool
	}{
		{"", true}, {"ADMIN", true}, {"res-*", true}, {"web*", true}, {"adm*", false}, {"*admin", true},
		{"*-web", true}, {"w*n", true}, {"res-* admin", true}, {"res-* nope", false},
		{"-ops", false}, {"-nope", true}, {"-", true}, {"*", true}, {"res-", true},
		{`"web admin"`, true}, {`"admin web"`, false}, {`-"web admin"`, false},
		{"web -", true}, {`"unclosed`, false},
	} {
		if got := ParseFilter(c.q).Match(cells); got != c.want {
			t.Errorf("%q: got %v want %v", c.q, got, c.want)
		}
	}
}

func TestTableFilterWildcard(t *testing.T) {
	_, tb := newTblSim(t)
	tb.SetFilter("*e")
	if got := tb.order; !reflect.DeepEqual(got, []int{1, 3}) { // alice, dave
		t.Fatalf("*e %v", got)
	}
	tb.SetFilter("-a")
	if got := tb.order; !reflect.DeepEqual(got, []int{2}) { // Bob only
		t.Fatalf("-a %v", got)
	}
}

// TestTableBandSelect: a drag that starts in the empty space below the
// rows selects the rows it sweeps over.
func TestTableBandSelect(t *testing.T) {
	s, tb := newTblSim(t)
	r := tb.rect
	x := r.X + 20
	below := r.Y + tb.hdrH + int32(len(tblData))*tb.rowH + 40
	up := r.Y + tb.hdrH + tb.rowH + 2
	s.send(Event{Kind: EventMouseDown, Button: 1, X: x, Y: below})
	s.send(Event{Kind: EventMouseMove, X: x, Y: up})
	s.send(Event{Kind: EventMouseUp, Button: 1, X: x, Y: up})
	if len(tb.sel) != 3 || tb.sel[0] {
		t.Fatalf("band selected %v", tb.sel)
	}
}

// TestTableChips: a cell with Chips draws them (narrow or wide, any
// alignment) while sorting and filtering still use Cell's joined text.
func TestTableChips(t *testing.T) {
	scopes := [][]string{{"openid", "profile", "email", "groups"}, {"openid"}, nil}
	tb := &Table{
		Columns: []Column{{Title: "Scopes", Width: 90}, {Title: "R", Width: 400, Align: AlignRight}},
		Len:     func() int { return len(scopes) },
		Cell:    func(r, c int) string { return strings.Join(scopes[r], ", ") },
		Chips:   func(r, c int) []string { return scopes[r] },
	}
	s := NewSim(Config{Root: tblView{tb}}, 600, 300)
	s.Click(50, 13)
	tb.SetFilter("groups")
	if got := tb.order; !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("filter %v", got)
	}
	tb.SetFilter("")
	s.Click(50, 13)
	if tb.Shown() != 3 {
		t.Fatal(tb.Shown())
	}
}

func TestTableKeysYieldToFocusedField(t *testing.T) {
	s, tb := newTblSim(t)
	s.Click(50, rowY(1))
	s.App().focus = &Field{}
	tb.Event(Event{Kind: EventKey, Key: scA, Ctrl: true})
	if len(tb.Selected()) != 1 {
		t.Fatalf("Ctrl+A in a Field selected rows %v", tb.Selected())
	}
}
