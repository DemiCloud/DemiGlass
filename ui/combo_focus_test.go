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
		s.Key(scA, "ctrl") // a click places the caret; select all to replace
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

func editableSim() (*Sim, *Combo) {
	s, cb, _ := newComboSim()
	cb.Editable = true
	cb.Items = []string{"/bin/bash", "/bin/sh"}
	return s, cb
}

func TestEditableComboShowsCaretWhenEmpty(t *testing.T) {
	s, cb := editableSim()
	s.App().Focus(cb)
	s.Frame()
	s.Frame()
	if cb.editing {
		t.Fatal("focus alone should not start an edit")
	}
	if !s.Has("Pick one") {
		t.Fatal("placeholder gone when focused and empty")
	}
}

func TestEditableComboSelectAndDelete(t *testing.T) {
	s, cb := editableSim()
	cb.SetText("/bin/bash")
	s.Frame()
	if err := s.ClickText("/bin/bash"); err != nil {
		t.Fatal(err)
	}
	s.Key(scA, "ctrl")
	s.Key(scBackspace)
	if cb.Text() != "" {
		t.Fatalf("Ctrl+A, Backspace left %q", cb.Text())
	}
	s.Type("zsh")
	s.Key(scLeft)
	s.Key(scLeft, "shift")
	s.Key(scBackspace)
	if cb.Text() != "zh" {
		t.Fatalf("caret and shift-selection editing gave %q", cb.Text())
	}
}

func TestEditableComboClickPlacesCaret(t *testing.T) {
	s, cb := editableSim()
	cb.SetText("abc")
	s.Frame()
	x, y, _ := s.centre("abc")
	s.Click(x, y)
	s.Type("X")
	if got := cb.Text(); got == "X" || len(got) != 4 {
		t.Fatalf("a click should place the caret, not replace the text: %q", got)
	}
}
