package ui

import (
	"image/color"
	"testing"
)

type nwView struct {
	sep  Separator
	link *Link
	exp  *Expander
	menu func() []MenuItem
}

func (v *nwView) Draw(c *Canvas, r Rect) {
	c.ContextMenu(Rect{r.X, r.Y + 100, 200, 80}, v.menu)
	v.sep.Draw(c, r.X+10, r.Y+5, 100)
	v.link.Draw(c, r.X+10, r.Y+10)
	h := v.exp.Draw(c, r.X+10, r.Y+50, 150)
	if v.exp.Open {
		c.Text("content", r.X+30, r.Y+50+h, 13, false, c.a.theme.Text)
	}
}
func (v *nwView) Event(e Event) bool { return v.link.Event(e) || v.exp.Event(e) }

func newNW() (*Sim, *nwView, *[]string) {
	var log []string
	v := &nwView{
		sep:  Separator{},
		link: &Link{Text: "Docs", OnClick: func() { log = append(log, "link") }},
		exp:  &Expander{Title: "More", OnChange: func(o bool) { log = append(log, "exp") }},
		menu: func() []MenuItem { return []MenuItem{{Label: "Copy", Do: func() { log = append(log, "copy") }}} },
	}
	return NewSim(Config{Root: v}, 300, 300), v, &log
}

func TestSeparatorDraws(t *testing.T) {
	s, v, _ := newNW()
	l := s.App().theme.Line
	want := color.NRGBA{l.R, l.G, l.B, 255}
	x, y := int(v.link.rect.X), int(v.link.rect.Y)-5
	if s.p.px(x+50, y) != want || s.p.px(x+50, y+3) == want {
		t.Fatalf("line: %v", s.p.px(x+50, y))
	}
}

func TestLinkClickKeyCursor(t *testing.T) {
	s, v, log := newNW()
	x, y := v.link.rect.X+3, v.link.rect.Y+5
	s.Move(x, y)
	if s.App().win.cursor != CursorHand {
		t.Fatalf("cursor %v", s.App().win.cursor)
	}
	s.Click(x, y)
	if len(*log) != 1 {
		t.Fatalf("click: %v", *log)
	}
	s.Key(scReturn)
	s.Key(scSpace)
	if len(*log) != 3 {
		t.Fatalf("keys: %v", *log)
	}
	v.link.Disabled = true
	s.Click(x, y)
	if len(*log) != 3 {
		t.Fatal("disabled link fired")
	}
}

func TestLinkTab(t *testing.T) {
	s, _, log := newNW()
	s.Key(scTab)
	s.Key(scReturn)
	if len(*log) != 1 || (*log)[0] != "link" {
		t.Fatalf("%v", *log)
	}
}

func TestExpander(t *testing.T) {
	s, v, log := newNW()
	if s.Has("content") {
		t.Fatal("open at start")
	}
	s.Click(v.exp.rect.X+5, v.exp.rect.Y+5)
	if !v.exp.Open || !s.Has("content") {
		t.Fatal("click did not open")
	}
	s.Key(scLeft)
	if v.exp.Open || s.Has("content") {
		t.Fatal("left did not close")
	}
	s.Key(scRight)
	s.Key(scRight)
	if !v.exp.Open || len(*log) != 3 {
		t.Fatalf("right: %v", *log)
	}
	s.Key(scReturn)
	if v.exp.Open {
		t.Fatal("enter did not toggle")
	}
	s.Key(scSpace)
	if !v.exp.Open {
		t.Fatal("space did not toggle")
	}
}

func TestExpanderTab(t *testing.T) {
	s, v, _ := newNW()
	s.Key(scTab)
	s.Key(scTab) // link, then expander
	s.Key(scReturn)
	if !v.exp.Open {
		t.Fatal("tab+enter did not open")
	}
}

func rightClick(s *Sim, x, y int32) {
	s.Move(x, y)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 3, Clicks: 1})
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 3})
}

func TestContextMenu(t *testing.T) {
	s, _, log := newNW()
	rightClick(s, 500, 500) // outside the window: nothing
	rightClick(s, 50, 120)
	if s.App().popup == nil || !s.Has("Copy") {
		t.Fatal("menu not open")
	}
	s.Key(scEscape)
	if s.App().popup != nil {
		t.Fatal("esc did not close")
	}
	rightClick(s, 50, 120)
	s.Click(250, 250) // outside the menu
	if s.App().popup != nil || len(*log) != 0 {
		t.Fatalf("click outside: %v", *log)
	}
	rightClick(s, 50, 120)
	if err := s.ClickText("Copy"); err != nil {
		t.Fatal(err)
	}
	if len(*log) != 1 || (*log)[0] != "copy" || s.App().popup != nil {
		t.Fatalf("pick: %v", *log)
	}
	rightClick(s, 50, 20) // outside r
	if s.App().popup != nil {
		t.Fatal("opened outside r")
	}
}

func TestSpinTyping(t *testing.T) {
	s, sp, got := newSpinSim()
	s.Click(sp.rect.X+10, sp.rect.Y+5)
	if !sp.editing {
		t.Fatal("click did not edit")
	}
	s.Type("7")
	s.Type(".")
	s.Type("26")
	s.Key(scBackspace)
	s.Key(scReturn)
	if sp.Value != 7.2 || sp.editing || len(*got) != 1 {
		t.Fatalf("commit: %v %v", sp.Value, *got)
	}
	s.Click(sp.rect.X+10, sp.rect.Y+5)
	s.Type("99")
	s.Key(scReturn)
	if sp.Value != 10 {
		t.Fatalf("clamp: %v", sp.Value)
	}
	s.Click(sp.rect.X+10, sp.rect.Y+5)
	s.Type("3")
	s.Key(scEscape)
	if sp.Value != 10 || sp.editing {
		t.Fatalf("esc: %v", sp.Value)
	}
	s.Type("2") // typing starts an edit
	s.Type("-")
	s.Type("x")     // not part of a number: ignored
	s.Key(scReturn) // "-" is ignored as Min is 0: the text is "2"
	if sp.Value != 2 {
		t.Fatalf("filtered text: %v", sp.Value)
	}
	s.Type("a")
	if sp.editing {
		t.Fatal("a letter started an edit")
	}
	s.Type("1.2.")
	s.Type("-3")
	if sp.buf != "1.23" {
		t.Fatalf("buf %q", sp.buf)
	}
	s.Key(scEscape)
	sp.Value = 10
	s.Click(sp.rect.X+10, sp.rect.Y+5)
	s.Type("4")
	s.Click(sp.rect.X+sp.rect.W-5, sp.rect.Y+3) // up arrow: drops the text
	if sp.Value != 10 || sp.editing {
		t.Fatalf("arrow during edit: %v", sp.Value)
	}
}
