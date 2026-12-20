package ui

import "testing"

type tnode struct{ id, name string }

func tkey(n tnode) string { return n.id }

func TestBindTreeKeepsOpenAndChosen(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	m := NewNodes(s.App(), tkey)
	m.Reset([]tnode{{"a", "A"}, {"b", "B"}}, func(n tnode) []tnode {
		if n.id == "a" {
			return []tnode{{"a1", "A1"}}
		}
		return nil
	})
	s.Frame()
	tr := &Tree{}
	BindTree[string, tnode](tr, m, func(n tnode) string { return n.name })
	if len(tr.Roots) != 2 || len(tr.Roots[0].Children) != 1 {
		t.Fatalf("tree shape wrong: %+v", tr.Roots)
	}
	tr.Roots[0].Open = true
	tr.Select(tr.Roots[0].Children[0])
	a := "a"
	m.Upsert(&a, tnode{"a2", "A2"})
	m.Remove("b")
	s.Frame()
	if len(tr.Roots) != 1 {
		t.Fatalf("roots %d after removing b", len(tr.Roots))
	}
	r := tr.Roots[0]
	if !r.Open || len(r.Children) != 2 || tr.Selected != r.Children[0] {
		t.Errorf("open=%v kids=%d chosen=%v", r.Open, len(r.Children), tr.Selected)
	}
	m.Remove("a1")
	s.Frame()
	if tr.Selected != nil {
		t.Errorf("chosen node was removed but %v is still chosen", tr.Selected)
	}
	m.Remove("a")
	s.Frame()
	if len(tr.Roots) != 0 {
		t.Errorf("removing a root left %d roots", len(tr.Roots))
	}
}
