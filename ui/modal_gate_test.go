package ui

import "testing"

type gateView struct {
	f  *Field
	ta *TextArea
}

func (g *gateView) Draw(c *Canvas, r Rect) {
	c.Field(g.f, r.X+10, r.Y+10, 200)
	c.TextArea(g.ta, Rect{r.X + 10, r.Y + 50, 200, 60}, c.Focused(g.ta))
}
func (g *gateView) Event(Event) bool { return false }

func TestModalInputsGate(t *testing.T) {
	s, v := newFocusSim()
	page := v.f
	a := s.App()
	a.Focus(page)
	if a.focus != page {
		t.Fatal("page field should focus")
	}
	mv := &gateView{f: &Field{}, ta: NewTextArea("")}
	a.PushModal(mv)
	s.Frame()
	if a.focus != nil {
		t.Fatal("opening a modal drops the page focus")
	}
	a.Focus(page)
	s.Frame()
	s.Type("x")
	if page.Text != "" || a.focus != nil {
		t.Fatalf("page field under a modal took focus or text: %q", page.Text)
	}
	a.Focus(mv.f)
	s.Frame()
	s.Type("y")
	if mv.f.Text != "y" {
		t.Fatalf("modal field: %q", mv.f.Text)
	}
	a.Focus(mv.ta)
	s.Frame()
	s.Type("z")
	if mv.ta.text() != "z" {
		t.Fatalf("modal text area: %q", mv.ta.text())
	}
	a.PopModal()
	s.Frame()
	a.Focus(page)
	s.Frame()
	s.Type("p")
	if page.Text != "p" {
		t.Fatalf("page field after close: %q", page.Text)
	}
}
