package ui

import "testing"

func TestAppFocusCombo(t *testing.T) {
	s, cb, got := newFilterComboSim()
	s.App().Focus(cb)
	s.Frame()
	if !cb.focused || !cb.kbOn {
		t.Fatalf("Focus did not focus the combo: focused=%v kbOn=%v", cb.focused, cb.kbOn)
	}
	s.Type("gam")
	s.Key(scReturn)
	if cb.Selected != 2 || len(*got) != 1 || (*got)[0] != 2 {
		t.Fatalf("typing after Focus: selected %d %v", cb.Selected, *got)
	}
	s.App().Focus(nil)
	s.Frame()
	if cb.kbOn {
		t.Fatal("Focus(nil) left the combo focused")
	}
}
