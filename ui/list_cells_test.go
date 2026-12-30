package ui

import (
	"os"
	"strings"
	"testing"
)

func TestListCells(t *testing.T) {
	l := &List{
		Items:  []string{"alpha", "a-much-longer-endpoint-name-than-fits"},
		Widths: []float64{0, 80, 120},
		Cells: func(i int) []ListCell {
			return []ListCell{{Text: "chat", Chip: true}, {Text: []string{"small", "large"}[i]}}
		},
		OnRemove: func(int) {},
		OnRename: func(int, string) bool { return true },
	}
	term := NewCellSim(Config{Root: fullList{listView{l}}}, 50, 8)
	term.Frame()
	c0, r0, ok0 := term.Find("small")
	c1, r1, ok1 := term.Find("large")
	if !ok0 || !ok1 || c0 != c1 || r1 != r0+1 {
		t.Fatalf("columns do not line up:\n%s", term.Grid())
	}
	if g := term.Grid(); !strings.Contains(g, "…") || !strings.Contains(g, "chat") {
		t.Errorf("want a chip and a cut name:\n%s", g)
	}
	l.Edit(0, "alpha")
	term.Frame()
	term.Frame()
	if g := term.Grid(); !strings.Contains(g, "small") {
		t.Errorf("the other columns went while renaming:\n%s", g)
	}
	t.Log("\n" + term.Grid())

	s := NewSim(Config{Root: fullList{listView{l}}}, 420, 120)
	defer s.Close()
	s.Frame()
	if n, ok := s.FindNode(RoleListItem, "alpha"); !ok || n.Value != "chat, small" {
		t.Errorf("item node %+v %v", n, ok)
	}
	// A cut name shows in full on hover; a whole one has no tooltip.
	if s.Has(l.Items[1]) {
		t.Fatal("the long name was not cut")
	}
	s.Move(40, 16)
	s.Advance(2 * tipDelay)
	if n := len(s.Texts()); strings.Count(s.Dump(), "alpha") != 1 {
		t.Errorf("tooltip on a whole name (%d texts): %s", n, s.Dump())
	}
	s.Move(40, 48)
	s.Advance(2 * tipDelay)
	if !s.Has(l.Items[1]) {
		t.Errorf("no tooltip on a cut name: %s", s.Dump())
	}

	// The rename field covers the name column only.
	l.Edit(0, "alpha")
	s.Frame()
	s.Frame()
	var field Rect
	for _, n := range s.Nodes() {
		if n.Role == RoleEdit {
			field = n.R
		}
	}
	chip, ok := s.Find("chat")
	if !ok || field.W == 0 || field.X+field.W > chip.Rect.X {
		t.Errorf("field %+v, chip %+v", field, chip.Rect)
	}

	if p := os.Getenv("SHOT"); p != "" {
		if err := s.PNG(p); err != nil {
			t.Fatal(err)
		}
	}
}

// The row buttons are, left to right, edit, menu, remove.
func TestListButtonOrder(t *testing.T) {
	l := &List{
		Items:    []string{"alpha"},
		OnEdit:   func(int) {},
		OnMenu:   func(int) []MenuItem { return nil },
		OnRemove: func(int) {},
	}
	s := NewSim(Config{Root: fullList{listView{l}}}, 300, 80)
	defer s.Close()
	s.Frame()
	x := map[string]int32{}
	for _, n := range s.Nodes() {
		if n.Role == RoleButton {
			x[strings.Fields(n.Name)[0]] = n.R.X
		}
	}
	if len(x) != 3 || x["Edit"] >= x["More"] || x["More"] >= x["Remove"] {
		t.Errorf("button x: %v", x)
	}
}
