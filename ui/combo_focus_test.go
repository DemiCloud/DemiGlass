package ui

import "testing"

func TestClickKeepsFocusedComboTyping(t *testing.T) {
	for _, frames := range []int{1, 3} {
		s, cb, _ := newComboSim()
		cb.Editable = true
		cb.Items = []string{"/bin/bash", "/bin/sh"}
		cb.Select(0)
		s.App().Focus(cb)
		for i := 0; i < frames; i++ {
			s.Frame()
		}
		if err := s.ClickText("/bin/bash"); err != nil {
			t.Fatal(err)
		}
		s.Type("/opt/sh")
		if cb.Text() != "/opt/sh" {
			t.Fatalf("%d frames: text %q after click then typing", frames, cb.Text())
		}
	}
}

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
