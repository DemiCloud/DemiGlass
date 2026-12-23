package ui

import (
	"fmt"
	"testing"
)

func newLongComboSim() (*Sim, *Combo) {
	s, cb, _ := newComboSim()
	cb.Items = nil
	for i := 0; i < 60; i++ {
		cb.Items = append(cb.Items, fmt.Sprintf("item%02d", i))
	}
	s.Frame()
	return s, cb
}

func TestDropdownCapsHeightAndScrolls(t *testing.T) {
	s, cb := newLongComboSim()
	s.Click(40, 20)
	p := s.App().popup
	if p == nil || !p.drop {
		t.Fatal("list not open as a drop-down")
	}
	full := int32(len(cb.Items)) * s.App().uy(s.App().metrics().ItemH)
	if p.drawR.H >= full/2 || p.drawR.Y < cb.rect.Y+cb.rect.H {
		t.Fatalf("not capped under the box: %+v of %d", p.drawR, full)
	}
	if !s.Has("item00") || s.Has("item30") {
		t.Fatal("expected only the first rows")
	}
	s.send(Event{Kind: EventWheel, Wheel: -1})
	s.send(Event{Kind: EventWheel, Wheel: -1})
	if p.first != 6 || s.Has("item00") || !s.Has("item06") {
		t.Fatalf("wheel did not scroll: first=%d", p.first)
	}
	for i := 0; i < 30; i++ {
		s.Key(scDown)
	}
	if p.kb != 30 || !s.Has("item29") {
		t.Fatalf("arrow keys left the item out of view: kb=%d first=%d", p.kb, p.first)
	}
}

type lowComboView struct{ cb *Combo }

func (v lowComboView) Draw(c *Canvas, r Rect) { v.cb.Draw(c, r.X+10, r.Y+r.H-50, 160) }
func (v lowComboView) Event(e Event) bool     { return v.cb.Event(e) }

func TestDropdownOpensAboveWhenThatHasMoreRoom(t *testing.T) {
	_, cb0, _ := newComboSim()
	cb := &Combo{Items: cb0.Items, Selected: -1}
	for i := 0; i < 40; i++ {
		cb.Items = append(cb.Items, fmt.Sprintf("more%02d", i))
	}
	s := NewSim(Config{Root: lowComboView{cb}}, 300, 400)
	s.Frame()
	s.Click(40, cb.rect.Y+5)
	p := s.App().popup
	if p == nil || !p.drop {
		t.Fatal("list not open")
	}
	if p.drawR.Y+p.drawR.H > cb.rect.Y {
		t.Fatalf("list covers the box: %+v box %+v", p.drawR, cb.rect)
	}
	if p.drawR.Y < 0 {
		t.Fatalf("list leaves the window: %+v", p.drawR)
	}
}
