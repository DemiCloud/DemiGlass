package ui

import "testing"

// A press that opens or closes a modal must not leave a drag running in the
// view that had it, which never sees the release as the top view.
func TestModalEndsDrag(t *testing.T) {
	tb := &Table{
		Columns: []Column{{Title: "Name", Width: 200}},
		Len:     func() int { return 10 },
		Cell:    func(r, c int) string { return "row" },
	}
	s := NewSim(Config{Root: &tableView{tb}}, 400, 400)
	defer s.Close()
	drifted := func(what string) {
		t.Helper()
		before := len(tb.Selected())
		s.Move(50, 300)
		s.Frame()
		if n := len(tb.Selected()); n != before {
			t.Errorf("%s: moving with no button selected %d rows, had %d", what, n, before)
		}
	}
	y := tb.rect.Y + tb.hdrH + tb.rowH/2

	tb.OnActivate = func(int) { s.App().PushModal(&Dialog{Title: "Open"}) }
	s.DoubleClick(50, y)
	s.App().PopModal()
	s.Frame()
	drifted("after a modal over the table")

	// The other way round: a table in a modal that closes on double-click,
	// over a view that never passes the release on to it.
	tb = &Table{Columns: tb.Columns, Len: tb.Len, Cell: tb.Cell}
	tb.OnActivate = func(int) { s.App().PopModal() }
	s.App().PushModal(&tableView{tb})
	s.Frame()
	y = tb.rect.Y + tb.hdrH + tb.rowH/2
	s.DoubleClick(50, y)
	s.App().PushModal(&tableView{tb})
	s.Frame()
	drifted("after a modal closed by its table")
}
