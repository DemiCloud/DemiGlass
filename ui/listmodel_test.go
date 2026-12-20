package ui

import "testing"

type dev struct {
	mac, name string
}

func newDevs(s *Sim, names ...string) *Rows[string, dev] {
	r := NewRows(s.App(), func(d dev) string { return d.mac })
	for _, n := range names {
		r.Upsert(dev{n, "dev " + n})
	}
	return r
}

func TestRowsReportByKeyAndCoalesce(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	r := newDevs(s, "a", "b")
	var got [][]Change[string]
	r.Subscribe(func(c []Change[string]) { got = append(got, c) })
	s.Frame()
	got = nil
	if r.Len() != 2 {
		t.Fatalf("views see %d rows, want 2", r.Len())
	}
	r.Upsert(dev{"c", "dev c"})
	r.Upsert(dev{"a", "renamed"})
	r.Remove("b")
	r.Remove("zz")
	if r.Len() != 2 {
		t.Error("views saw rows before the frame")
	}
	s.Frame()
	if len(got) != 1 || len(got[0]) != 3 {
		t.Fatalf("deliveries %v, want one with three changes", got)
	}
	want := []Change[string]{{Inserted, "c"}, {Updated, "a"}, {Removed, "b"}}
	for i, c := range got[0] {
		if c != want[i] {
			t.Errorf("change %d = %v, want %v", i, c, want[i])
		}
	}
	if r.Len() != 2 || r.Key(0) != "a" || r.At(0).name != "renamed" || r.Key(1) != "c" {
		t.Errorf("rows are %v", r.shown)
	}
}

func TestBindListKeepsSelectionByKey(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	r := newDevs(s, "b", "c", "d")
	s.Frame()
	l := &List{}
	BindList(l, r, func(d dev) string { return d.name })
	l.Select(1) // c
	r.Upsert(dev{"a", "dev a"})
	s.Frame()
	if len(l.Items) != 4 || l.Items[l.Selected] != "dev c" {
		t.Fatalf("items %v, selected %d: want dev c still chosen", l.Items, l.Selected)
	}
	r.Remove("b")
	s.Frame()
	if l.Items[l.Selected] != "dev c" {
		t.Errorf("selected %q after a row above was removed", l.Items[l.Selected])
	}
	r.Remove("c")
	s.Frame()
	if l.Selected != -1 {
		t.Errorf("selected %d after its row was removed, want -1", l.Selected)
	}
}

func TestBindTableFollowsRows(t *testing.T) {
	s := NewSim(Config{}, 400, 300)
	r := newDevs(s, "b", "c")
	s.Frame()
	tb := &Table{Columns: []Column{{Title: "Name", Width: 100}}}
	BindTable(tb, r, func(d dev, col int) string { return d.name })
	tb.Select(1)
	r.Upsert(dev{"a", "dev a"})
	s.Frame()
	rows := tb.Selected()
	if len(rows) != 1 || r.Key(rows[0]) != "c" {
		t.Errorf("selected rows %v, want the one with key c", rows)
	}
}

type bnode struct {
	id   string
	kids []bnode
}

func TestBindTreeKeepsOpenAndChosen(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	rows := NewRows(s.App(), func(n bnode) string { return n.id })
	rows.Reset([]bnode{{"a", []bnode{{"a1", nil}}}, {"b", nil}})
	s.Frame()
	tr := &Tree{}
	BindTree[string, bnode](tr, rows, func(n bnode) []bnode { return n.kids }, func(n bnode) string { return n.id }, func(n bnode) string { return n.id })
	if len(tr.Roots) != 2 || len(tr.Roots[0].Children) != 1 {
		t.Fatalf("tree shape wrong: %+v", tr.Roots)
	}
	tr.Roots[0].Open = true
	tr.Selected = tr.Roots[0].Children[0]
	rows.Reset([]bnode{{"b", nil}, {"a", []bnode{{"a1", nil}, {"a2", nil}}}})
	s.Frame()
	a := tr.Roots[1]
	if a.Text != "a" || !a.Open || len(a.Children) != 2 || tr.Selected != a.Children[0] {
		t.Errorf("after the change: open=%v kids=%d chosen=%v", a.Open, len(a.Children), tr.Selected)
	}
}
