package ui

import (
	"reflect"
	"testing"
)

func TestGroupRows(t *testing.T) {
	items := []string{"a", "b", "c", "d"}
	rows, idx, off, head := groupRows(items, map[int]string{0: "One", 2: "Two"}, []int{0, 1, 2, 3})
	if !reflect.DeepEqual(rows, []string{"One", "a", "b", "-", "Two", "c", "d"}) {
		t.Fatalf("rows %v", rows)
	}
	if !reflect.DeepEqual(idx, []int{-1, 0, 1, -1, -1, 2, 3}) || !head[0] || !head[4] || head[3] {
		t.Fatalf("idx %v head %v off %v", idx, head, off)
	}
	// filtering: a group with nothing visible loses its heading
	rows, idx, _, _ = groupRows(items, map[int]string{0: "One", 2: "Two"}, []int{3})
	if !reflect.DeepEqual(rows, []string{"Two", "d"}) || !reflect.DeepEqual(idx, []int{-1, 3}) {
		t.Fatalf("filtered rows %v idx %v", rows, idx)
	}
}

func TestMultiComboGroupsAndClear(t *testing.T) {
	s, mc, got := newMultiSim(320)
	mc.Groups = map[int]string{0: "Core", 2: "Edge"}
	mc.SetChosen([]int{1})
	s.Frame()
	s.Click(60, 20)
	if !mc.isOpen() {
		t.Fatal("list not open")
	}
	if !reflect.DeepEqual(s.App().popup.items, []string{"Core", "Alpha", "-", "Edge", "Gamma", "Delta"}) {
		t.Fatalf("list %v", s.App().popup.items)
	}
	s.Key(scDown) // skips the heading
	s.Key(scReturn)
	if !reflect.DeepEqual(mc.Chosen(), []int{1, 0}) {
		t.Fatalf("chosen %v", mc.Chosen())
	}
	if mc.clearR.W == 0 {
		t.Fatal("no clear-all button")
	}
	s.Frame()
	s.Click(mc.clearR.X+mc.clearR.W/2, mc.clearR.Y+mc.clearR.H/2)
	if len(mc.Chosen()) != 0 || len(*got) != 2 {
		t.Fatalf("chosen %v callbacks %v", mc.Chosen(), *got)
	}
}

func TestComboGroupsPick(t *testing.T) {
	cb := &Combo{Items: []string{"a", "b", "c"}, Groups: map[int]string{0: "One", 2: "Two"}}
	s := NewSim(Config{Root: comboView{cb}}, 320, 300)
	s.Click(60, 20)
	if err := s.ClickText("c"); err != nil {
		t.Fatal(err)
	}
	if cb.Selected != 2 {
		t.Fatalf("selected %d", cb.Selected)
	}
}

func TestChips(t *testing.T) {
	s, _, _ := newMultiSim(320)
	c := &Canvas{a: s.App()}
	w1, h := c.ChipSize("a long label here", 0, ChipStyle{})
	w2, _ := c.ChipSize("a long label here", 0, ChipStyle{Width: w1 / 2})
	if w2 > w1/2 || h == 0 {
		t.Fatalf("w1 %d w2 %d h %d", w1, w2, h)
	}
}
