package ui

import "testing"

type barView struct {
	b       *StatusBar
	clicked *int
}

func (v barView) Draw(c *Canvas, r Rect) {
	h := v.b.Height(c)
	v.b.Sections = []StatusSection{
		{Text: "left"},
		{Text: "mid", Width: 100, Align: AlignCenter},
		{Text: "right", Width: 100, Align: AlignRight, OnClick: func() { *v.clicked++ }},
	}
	v.b.Draw(c, Rect{r.X, r.Y + r.H - h, r.W, h})
}
func (v barView) Event(e Event) bool { return false }

func TestStatusBar(t *testing.T) {
	n := 0
	s := NewSim(Config{Root: barView{&StatusBar{}, &n}}, 400, 200)
	for _, w := range []string{"left", "mid", "right"} {
		if !s.Has(w) {
			t.Fatalf("%q not drawn", w)
		}
	}
	r, _ := s.Find("right")
	if r.Rect.X < 300 {
		t.Fatalf("right section not at the right: %v", r.Rect)
	}
	s.Click(r.Rect.X+2, r.Rect.Y+2)
	if n != 1 {
		t.Fatalf("click ran %d times", n)
	}
	s.App().say("oops", true)
	s.Frame()
	if !s.Has("oops") || s.Has("left") {
		t.Fatal("a message should replace the first section")
	}
}
