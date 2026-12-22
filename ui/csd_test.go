package ui

import "testing"

type probeView struct{ r Rect }

func (p *probeView) Draw(c *Canvas, r Rect) { p.r = r }
func (p *probeView) Event(Event) bool       { return false }

func TestClientChrome(t *testing.T) {
	pv := &probeView{}
	s := NewSim(Config{Title: "Example", Root: pv}, 400, 300)
	a := s.App()
	if pv.r.Y != 0 || a.chromeHit(10, 5) != HitNormal {
		t.Fatalf("no chrome expected: %v", pv.r)
	}
	a.csd.on = true
	s.Frame()
	h := a.csd.h
	if h <= 0 || pv.r.Y != h || pv.r.H != 300-h {
		t.Fatalf("content = %v, bar %d", pv.r, h)
	}
	if !s.Has("Example") {
		t.Error("title not drawn")
	}
	if a.chromeHit(20, 5) != HitDrag {
		t.Error("bar space does not drag")
	}
	if a.chromeHit(398, 5) != HitNormal {
		t.Error("buttons drag")
	}
	if a.chromeHit(20, h+5) != HitNormal {
		t.Error("content drags")
	}
}
