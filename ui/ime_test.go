package ui

import "testing"

func TestPreeditField(t *testing.T) {
	s, v, _ := newEditSim(t)
	s.Click(50, 25)
	s.Type("ab")
	s.Frame()
	base := s.App().ime.rect
	if !s.App().ime.on {
		t.Fatal("a focused field should take input methods")
	}
	s.Preedit("にほん", len("にほ"))
	if !s.Has("abにほん") {
		t.Fatalf("preedit not drawn at the caret: %v", s.Texts())
	}
	if v.f.Text != "ab" {
		t.Fatalf("preedit must not change the text: %q", v.f.Text)
	}
	if r := s.App().ime.rect; r.X < base.X || r.W < 3 {
		t.Fatalf("candidate rect should span the preedit: %v after %v", r, base)
	}
	s.Type("日本")
	if v.f.Text != "ab日本" || s.App().composing() {
		t.Fatalf("commit: %q %v", v.f.Text, s.App().ime.pre)
	}
	s.Preedit("x", 1)
	s.Preedit("", 0)
	if s.App().composing() {
		t.Fatal("empty preedit ends the composition")
	}
}

func TestPreeditEmptyFieldHidesPlaceholder(t *testing.T) {
	s, v, _ := newEditSim(t)
	v.f.Placeholder = "name"
	s.Click(50, 25)
	if !s.Has("name") {
		t.Fatal("placeholder")
	}
	s.Preedit("か", 3)
	if s.Has("name") || !s.Has("か") {
		t.Fatalf("%v", s.Texts())
	}
}

func TestPreeditDroppedWhenFocusLeaves(t *testing.T) {
	s, _, _ := newEditSim(t)
	s.Click(50, 25)
	s.Preedit("か", 3)
	s.Click(300, 300)
	s.Frame()
	if s.App().ime.on || s.App().composing() {
		t.Fatalf("no text widget has focus: on %v pre %v", s.App().ime.on, s.App().ime.pre)
	}
}

func TestPreeditCursorSnapsToRune(t *testing.T) {
	s, _, _ := newEditSim(t)
	s.Click(50, 25)
	s.Preedit("かな", 1) // inside the first rune
	if got := s.App().ime.pre.cur; got != 3 {
		t.Fatalf("cur = %d", got)
	}
}

type areaView struct{ ta *TextArea }

func (v *areaView) Draw(c *Canvas, r Rect) {
	c.TextArea(v.ta, Rect{r.X + 10, r.Y + 10, 280, 100}, c.a.focusArea == v.ta)
}
func (v *areaView) Event(Event) bool { return false }

func TestPreeditTextArea(t *testing.T) {
	v := &areaView{NewTextArea("")}
	s := NewSim(Config{Root: v}, 320, 200)
	s.Click(40, 30)
	if s.App().focusArea != v.ta {
		t.Fatal("text area not focused")
	}
	s.Type("hi")
	s.Preedit("かな", 6)
	if !s.App().ime.on || !s.App().composing() {
		t.Fatal("text area should take input methods")
	}
	if v.ta.Text() != "hi" {
		t.Fatalf("%q", v.ta.Text())
	}
	s.Type("仮名")
	if v.ta.Text() != "hi仮名" {
		t.Fatalf("%q", v.ta.Text())
	}
}

func TestPreeditEditableCombo(t *testing.T) {
	s, cb, _ := newEditComboSim()
	s.Click(40, 20)
	s.Type("x")
	s.Preedit("かな", 6)
	if !s.App().ime.on || !s.Has("xかな") {
		t.Fatalf("combo should show the preedit: %v", s.Texts())
	}
	s.Type("仮")
	if cb.Text() != "x仮" {
		t.Fatalf("%q", cb.Text())
	}
}
