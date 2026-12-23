package ui

import "testing"

func TestFocusedAndChanged(t *testing.T) {
	s := NewSim(Config{Root: nullView{}}, 200, 100)
	a := s.App()
	if a.Focused() != nil {
		t.Fatal("focus with nothing focused")
	}
	f, ta := &Field{}, NewTextArea("x")
	a.Focus(f)
	if a.Focused() != Focusable(f) {
		t.Fatal("field not reported")
	}
	a.Focus(ta)
	if a.Focused() != Focusable(ta) {
		t.Fatal("area not reported")
	}
	a.Focus(nil)
	if a.Focused() != nil {
		t.Fatal("focus after taking it away")
	}
	if ta.Changed() {
		t.Fatal("new area is changed")
	}
	ta.Insert("y")
	if !ta.Changed() {
		t.Fatal("insert not noticed")
	}
	ta.Set("z")
	if ta.Changed() {
		t.Fatal("Set did not clear changed")
	}
}
