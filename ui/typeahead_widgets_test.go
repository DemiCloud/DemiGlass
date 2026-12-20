package ui

import (
	"testing"
	"time"
)

func TestListTypeahead(t *testing.T) {
	s, l, _, _ := newListSim(30)
	l.Items[7], l.Items[8] = "Seven", "Sevres"
	s.Type("s")
	if l.Selected != -1 {
		t.Fatal("typing chose a row before the list had the keyboard")
	}
	s.Key(scTab)
	for _, c := range "sevr" {
		s.Type(string(c))
	}
	if l.Selected != 8 || l.top+l.pageRows() <= 8 {
		t.Fatalf("\"sevr\": selected %d, top %d", l.Selected, l.top)
	}
	s.Advance(2 * time.Second)
	s.Type("i")
	if l.Selected != 9 {
		t.Fatalf("\"i\" after a pause: selected %d", l.Selected)
	}
}

func TestTreeTypeahead(t *testing.T) {
	s, tr, m, changed, _ := newTreeSim()
	s.Key(scTab)
	s.Type("c")
	if tr.Selected != m["C"] || len(*changed) != 1 {
		t.Fatalf("selected %v, changes %v", tr.Selected, *changed)
	}
	s.Advance(2 * time.Second)
	s.Type("b")
	if tr.Selected != m["B"] {
		t.Fatalf("selected %v", tr.Selected)
	}
}

func TestComboTypeahead(t *testing.T) {
	s, cb, got := newComboSim()
	s.Key(scTab)
	s.Type("g")
	if cb.Selected != 2 || len(*got) != 1 {
		t.Fatalf("selected %d, changes %v", cb.Selected, *got)
	}
	s.Type("x")
	if cb.Selected != 2 {
		t.Fatalf("no match moved the choice: %d", cb.Selected)
	}
}
