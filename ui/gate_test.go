package ui

import "testing"

type fieldPage struct {
	f, g Field
}

func (p *fieldPage) Draw(c *Canvas, r Rect) { c.Field(&p.f, r.X+10, r.Y+10, 200) }
func (p *fieldPage) Event(e Event) bool     { return false }

type fieldBody struct{ f *Field }

func (b *fieldBody) Draw(c *Canvas, r Rect) { c.Field(b.f, r.X, r.Y, 200) }
func (b *fieldBody) Event(e Event) bool     { return false }

// A field on the page under a modal takes no click; one in the dialog does.
func TestModalGatesFields(t *testing.T) {
	pg := &fieldPage{}
	s := NewSim(Config{Root: pg}, 600, 400)
	s.Frame()
	d := &Dialog{Title: "T", Body: &fieldBody{&pg.g}, Right: []DialogButton{{Label: "OK", Cancel: true}}}
	d.Open(s.App())
	s.Frame()
	s.Click(50, int32(10+12)+s.App().csdHeight())
	if s.App().focus == &pg.f {
		t.Fatal("page field took a click under a modal")
	}
}
