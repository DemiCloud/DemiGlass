package ui

import "testing"

func TestTextAround(t *testing.T) {
	r := []rune("one  two\nthree")
	for _, c := range []struct {
		at       int
		unit     textUnit
		want     string
		from, to int
	}{
		{0, unitChar, "o", 0, 1},
		{1, unitWord, "one  ", 0, 5},
		{6, unitWord, "two\n", 5, 9},
		{2, unitLine, "one  two\n", 0, 9},
		{14, unitLine, "three", 9, 14},
		{14, unitChar, "", 14, 14},
	} {
		s, from, to := textAround(r, c.at, c.unit)
		if s != c.want || from != c.from || to != c.to {
			t.Errorf("textAround(%d, %d) = %q %d %d, want %q %d %d", c.at, c.unit, s, from, to, c.want, c.from, c.to)
		}
	}
}

type caretView struct {
	f Field
	t *TextArea
}

func (v *caretView) Event(Event) bool { return false }

func (v *caretView) Draw(c *Canvas, r Rect) {
	v.f.Draw(c, r.X, r.Y, r.W)
	v.t.Draw(c, Rect{r.X, r.Y + 60, r.W, 200})
}

// A screen reader is told where the caret is and what is selected, in
// characters, and of an area's whole text.
func TestA11yCaretAndSelection(t *testing.T) {
	v := &caretView{t: NewTextArea("né\nsecond")}
	v.f.Password = true
	s := NewSim(Config{Root: v}, 400, 300)
	var what axChange
	s.App().ax.br = &a11yBridge{changed: func(c []a11yChange) {
		for _, x := range c {
			what |= x.what
		}
	}}
	s.App().a11yEnable()
	s.Frame()
	s.Key(KeyTab)
	s.Type("abc")
	s.Key(KeyLeft, "shift")
	s.Frame()
	n := s.Nodes()[0]
	if !n.text || n.caret != 2 || n.from != 2 || n.to != 3 || what&(axCaret|axSelection) != axCaret|axSelection {
		t.Fatalf("password field: caret %d, selection %d-%d, changes %b", n.caret, n.from, n.to, what)
	}
	s.Key(KeyTab)
	s.Key(KeyDown)
	s.Key(KeyEnd)
	s.Frame()
	a := s.Nodes()[1]
	if !a.multiline || a.Value != "né\nsecond" || a.caret != 9 || a.from != 9 || a.to != 9 {
		t.Fatalf("text area: %q caret %d, selection %d-%d", a.Value, a.caret, a.from, a.to)
	}
}

// A text area is a Tab stop that the keyboard can also leave.
func TestTextAreaKeyboard(t *testing.T) {
	v := &caretView{t: NewTextArea("")}
	s := NewSim(Config{Root: v}, 400, 300)
	s.Frame()
	in := func() bool { return s.App().focusArea == v.t }
	s.Key(KeyTab)
	s.Key(KeyTab)
	s.Key(KeyTab) // indents
	if !in() || v.t.Text() != "    " {
		t.Fatalf("in area %v, text %q", in(), v.t.Text())
	}
	for _, leave := range []func(){
		func() { s.Key(KeyTab, "ctrl") },
		func() { s.Key(KeyTab, "shift") },
		func() { s.Key(KeyEscape); s.Key(KeyTab) },
	} {
		leave()
		if in() || s.App().focus != &v.f {
			t.Fatal("the keyboard did not move on to the field")
		}
		s.Key(KeyTab)
		if !in() {
			t.Fatal("Tab did not come back to the area")
		}
	}
	v.t.ReadOnly = true
	s.Key(KeyTab)
	if in() {
		t.Fatal("Tab did not leave a read-only area")
	}
}

func TestUTF16Span(t *testing.T) {
	const s = "a\U0001F600b\ncd"
	if loc, n := utf16Span(s, 1, 3); loc != 1 || n != 3 {
		t.Errorf("span = %d, %d; want 1, 3", loc, n)
	}
	if got := selectedText(s, 1, 99); got != "\U0001F600b\ncd" {
		t.Errorf("selected = %q", got)
	}
	if got := lineOf(s, 4); got != 1 {
		t.Errorf("line = %d, want 1", got)
	}
}
