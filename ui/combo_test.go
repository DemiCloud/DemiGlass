package ui

import "testing"

type comboView struct{ cb *Combo }

func (v comboView) Draw(c *Canvas, r Rect) { v.cb.Draw(c, r.X+10, r.Y+10, 160) }
func (v comboView) Event(e Event) bool     { return v.cb.Event(e) }

func newComboSim() (*Sim, *Combo, *[]int) {
	var got []int
	cb := &Combo{Items: []string{"Alpha", "Beta", "Gamma"}, Selected: -1, Placeholder: "Pick one", OnChange: func(i int) { got = append(got, i) }}
	return NewSim(Config{Root: comboView{cb}}, 300, 200), cb, &got
}

func TestComboPickWithMouse(t *testing.T) {
	s, cb, got := newComboSim()
	if !s.Has("Pick one") {
		t.Fatal("placeholder not shown")
	}
	s.Click(40, 20)
	if s.App().popup == nil || !cb.isOpen() {
		t.Fatal("click did not open the list")
	}
	s.ClickText("Beta")
	if cb.Selected != 1 || len(*got) != 1 || (*got)[0] != 1 {
		t.Fatalf("selected %d, changes %v", cb.Selected, *got)
	}
	if s.App().popup != nil || !s.Has("Beta") {
		t.Fatal("list should close and show Beta")
	}
}

func TestComboKeys(t *testing.T) {
	s, cb, _ := newComboSim()
	s.Key(scDown)
	if cb.Selected != -1 {
		t.Fatal("keys work before the box has focus")
	}
	s.Click(40, 20)
	s.Key(scEscape) // close the list
	if s.App().popup != nil {
		t.Fatal("escape should close the list")
	}
	s.Key(scDown)
	s.Key(scDown)
	if cb.Selected != 1 {
		t.Fatalf("down twice from nothing: %d", cb.Selected)
	}
	s.Key(scEnd)
	s.Key(scDown)
	if cb.Selected != 2 {
		t.Fatalf("end then down: %d", cb.Selected)
	}
	s.Key(scHome)
	if cb.Selected != 0 {
		t.Fatalf("home: %d", cb.Selected)
	}
	s.Key(scSpace)
	if s.App().popup == nil {
		t.Fatal("space should open the list")
	}
}

func TestComboDisabled(t *testing.T) {
	s, cb, _ := newComboSim()
	cb.Disabled = true
	s.Click(40, 20)
	if s.App().popup != nil {
		t.Fatal("a disabled box opened")
	}
}
