package ui

import "testing"

func TestClickKeepsFocusedComboTyping(t *testing.T) {
	for _, frames := range []int{1, 3} {
		s, cb, _ := newComboSim()
		cb.Mode = ComboEdit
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
	cb.Mode = ComboEdit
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

type fieldComboView struct {
	f  *Field
	cb *Combo
}

func (v fieldComboView) Draw(c *Canvas, r Rect) {
	c.Field(v.f, r.X+10, r.Y+10, 200)
	v.cb.Draw(c, r.X+10, r.Y+60, 200)
}
func (v fieldComboView) Event(e Event) bool { return v.cb.Event(e) }

func TestComboClickTakesFocusFromField(t *testing.T) {
	for _, arrow := range []bool{false, true} {
		f := &Field{}
		cb := &Combo{Items: []string{"a", "b"}, Selected: -1, Mode: ComboEdit, Placeholder: "pick"}
		s := NewSim(Config{Root: comboView{&Combo{}}}, 300, 200)
		s.App().PushModal(fieldComboView{f, cb}) // a dialog: the page layer is not the top
		s.Frame()
		s.App().Focus(f)
		s.Frame()
		x, y := cb.rect.X+20, cb.rect.Y+cb.rect.H/2
		if arrow {
			x = cb.arrow.X + 4
		}
		s.Click(x, y)
		if s.App().focus != nil {
			t.Fatalf("arrow=%v: the Field kept the keyboard after the Combo was clicked", arrow)
		}
		if !cb.focused {
			t.Fatalf("arrow=%v: the Combo is not focused", arrow)
		}
	}
}

func TestComboClickInDialogTakesFocusFromField(t *testing.T) {
	f := &Field{}
	cb := &Combo{Items: []string{"a", "b"}, Selected: -1, Mode: ComboEdit, Placeholder: "pick"}
	s := NewSim(Config{Root: comboView{&Combo{}}}, 400, 300)
	d := &Dialog{Title: "t", Body: fieldComboView{f, cb}, Right: []DialogButton{{Label: "OK", Default: true}}}
	d.Open(s.App())
	s.Frame()
	s.App().Focus(f)
	s.Frame()
	s.Click(cb.rect.X+20, cb.rect.Y+cb.rect.H/2)
	s.Frame()
	s.Frame()
	if s.App().focus != nil {
		t.Fatalf("the Field kept focus after the Combo was clicked")
	}
}
