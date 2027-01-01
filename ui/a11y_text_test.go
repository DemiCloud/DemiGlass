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

func TestTextRanges(t *testing.T) {
	r := []rune("one two\nthree")
	check := func(what string, got [3]int, from, to, n int) {
		t.Helper()
		if got != [3]int{from, to, n} {
			t.Errorf("%s = %v, want [%d %d %d]", what, got, from, to, n)
		}
	}
	move := func(from, to int, unit textUnit, count int) [3]int {
		a, b, n := moveRange(r, from, to, unit, count)
		return [3]int{a, b, n}
	}
	end := func(from, to int, atEnd bool, unit textUnit, count int) [3]int {
		a, b, n := moveEnd(r, from, to, atEnd, unit, count)
		return [3]int{a, b, n}
	}
	check("caret by character", move(0, 0, unitChar, 2), 2, 2, 2)
	check("caret past the end", move(12, 12, unitChar, 5), 13, 13, 1)
	check("word forward", move(0, 4, unitWord, 1), 4, 8, 1)
	check("word past the last", move(4, 8, unitWord, 5), 8, 13, 1)
	check("line back", move(8, 13, unitLine, -3), 0, 8, -1)
	check("whole text", move(0, 13, unitAll, 1), 0, 13, 0)
	check("end by word", end(0, 0, true, unitWord, 1), 0, 4, 1)
	check("start past end", end(0, 4, false, unitWord, 2), 8, 8, 2)
	check("end before start", end(4, 8, true, unitWord, -2), 0, 0, -2)

	if a, b, ok := findText(r, 0, 13, "T", false, true); !ok || a != 4 || b != 5 {
		t.Error("find forward", a, b, ok)
	}
	if a, _, ok := findText(r, 0, 13, "e", true, false); !ok || a != 12 {
		t.Error("find backward", a, ok)
	}
	if _, _, ok := findText(r, 0, 3, "two", false, false); ok {
		t.Error("found text outside the range")
	}
}

func TestA11ySetSelection(t *testing.T) {
	f := &Field{Text: "né abc"}
	n := f.axText(Node{})
	n.sel(1, 4)
	if lo, hi := f.span(); f.Text[lo:hi] != "é a" {
		t.Errorf("field selection %q", f.Text[lo:hi])
	}
	pw := &Field{Text: "sécret", Password: true}
	n = pw.axText(Node{})
	n.sel(2, 2)
	if pw.cur != 4 {
		t.Errorf("password caret at byte %d", pw.cur)
	}
	area := NewTextArea("ab\ncéd")
	n = area.axNode(Rect{}, true)
	n.sel(1, 5)
	n = area.axNode(Rect{}, true)
	if n.from != 1 || n.to != 5 || n.caret != 5 {
		t.Errorf("area selection %d..%d caret %d", n.from, n.to, n.caret)
	}
}
