package ui

import "testing"

type sliderView struct{ sl *Slider }

func (v sliderView) Draw(c *Canvas, r Rect) { v.sl.Draw(c, r.X+10, r.Y+10, 200) }
func (v sliderView) Event(e Event) bool     { return v.sl.Event(e) }

func newSliderSim() (*Sim, *Slider, *[]float64) {
	var got []float64
	sl := &Slider{Min: 0, Max: 100, Step: 5, OnChange: func(v float64) { got = append(got, v) }}
	return NewSim(Config{Root: sliderView{sl}}, 300, 200), sl, &got
}

func TestSliderDrag(t *testing.T) {
	s, sl, got := newSliderSim()
	y := sl.rect.Y + sl.rect.H/2
	s.Move(10+8+92, y)
	s.send(Event{Kind: EventMouseDown, X: 10 + 8 + 92, Y: y, Button: 1, Clicks: 1})
	if sl.Value != 50 {
		t.Fatalf("press in the middle: %v", sl.Value)
	}
	s.Move(10+8+92+37, y+40) // y does not matter while dragging
	if sl.Value != 70 {      // 129/184*100 = 70.1 snaps to 70
		t.Fatalf("drag: %v", sl.Value)
	}
	s.Move(1000, y)
	if sl.Value != 100 {
		t.Fatalf("drag past the end: %v", sl.Value)
	}
	s.send(Event{Kind: EventMouseUp, X: 1000, Y: y, Button: 1})
	s.Move(0, y)
	if sl.Value != 100 || len(*got) != 3 {
		t.Fatalf("moved after release: %v %v", sl.Value, *got)
	}
}

func TestSliderKeys(t *testing.T) {
	s, sl, _ := newSliderSim()
	s.Key(scRight)
	if sl.Value != 0 {
		t.Fatal("keys work before the slider has focus")
	}
	s.Key(scTab)
	s.Key(scRight)
	s.Key(scRight)
	if sl.Value != 10 {
		t.Fatalf("right twice: %v", sl.Value)
	}
	s.Key(scPageUp)
	if sl.Value != 60 {
		t.Fatalf("pgup: %v", sl.Value)
	}
	s.Key(scLeft)
	s.Key(scPageDown)
	if sl.Value != 5 {
		t.Fatalf("left, pgdn: %v", sl.Value)
	}
	s.Key(scEnd)
	s.Key(scRight)
	if sl.Value != 100 {
		t.Fatalf("end, right: %v", sl.Value)
	}
	s.Key(scHome)
	if sl.Value != 0 {
		t.Fatalf("home: %v", sl.Value)
	}
	s.Key(scEscape)
	s.Key(scRight)
	if sl.Value != 0 {
		t.Fatal("key after Esc moved it")
	}
}

func TestSliderNoStep(t *testing.T) {
	s, sl, _ := newSliderSim()
	sl.Step = 0
	s.Key(scTab)
	s.Key(scRight)
	if sl.Value != 1 {
		t.Fatalf("1%% of the range: %v", sl.Value)
	}
}

func TestSliderDisabled(t *testing.T) {
	s, sl, got := newSliderSim()
	sl.Disabled = true
	s.Frame()
	s.Click(100, sl.rect.Y+5)
	s.Key(scTab)
	s.Key(scEnd)
	if sl.Value != 0 || len(*got) != 0 || len(s.App().stops) != 0 {
		t.Fatalf("disabled slider reacted: %v stops %d", sl.Value, len(s.App().stops))
	}
}
