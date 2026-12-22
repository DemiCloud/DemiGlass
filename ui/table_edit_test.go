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
	tb.OnOpenCell = func(r, c int) { opened++ }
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
