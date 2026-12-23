package ui

import "testing"

type topPage struct{ hits *int }

func (p *topPage) Draw(c *Canvas, r Rect) {
	c.OnTop(func(c *Canvas) {
		b := Rect{r.X, r.Y, 60, 24}
		c.Fill(b, RGBA{200, 0, 0, 255})
		c.Text("Top", b.X+4, b.Y+4, 13, false, RGBA{255, 255, 255, 255})
		c.OnClick(b, func(bool) { *p.hits++ })
	})
}
func (p *topPage) Event(e Event) bool { return false }

func TestDialogOnCloseAndChain(t *testing.T) {
	s := NewSim(Config{Root: &menuHost{}}, 600, 400)
	a := s.App()
	closed, second := 0, false
	var next *Dialog
	next = &Dialog{Title: "Second", Right: []DialogButton{{Label: "Fine", Cancel: true}}}
	first := &Dialog{Title: "First", OnClose: func() { closed++ }, Center: true, Right: []DialogButton{
		{Label: "Next", Default: true, Do: func() { next.Open(a); second = true }},
	}}
	if a.ModalOpen() {
		t.Fatal("ModalOpen before any dialog")
	}
	first.Open(a)
	s.Frame()
	if !a.ModalOpen() {
		t.Fatal("ModalOpen false with a dialog open")
	}
	if err := s.ClickText("Next"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if closed != 1 || !second || len(a.modals) != 1 || a.modals[0].view != View(next) {
		t.Fatalf("closed %d second %v modals %d: Do must run after the close", closed, second, len(a.modals))
	}
}

func TestOnTopStaysClickableUnderModal(t *testing.T) {
	n := 0
	s := NewSim(Config{Root: &topPage{&n}}, 600, 400)
	s.Frame()
	(&Dialog{Title: "D", Right: []DialogButton{{Label: "OK", Cancel: true}}}).Open(s.App())
	s.Frame()
	if !s.Has("Top") {
		t.Fatal("OnTop text not drawn under a modal")
	}
	s.Click(10, 10)
	if n != 1 {
		t.Fatalf("OnTop click count %d, want 1", n)
	}
}

type selPage struct{}

func (selPage) Draw(c *Canvas, r Rect) {
	c.SelectableLine("log", 0, "hidden")
	c.SelectableMono("log", 1, "shown", r.X+4, r.Y+4, RGBA{255, 255, 255, 255})
}
func (selPage) Event(e Event) bool { return false }

func TestSelectableMonoAndLine(t *testing.T) {
	s := NewSim(Config{Root: selPage{}}, 300, 200)
	s.Frame()
	got := s.App().selText["log"]
	if len(got) != 2 || got[0] != "hidden" || got[1] != "shown" {
		t.Fatalf("region lines = %q", got)
	}
}
