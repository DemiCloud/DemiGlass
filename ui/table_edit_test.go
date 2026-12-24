package ui

import (
	"reflect"
	"testing"
)

type editLog struct {
	row, col int
	text     string
}

func newCellEditSim(t *testing.T) (*Sim, *Table, *[][]string, *[]editLog) {
	data := [][]string{{"carol", "1", "x"}, {"alice", "9", "y"}, {"Bob", "30", "z"}}
	var log []editLog
	tb := &Table{
		Columns:  []Column{{Title: "Name", Width: 100}, {Title: "Size", Width: 100}, {Title: "Tag", Width: 100}},
		Len:      func() int { return len(data) },
		Cell:     func(r, c int) string { return data[r][c] },
		Key:      func(r int) string { return data[r][0] },
		Editable: func(r, c int) bool { return c != 1 },
		OnEdit:   func(r, c int, s string) { log = append(log, editLog{r, c, s}) },
	}
	return NewSim(Config{Root: tblView{tb}}, 600, 300), tb, &data, &log
}

func TestTableEditCommitAndCancel(t *testing.T) {
	s, tb, _, log := newCellEditSim(t)
	s.Click(50, rowY(1))
	s.Key(KeyF2)
	if r, c, ok := tb.Editing(); !ok || r != 1 || c != 0 {
		t.Fatal(r, c, ok)
	}
	s.Type("zed") // the text was all selected
	s.Key(scReturn)
	if _, _, ok := tb.Editing(); ok {
		t.Fatal("still editing")
	}
	if !reflect.DeepEqual(*log, []editLog{{1, 0, "zed"}}) {
		t.Fatal(*log)
	}
	if !s.Has("alice") || s.Has("zed") {
		t.Fatal("the table must keep showing Cell until the data changes")
	}
	// No change: no OnEdit. Esc: no OnEdit.
	s.Key(scReturn)
	s.Key(scReturn)
	s.Key(KeyF2)
	s.Type("q")
	s.Key(scEscape)
	if len(*log) != 1 {
		t.Fatal(*log)
	}
	if _, _, ok := tb.Editing(); ok {
		t.Fatal("still editing")
	}
}

func TestTableEditStartsAndOpens(t *testing.T) {
	s, tb, _, log := newCellEditSim(t)
	opened := 0
	tb.OnActivateCell = func(r, c int) { opened++ }
	s.Click(150, rowY(0)) // Size is not editable: Enter opens
	s.Key(scReturn)
	if opened != 1 {
		t.Fatal(opened)
	}
	if _, _, ok := tb.Editing(); ok {
		t.Fatal("not editable")
	}
	s.Click(250, rowY(2))
	s.a.event(Event{Kind: EventMouseDown, X: 250, Y: rowY(2), Button: 1, Clicks: 2})
	s.a.event(Event{Kind: EventMouseUp, X: 250, Y: rowY(2), Button: 1})
	s.Frame()
	if r, c, ok := tb.Editing(); !ok || r != 2 || c != 2 || opened != 1 {
		t.Fatal(r, c, ok, opened)
	}
	s.Type("w")
	s.Click(50, rowY(0)) // elsewhere commits
	if !reflect.DeepEqual(*log, []editLog{{2, 2, "w"}}) {
		t.Fatal(*log)
	}
	if _, _, ok := tb.Editing(); ok {
		t.Fatal("still editing")
	}
	if tb.Edit(0, 1) {
		t.Fatal("Edit on a cell that is not editable")
	}
	if !tb.Edit(0, 2) {
		t.Fatal("Edit")
	}
}

func TestTableEditTab(t *testing.T) {
	s, tb, _, log := newCellEditSim(t)
	tb.Edit(0, 0)
	s.Frame()
	s.Type("a")
	s.Key(scTab) // commits, then Size is skipped: Tag
	if r, c, _ := tb.Editing(); r != 0 || c != 2 {
		t.Fatal(r, c)
	}
	s.Key(scTab, "shift")
	if r, c, _ := tb.Editing(); r != 0 || c != 0 {
		t.Fatal(r, c)
	}
	s.Key(scTab, "shift") // the first editable cell: just commits
	if _, _, ok := tb.Editing(); ok {
		t.Fatal("still editing")
	}
	if !reflect.DeepEqual(*log, []editLog{{0, 0, "a"}}) {
		t.Fatal(*log)
	}
	tb.Edit(0, 2)
	s.Frame()
	s.Key(scTab) // wraps to the next row
	if r, c, _ := tb.Editing(); r != 1 || c != 0 {
		t.Fatal(r, c)
	}
}

func TestTableEditFollowsRow(t *testing.T) {
	s, tb, data, log := newCellEditSim(t)
	tb.Edit(1, 0) // alice
	s.Frame()
	s.Type("al2")
	*data = [][]string{{"zoe", "0", "-"}, {"Bob", "30", "z"}, {"alice", "9", "y"}}
	tb.Refresh()
	s.Frame()
	if r, _, ok := tb.Editing(); !ok || r != 2 {
		t.Fatal(r, ok)
	}
	s.Key(scReturn)
	if !reflect.DeepEqual(*log, []editLog{{2, 0, "al2"}}) {
		t.Fatal(*log)
	}
	tb.Edit(2, 0)
	s.Frame()
	*data = (*data)[:2]
	tb.Refresh()
	if _, _, ok := tb.Editing(); ok {
		t.Fatal("the row is gone")
	}
	s.Frame()
	if s.a.focus != nil {
		t.Fatal("focus left on a dead editor")
	}
}

func TestTableEditCell(t *testing.T) {
	tb := &Table{
		Columns:  []Column{{Title: "Name", Width: 120}},
		Len:      func() int { return 2 },
		Cell:     func(r, c int) string { return []string{"alice", "bob"}[r] },
		Editable: func(r, c int) bool { return true },
	}
	var got string
	tb.OnEdit = func(r, c int, s string) { got = s }
	s := NewCellSim(Config{Root: tblView{tb}}, 40, 6)
	s.Click(2, 1)
	s.Key(KeyF2)
	if _, _, ok := tb.Editing(); !ok {
		t.Fatal("not editing\n" + s.Grid())
	}
	s.Type("hi")
	if _, _, ok := s.Find("hi"); !ok {
		t.Fatal(s.Grid())
	}
	s.Key(scReturn)
	if got != "hi" {
		t.Fatal(got)
	}
}

func TestTableChoiceCell(t *testing.T) {
	tb := &Table{
		Columns:  []Column{{Title: "On", Width: 120}},
		Len:      func() int { return 1 },
		Cell:     func(r, c int) string { return "No" },
		Editable: func(r, c int) bool { return true },
		Choices:  func(r, c int) ([]string, bool) { return []string{"Yes", "No"}, false },
	}
	var got string
	tb.OnEdit = func(r, c int, s string) { got = s }
	s := NewCellSim(Config{Root: tblView{tb}}, 40, 8)
	s.Click(2, 1)
	s.Key(KeyF2)
	s.Frame()
	x, y, ok := s.Find("Yes")
	if !ok {
		t.Fatal(s.Grid())
	}
	s.Click(x, y)
	s.Frame()
	if got != "Yes" {
		t.Fatal(got, s.Grid())
	}
}

func newChoiceSim(free bool) (*Sim, *Table, *[]editLog) {
	data := []string{"No", "Yes"}
	var log []editLog
	tb := &Table{
		Columns:  []Column{{Title: "On", Width: 160}},
		Len:      func() int { return len(data) },
		Cell:     func(r, c int) string { return data[r] },
		Editable: func(r, c int) bool { return true },
		Choices:  func(r, c int) ([]string, bool) { return []string{"Yes", "No", "Maybe"}, free },
		OnEdit:   func(r, c int, s string) { log = append(log, editLog{r, c, s}) },
	}
	return NewSim(Config{Root: tblView{tb}}, 600, 300), tb, &log
}

func TestTableChoicePick(t *testing.T) {
	s, tb, log := newChoiceSim(false)
	tb.Edit(0, 0)
	s.Frame()
	s.Frame()
	if s.a.popup == nil || !s.Has("Maybe") {
		t.Fatal("the list is not open")
	}
	s.ClickText("Maybe")
	s.Frame()
	if !reflect.DeepEqual(*log, []editLog{{0, 0, "Maybe"}}) {
		t.Fatal(*log)
	}
	if _, _, ok := tb.Editing(); ok || s.a.popup != nil {
		t.Fatal("still editing")
	}
	// Picking what the cell already shows commits nothing.
	tb.Edit(1, 0)
	s.Frame()
	s.Frame()
	s.ClickText("Yes")
	s.Frame()
	if len(*log) != 1 {
		t.Fatal(*log)
	}
}

func TestTableChoiceEscCancels(t *testing.T) {
	s, tb, log := newChoiceSim(false)
	tb.Edit(0, 0)
	s.Frame()
	s.Frame()
	s.Key(scEscape)
	s.Frame()
	if _, _, ok := tb.Editing(); ok || s.a.popup != nil || len(*log) != 0 {
		t.Fatal("Esc must cancel", *log)
	}
}

func TestTableChoiceFree(t *testing.T) {
	s, tb, log := newChoiceSim(true)
	tb.Edit(0, 0)
	s.Frame()
	if s.a.popup != nil {
		t.Fatal("an editable list waits for the arrow")
	}
	s.Type("zsh")
	s.Key(scReturn)
	if !reflect.DeepEqual(*log, []editLog{{0, 0, "zsh"}}) {
		t.Fatal(*log)
	}
	tb.Edit(1, 0)
	s.Frame()
	s.Key(scF4)
	s.Frame()
	if s.a.popup == nil {
		t.Fatal("F4 must open the list")
	}
	s.ClickText("Maybe")
	s.Frame()
	if len(*log) != 2 || (*log)[1] != (editLog{1, 0, "Maybe"}) {
		t.Fatal(*log)
	}
	tb.Edit(1, 0)
	s.Frame()
	s.Type("no") // a typed item takes the item's spelling
	s.Key(scReturn)
	if len(*log) != 3 || (*log)[2] != (editLog{1, 0, "No"}) {
		t.Fatal(*log)
	}
}

func newDateCellSim() (*Sim, *Table, *[]editLog) {
	var log []editLog
	tb := &Table{
		Columns:    []Column{{Title: "Name", Width: 100}, {Title: "Due", Width: 120}},
		Len:        func() int { return 2 },
		Cell:       func(r, c int) string { return [][]string{{"a", "2026-03-15"}, {"b", ""}}[r][c] },
		Editable:   func(r, c int) bool { return c == 1 },
		DateFormat: func(r, c int) string { return "2006-01-02" },
		OnEdit:     func(r, c int, s string) { log = append(log, editLog{r, c, s}) },
	}
	return NewSim(Config{Root: tblView{tb}}, 600, 300), tb, &log
}

func TestTableDateTyped(t *testing.T) {
	s, tb, log := newDateCellSim()
	s.Click(150, rowY(1))
	s.Key(KeyF2)
	s.Type("2026-4-2")
	s.Key(scReturn)
	if _, _, ok := tb.Editing(); ok || !reflect.DeepEqual(*log, []editLog{{1, 1, "2026-04-02"}}) {
		t.Fatal(*log)
	}
	// Text that is no date is dropped.
	s.Key(KeyF2)
	s.Type("nope")
	s.Key(scReturn)
	if len(*log) != 1 {
		t.Fatal(*log)
	}
	// An empty text clears.
	s.Click(150, rowY(0))
	s.Key(KeyF2)
	s.Key(scBackspace)
	s.Key(scReturn)
	if len(*log) != 2 || (*log)[1] != (editLog{0, 1, ""}) {
		t.Fatal(*log)
	}
}

func TestTableDateCalendarPick(t *testing.T) {
	s, tb, log := newDateCellSim()
	s.Click(150, rowY(0))
	s.Key(KeyF2)
	s.Key(scF4)
	if tb.ed == nil || !tb.ed.dp.isOpen() {
		t.Fatal("calendar not open")
	}
	s.Key(scRight) // 16 March
	s.Key(scReturn)
	if _, _, ok := tb.Editing(); ok || !reflect.DeepEqual(*log, []editLog{{0, 1, "2026-03-16"}}) {
		t.Fatal(*log)
	}
	// Esc closes the calendar first, then cancels the edit.
	s.Key(KeyF2)
	s.Key(scF4)
	s.Key(scEscape)
	if _, _, ok := tb.Editing(); !ok {
		t.Fatal("Esc on the calendar must keep the edit")
	}
	s.Key(scEscape)
	if _, _, ok := tb.Editing(); ok || len(*log) != 1 {
		t.Fatal(*log)
	}
}

func TestTableDateCalendarPickSameDay(t *testing.T) {
	s, tb, log := newDateCellSim()
	s.Click(150, rowY(0))
	s.Key(KeyF2)
	s.Key(scF4)
	s.Key(scReturn) // the day the cell already holds
	if _, _, ok := tb.Editing(); ok || len(*log) != 0 {
		t.Fatal("picking the held day must end the edit without a change:", *log)
	}
}
