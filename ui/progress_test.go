package ui

import "testing"

type progressView struct{ p *Progress }

func (v progressView) Draw(c *Canvas, r Rect) { v.p.Draw(c, r.X+10, r.Y+10, 200) }
func (v progressView) Event(e Event) bool     { return false }

func TestProgress(t *testing.T) {
	p := &Progress{Value: 0.5, Label: "50%"}
	s := NewSim(Config{Root: progressView{p}}, 300, 200)
	if !s.Has("50%") {
		t.Fatal("label not shown")
	}
	if len(s.App().stops) != 0 {
		t.Fatal("progress took a Tab stop")
	}
	for _, v := range []float64{-1, 0, 1, 2} { // out of range values must not break drawing
		p.Value = v
		s.Frame()
	}
	p.Label = ""
	s.Frame()
	if s.Has("50%") {
		t.Fatal("label still shown")
	}
}
