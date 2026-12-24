package ui

import "testing"

func TestStops(t *testing.T) {
	// "e" + combining acute, a thumbs-up with a skin tone, a flag, then "x".
	s := "e\u0301" + "\U0001F44D\U0001F3FD" + "\U0001F1E9\U0001F1EA" + "x"
	var fwd []int
	for i := 0; i < len(s); i = nextStop(s, i) {
		fwd = append(fwd, i)
	}
	want := []int{0, 3, 11, 19}
	if len(fwd) != len(want) {
		t.Fatalf("clusters start at %v, want %v", fwd, want)
	}
	for i := range want {
		if fwd[i] != want[i] {
			t.Fatalf("clusters start at %v, want %v", fwd, want)
		}
	}
	for i := len(want) - 1; i > 0; i-- {
		if got := prevStop(s, want[i]); got != want[i-1] {
			t.Errorf("prevStop(%d) = %d, want %d", want[i], got, want[i-1])
		}
	}
	if prevStop(s, 0) != 0 || nextStop(s, len(s)) != len(s) {
		t.Error("stops must stay inside the text")
	}
}

func TestWords(t *testing.T) {
	s := "foo  bar.baz_1 qux"
	for _, c := range []struct{ from, next, prev int }{
		{0, 5, 0},
		{3, 5, 0},
		{5, 8, 0},
		{8, 9, 5},
		{9, 15, 8},
		{14, 15, 9},
		{18, 18, 15},
	} {
		if got := nextWord(s, c.from); got != c.next {
			t.Errorf("nextWord(%d) = %d, want %d", c.from, got, c.next)
		}
		if got := prevWord(s, c.from); got != c.prev {
			t.Errorf("prevWord(%d) = %d, want %d", c.from, got, c.prev)
		}
	}
}

func TestClean(t *testing.T) {
	if got := cleanPaste("a\r\nb\rc\x00d\x1b[0me\tf"); got != "a\nb\ncd[0me\tf" {
		t.Errorf("cleanPaste = %q", got)
	}
	if got := cleanLine("a\r\nb\tc\x07"); got != "abc" {
		t.Errorf("cleanLine = %q", got)
	}
}

func TestFieldEditsByGrapheme(t *testing.T) {
	f := &Field{}
	f.set("hi " + "\U0001F44D\U0001F3FD")
	f.keyRaw(scBackspace, false)
	if f.Text != "hi " {
		t.Errorf("Backspace left %q, want the whole emoji gone", f.Text)
	}
	f.set("one two three")
	f.keyRaw(scBackspace, true)
	if f.Text != "one two " {
		t.Errorf("Ctrl+Backspace left %q", f.Text)
	}
	f.cur = 0
	f.keyRaw(scDelete, true)
	if f.Text != "two " {
		t.Errorf("Ctrl+Delete left %q", f.Text)
	}
	f.keyRaw(scRight, true)
	if f.cur != 4 {
		t.Errorf("Ctrl+Right put the caret at %d", f.cur)
	}
	f.keyRaw(scLeft, true)
	if f.cur != 0 {
		t.Errorf("Ctrl+Left put the caret at %d", f.cur)
	}
}

func TestTextAreaEditsByGrapheme(t *testing.T) {
	a := NewTextArea("ab " + "e\u0301")
	a.row, a.col = 0, len(a.lines[0])
	a.keyRaw(scBackspace, false, 10)
	if a.lines[0] != "ab " {
		t.Errorf("Backspace left %q, want the accented letter gone", a.lines[0])
	}
	a.keyRaw(scBackspace, true, 10)
	if a.lines[0] != "" {
		t.Errorf("Ctrl+Backspace left %q", a.lines[0])
	}
}

func TestPasswordField(t *testing.T) {
	f := &Field{Password: true}
	f.set("hunter 2 " + "\U0001F44D\U0001F3FD")
	if got := f.shown(f.Text); got != "\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022" {
		t.Errorf("shown = %q, want one bullet per grapheme", got)
	}
	f.Text = "hunter2"
	f.cur, f.anchor, f.on = len(f.Text), pos{}, true
	f.keyRaw(scC, true)
	f.keyRaw(scX, true)
	if f.Text != "hunter2" {
		t.Errorf("Ctrl+X changed a password: %q", f.Text)
	}
	f.on = false
	f.keyRaw(scLeft, true)
	if f.cur != 0 {
		t.Errorf("Ctrl+Left stopped at %d, want the start", f.cur)
	}
	f.keyRaw(scRight, true)
	if f.cur != len(f.Text) {
		t.Errorf("Ctrl+Right stopped at %d, want the end", f.cur)
	}
	f.keyRaw(scBackspace, true)
	if f.Text != "" {
		t.Errorf("Ctrl+Backspace left %q", f.Text)
	}
}

type optField struct {
	f    *Field
	show bool
}

func (v *optField) Draw(c *Canvas, r Rect) {
	if v.show {
		c.Field(v.f, r.X+10, r.Y+10, 120)
	}
}
func (v *optField) Event(Event) bool { return false }

func TestFocusDropsWhenFieldLeavesTree(t *testing.T) {
	v := &optField{f: &Field{}, show: true}
	s := NewSim(Config{Root: v}, 200, 100)
	s.Frame()
	s.App().focus = v.f
	s.Frame()
	if s.App().focus != v.f {
		t.Fatal("focus lost while the field is drawn")
	}
	v.show = false
	s.Frame()
	if s.App().focus != nil {
		t.Error("focus still points at a field that left the tree")
	}
}

type idView struct{}

func (idView) Draw(c *Canvas, r Rect) {
	c.ID("save")
	c.Button("OK", r.X+10, r.Y+10, 0, nil)
	c.Button("OK", r.X+10, r.Y+50, 0, nil)
}
func (idView) Event(Event) bool { return false }

func TestCanvasIDTagsNextNode(t *testing.T) {
	s := NewSim(Config{Root: idView{}}, 200, 100)
	s.App().a11yEnable()
	s.Frame()
	n, ok := s.FindID("save")
	if !ok || n.Role != RoleButton || n.R.Y > 40 {
		t.Fatalf("FindID = %+v %v, want the first OK button", n, ok)
	}
}

func TestModalGivesBackKeyboardFocus(t *testing.T) {
	s := NewSim(Config{Root: idView{}}, 200, 100)
	s.Frame()
	a := s.App()
	a.focusKey = "k"
	a.PushModal(idView{})
	if a.focusKey != nil {
		t.Fatal("modal inherits the page's keyboard focus")
	}
	a.PopModal()
	if a.focusKey != "k" {
		t.Errorf("focusKey = %v after the modal closed, want it back", a.focusKey)
	}
}

type labelView struct{}

func (labelView) Draw(c *Canvas, r Rect) {
	c.Label("Delete Alice")
	c.Button("Delete", r.X+10, r.Y+10, 0, nil)
	c.Label("Delete Bob")
	c.Button("Delete", r.X+10, r.Y+50, 0, nil)
}
func (labelView) Event(Event) bool { return false }

func TestCanvasLabelNamesNextNode(t *testing.T) {
	s := NewSim(Config{Root: labelView{}}, 200, 100)
	s.App().a11yEnable()
	s.Frame()
	a, ok1 := s.FindNode(RoleButton, "Delete Alice")
	b, ok2 := s.FindNode(RoleButton, "Delete Bob")
	if !ok1 || !ok2 || a.R.Y >= b.R.Y {
		t.Fatalf("labelled buttons: %+v %v, %+v %v", a, ok1, b, ok2)
	}
}

func TestFieldDirectTextAssignClampsCaret(t *testing.T) {
	f := &Field{}
	f.set("abcdef")
	f.Text = "" // assigned directly, so cur still points past the end
	f.keyRaw(scBackspace, false)
	f.Text = "ab"
	f.cur = 9
	f.insert("c")
	if f.Text != "abc" || f.cur != 3 {
		t.Errorf("got %q cur %d", f.Text, f.cur)
	}
}
