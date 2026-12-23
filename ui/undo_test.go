package ui

import "testing"

// clipDrv is a driver with only a clipboard.
type clipDrv struct {
	driver
	clip string
}

func (d *clipDrv) setIME(bool, Rect)     {}
func (d *clipDrv) clipboard() string     { return d.clip }
func (d *clipDrv) setClipboard(s string) { d.clip = s }

type editView struct {
	f     *Field
	ta    *TextArea
	lines []string
}

func (v *editView) Draw(c *Canvas, r Rect) {
	c.Field(v.f, r.X+10, r.Y+10, 200)
	c.TextArea(v.ta, Rect{r.X + 10, r.Y + 60, 280, 100}, false)
	y := r.Y + 180
	for i, l := range v.lines {
		c.SelectableText("doc", i, l, r.X+10, y, 13, false, c.Theme().Text)
		y += c.LineHeight(13, false) + 4
	}
}
func (v *editView) Event(Event) bool { return false }

func newEditSim(t *testing.T) (*Sim, *editView, *clipDrv) {
	t.Helper()
	d := &clipDrv{}
	old := sys
	sys, shiftHeld = d, false
	t.Cleanup(func() { sys, shiftHeld, ctrlHeld = old, false, false })
	v := &editView{f: &Field{}, ta: NewTextArea(""), lines: []string{"alpha beta", "", "gamma delta"}}
	return NewSim(Config{Root: v}, 320, 320), v, d
}

func TestFieldUndoRedo(t *testing.T) {
	s, v, d := newEditSim(t)
	s.Click(50, 25)
	s.Type("h")
	s.Type("i")
	s.Type(" there")
	if v.f.Text != "hi there" {
		t.Fatal(v.f.Text)
	}
	s.Key(scZ, "ctrl") // " there" is a step of its own (starts at a space)
	if v.f.Text != "hi" || v.f.cur != 2 {
		t.Fatalf("%q %d", v.f.Text, v.f.cur)
	}
	s.Key(scZ, "ctrl")
	if v.f.Text != "" {
		t.Fatalf("%q", v.f.Text)
	}
	s.Key(scY, "ctrl")
	s.Key(scZ, "ctrl", "shift") // Ctrl+Shift+Z is not undo
	if v.f.Text != "hi there" {
		t.Fatalf("redo: %q", v.f.Text)
	}
	// Paste is its own step.
	d.clip = "XY"
	s.Key(scV, "ctrl")
	if v.f.Text != "hi thereXY" {
		t.Fatal(v.f.Text)
	}
	s.Key(scZ, "ctrl")
	if v.f.Text != "hi there" {
		t.Fatal(v.f.Text)
	}
	// Cut, then undo restores text and caret.
	s.Key(scA, "ctrl")
	s.Key(scX, "ctrl")
	if v.f.Text != "" || d.clip != "hi there" {
		t.Fatalf("%q %q", v.f.Text, d.clip)
	}
	s.Key(scZ, "ctrl")
	if v.f.Text != "hi there" || v.f.cur != 8 {
		t.Fatalf("%q %d", v.f.Text, v.f.cur)
	}
	// Backspaces coalesce; a caret move breaks the run.
	s.Key(scBackspace)
	s.Key(scBackspace)
	s.Key(scZ, "ctrl")
	if v.f.Text != "hi there" {
		t.Fatalf("%q", v.f.Text)
	}
}

func TestFieldUndoAfterProgrammaticChange(t *testing.T) {
	s, v, _ := newEditSim(t)
	s.Click(50, 25)
	s.Type("abc")
	v.f.Text = "set by app"
	s.Key(scZ, "ctrl")
	if v.f.Text != "set by app" {
		t.Fatalf("stale undo corrupted text: %q", v.f.Text)
	}
	s.Type("!")
	s.Key(scZ, "ctrl")
	if v.f.Text != "set by app" {
		t.Fatalf("%q", v.f.Text)
	}
}

func TestFieldUndoCapAndReadOnly(t *testing.T) {
	s, v, _ := newEditSim(t)
	s.Click(50, 25)
	for range 300 {
		s.Type("a")
		s.Key(scLeft)
	}
	if n := len(v.f.hist.undo); n > maxUndo {
		t.Fatalf("stack %d", n)
	}
	v.f.ReadOnly = true
	v.f.Text = "fixed"
	s.Key(scZ, "ctrl")
	if v.f.Text != "fixed" {
		t.Fatal(v.f.Text)
	}
}

func TestTextAreaUndo(t *testing.T) {
	s, v, d := newEditSim(t)
	s.Click(100, 80)
	s.Type("one")
	s.Key(scReturn)
	s.Type("two")
	if v.ta.Text() != "one\ntwo" {
		t.Fatal(v.ta.Text())
	}
	s.Key(scZ, "ctrl")
	if v.ta.Text() != "one\n" {
		t.Fatalf("%q", v.ta.Text())
	}
	s.Key(scZ, "ctrl")
	if v.ta.Text() != "one" || v.ta.row != 0 || v.ta.col != 3 {
		t.Fatalf("%q %d %d", v.ta.Text(), v.ta.row, v.ta.col)
	}
	s.Key(scY, "ctrl")
	if v.ta.Text() != "one\n" {
		t.Fatalf("%q", v.ta.Text())
	}
	d.clip = "p\nq"
	s.Key(scV, "ctrl")
	s.Key(scZ, "ctrl")
	if v.ta.Text() != "one\n" {
		t.Fatalf("%q", v.ta.Text())
	}
	v.ta.Set("app")
	s.Key(scZ, "ctrl")
	if v.ta.Text() != "app" {
		t.Fatal(v.ta.Text())
	}
}

func TestReadOnlyFieldSelectAndCopy(t *testing.T) {
	s, v, d := newEditSim(t)
	v.f.ReadOnly, v.f.Text = true, "hello big world"
	s.Frame()
	// Double-click selects a word.
	s.Move(50, 25)
	s.send(Event{Kind: EventMouseDown, X: 50, Y: 25, Button: 1, Clicks: 2})
	s.send(Event{Kind: EventMouseUp, X: 50, Y: 25, Button: 1})
	if s.a.focus != v.f {
		t.Fatal("not focused")
	}
	s.Key(scC, "ctrl")
	if d.clip != "hello" {
		t.Fatalf("word: %q", d.clip)
	}
	// Drag across it.
	s.Move(v.f.tx+1, 25)
	s.send(Event{Kind: EventMouseDown, X: v.f.tx + 1, Y: 25, Button: 1, Clicks: 1})
	s.Move(v.f.tx+s.a.textWidth("hello big", 13, false), 25)
	s.send(Event{Kind: EventMouseUp, X: 0, Y: 25, Button: 1})
	s.Key(scC, "ctrl")
	if d.clip != "hello big" {
		t.Fatalf("drag: %q", d.clip)
	}
	// Shift+arrows and Ctrl+A.
	s.Key(scHome)
	s.Key(scRight, "shift")
	s.Key(scRight, "shift")
	s.Key(scC, "ctrl")
	if d.clip != "he" {
		t.Fatalf("shift: %q", d.clip)
	}
	s.Key(scA, "ctrl")
	s.Key(scC, "ctrl")
	if d.clip != "hello big world" {
		t.Fatalf("all: %q", d.clip)
	}
	s.Type("x")
	s.Key(scBackspace)
	if v.f.Text != "hello big world" {
		t.Fatal(v.f.Text)
	}
}

func TestReadOnlyTextAreaSelect(t *testing.T) {
	s, v, d := newEditSim(t)
	v.ta.ReadOnly = true
	v.ta.Set("first line\nsecond line")
	s.Frame()
	s.Click(100, 80)
	s.send(Event{Kind: EventMouseDown, X: 100, Y: 80, Button: 1, Clicks: 2})
	s.send(Event{Kind: EventMouseUp, X: 100, Y: 80, Button: 1})
	s.Key(scC, "ctrl")
	if d.clip != "first" && d.clip != "line" {
		t.Fatalf("word: %q", d.clip)
	}
	s.Key(scA, "ctrl")
	s.Key(scC, "ctrl")
	if d.clip != "first line\nsecond line" {
		t.Fatalf("all: %q", d.clip)
	}
	// Drag from the first line to the second.
	s.Move(v.ta.gtx, v.ta.gy+2)
	s.send(Event{Kind: EventMouseDown, X: v.ta.gtx, Y: v.ta.gy + 2, Button: 1, Clicks: 1})
	s.Move(v.ta.gtx+v.ta.gcw*6, v.ta.gy+v.ta.glh+2)
	s.send(Event{Kind: EventMouseUp, X: 0, Y: 0, Button: 1})
	s.Key(scC, "ctrl")
	if d.clip != "first line\nsecond" {
		t.Fatalf("drag: %q", d.clip)
	}
}

func TestSelectableText(t *testing.T) {
	s, _, d := newEditSim(t)
	y := int32(180 + 5)
	lh := s.a.lineHeight(13, false) + 4
	// Drag from the first line into the third.
	s.Move(12, y)
	s.send(Event{Kind: EventMouseDown, X: 12, Y: y, Button: 1, Clicks: 1})
	s.Move(10+s.a.textWidth("gamma", 13, false), y+2*lh)
	s.send(Event{Kind: EventMouseUp, X: 0, Y: 0, Button: 1})
	s.Key(scC, "ctrl")
	if d.clip != "alpha beta\n\ngamma" {
		t.Fatalf("drag: %q", d.clip)
	}
	// Double click takes a word, triple the line.
	x := 10 + s.a.textWidth("alpha b", 13, false)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 2})
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
	s.Key(scC, "ctrl")
	if d.clip != "beta" {
		t.Fatalf("word: %q", d.clip)
	}
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 3})
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
	s.Key(scC, "ctrl")
	if d.clip != "alpha beta" {
		t.Fatalf("line: %q", d.clip)
	}
	// Right click offers Copy.
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 3})
	if !s.Has("Copy all") {
		t.Fatal("no menu")
	}
}

func TestClipboardChords(t *testing.T) {
	s, v, d := newEditSim(t)
	s.Click(50, 25)
	s.Type("hello")
	s.Key(scA, "ctrl")
	s.Key(scInsert, "ctrl") // copy
	if d.clip != "hello" {
		t.Fatalf("copy: %q", d.clip)
	}
	s.Key(scDelete, "shift") // cut
	if v.f.Text != "" {
		t.Fatalf("cut left %q", v.f.Text)
	}
	s.Key(scInsert, "shift") // paste
	s.Key(scInsert, "shift")
	if v.f.Text != "hellohello" {
		t.Fatalf("paste: %q", v.f.Text)
	}
}

// primDrv is a driver with a PRIMARY selection as well.
type primDrv struct {
	clipDrv
	prim string
}

func (d *primDrv) setPrimary(s string) { d.prim = s }
func (d *primDrv) primary() string     { return d.prim }

func TestPrimarySelection(t *testing.T) {
	s, v, _ := newEditSim(t)
	d := &primDrv{}
	sys = d
	s.Click(50, 25)
	s.Type("hello world")
	// Drag across the field's text: releasing publishes the selection.
	s.send(Event{Kind: EventMouseDown, X: 22, Y: 25, Button: 1, Clicks: 1})
	s.send(Event{Kind: EventMouseMove, X: 300, Y: 25})
	s.send(Event{Kind: EventMouseUp, X: 300, Y: 25, Button: 1})
	if d.prim != "hello world" {
		t.Fatalf("primary %q", d.prim)
	}
	if d.clip != "" {
		t.Fatalf("selecting touched the clipboard: %q", d.clip)
	}
	// A middle click pastes it into the text area.
	s.send(Event{Kind: EventMouseDown, X: 100, Y: 100, Button: 2, Clicks: 1})
	s.send(Event{Kind: EventMouseUp, X: 100, Y: 100, Button: 2})
	if got := v.ta.text(); got != "hello world" {
		t.Fatalf("text area %q", got)
	}
	if v.f.Text != "hello world" {
		t.Fatalf("field changed: %q", v.f.Text)
	}
}

func TestPrimaryFromKeyboardSelection(t *testing.T) {
	s, _, _ := newEditSim(t)
	d := &primDrv{}
	sys = d
	s.Click(50, 25)
	s.Type("hello world")
	s.Key(scLeft, "shift")
	s.Key(scLeft, "shift")
	if d.prim != "ld" {
		t.Fatalf("shift+arrows: primary %q", d.prim)
	}
	s.Key(scA, "ctrl")
	if d.prim != "hello world" {
		t.Fatalf("ctrl+a: primary %q", d.prim)
	}
	d.prim = ""
	s.Key(scLeft)
	if d.prim != "" {
		t.Fatalf("a plain arrow touched primary: %q", d.prim)
	}
}
