package ui

import "testing"

type spinView struct{ sp *Spin }

func (v spinView) Draw(c *Canvas, r Rect) { v.sp.Draw(c, r.X+10, r.Y+10, 100) }
func (v spinView) Event(e Event) bool     { return v.sp.Event(e) }

func newSpinSim() (*Sim, *Spin, *[]float64) {
	var got []float64
	sp := &Spin{Min: 0, Max: 10, Step: 0.5, Decimals: 1, OnChange: func(v float64) { got = append(got, v) }}
	return NewSim(Config{Root: spinView{sp}}, 300, 200), sp, &got
}

func TestSpinArrows(t *testing.T) {
	s, sp, got := newSpinSim()
	x := sp.rect.X + sp.rect.W - 5
	s.Click(x, sp.rect.Y+3)
	s.Click(x, sp.rect.Y+3)
	if sp.Value != 1 {
		t.Fatalf("up twice: %v", sp.Value)
	}
	s.Click(x, sp.rect.Y+sp.rect.H-3)
	if sp.Value != 0.5 || len(*got) != 3 {
		t.Fatalf("down: %v %v", sp.Value, *got)
	}
	s.Click(x, sp.rect.Y+sp.rect.H-3)
	s.Click(x, sp.rect.Y+sp.rect.H-3) // already at Min
	if sp.Value != 0 || len(*got) != 4 {
		t.Fatalf("clamped at min: %v %v", sp.Value, *got)
	}
	if !s.Has("0.0") {
		t.Fatal("value not shown with one decimal")
	}
	s.Click(sp.rect.X+10, sp.rect.Y+5) // the text part does nothing
	if sp.Value != 0 {
		t.Fatalf("text click: %v", sp.Value)
	}
}

func TestSpinWheel(t *testing.T) {
	s, sp, _ := newSpinSim()
	x, y := sp.rect.X+20, sp.rect.Y+5
	s.Move(x, y)
	s.send(Event{Kind: EventWheel, X: x, Y: y, Wheel: 2})
	if sp.Value != 0.5 {
		t.Fatalf("wheel up: %v", sp.Value)
	}
	s.send(Event{Kind: EventWheel, X: x, Y: y, Wheel: -1})
	s.send(Event{Kind: EventWheel, X: x, Y: y, Wheel: -1})
	if sp.Value != 0 {
		t.Fatalf("wheel down: %v", sp.Value)
	}
	s.Move(250, 190)
	s.send(Event{Kind: EventWheel, X: 250, Y: 190, Wheel: 1})
	if sp.Value != 0 {
		t.Fatalf("wheel outside: %v", sp.Value)
	}
}

func TestSpinKeys(t *testing.T) {
	s, sp, _ := newSpinSim()
	s.Key(scUp)
	if sp.Value != 0 {
		t.Fatal("keys work before the box has focus")
	}
	s.Key(scTab)
	s.Key(scUp)
	s.Key(scUp)
	if sp.Value != 1 {
		t.Fatalf("up twice: %v", sp.Value)
	}
	s.Key(scPageUp)
	if sp.Value != 6 {
		t.Fatalf("pgup: %v", sp.Value)
	}
	s.Key(scDown)
	s.Key(scPageDown)
	if sp.Value != 0.5 {
		t.Fatalf("down, pgdn: %v", sp.Value)
	}
	s.Key(scEnd)
	s.Key(scUp)
	if sp.Value != 10 {
		t.Fatalf("end, up: %v", sp.Value)
	}
	s.Key(scHome)
	if sp.Value != 0 {
		t.Fatalf("home: %v", sp.Value)
	}
	s.Key(scEscape)
	s.Key(scUp)
	if sp.Value != 0 {
		t.Fatal("key after Esc moved it")
	}
}

func TestSpinSetAndEdges(t *testing.T) {
	_, sp, got := newSpinSim()
	sp.Set(99)
	sp.Set(10) // same
	if sp.Value != 10 || len(*got) != 1 {
		t.Fatalf("clamp to max: %v %v", sp.Value, *got)
	}
	sp.Set(3.14159)
	if sp.Value != 3.1 {
		t.Fatalf("rounded to decimals: %v", sp.Value)
	}
	sp.Max, sp.Step = 0, 0 // Max below Min; no step means 1
	sp.Set(5)
	if sp.Value != 0 {
		t.Fatalf("max<min: %v", sp.Value)
	}
}

func TestSpinDisabled(t *testing.T) {
	s, sp, got := newSpinSim()
	sp.Disabled = true
	s.Frame()
	s.Click(sp.rect.X+sp.rect.W-5, sp.rect.Y+3)
	s.send(Event{Kind: EventWheel, X: sp.rect.X + 5, Y: sp.rect.Y + 5, Wheel: 1})
	s.Key(scTab)
	s.Key(scEnd)
	if sp.Value != 0 || len(*got) != 0 || len(s.App().stops) != 0 {
		t.Fatalf("disabled spin reacted: %v stops %d", sp.Value, len(s.App().stops))
	}
}
