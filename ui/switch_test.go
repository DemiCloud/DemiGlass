package ui

import "testing"

type switchView struct{ sw *Switch }

func (v switchView) Draw(c *Canvas, r Rect) { v.sw.Draw(c, r.X+10, r.Y+10) }
func (v switchView) Event(e Event) bool     { return v.sw.Event(e) }

func newSwitchSim() (*Sim, *Switch, *[]bool) {
	var got []bool
	sw := &Switch{Label: "Wi-Fi", OnChange: func(on bool) { got = append(got, on) }}
	return NewSim(Config{Root: switchView{sw}}, 300, 200), sw, &got
}

func TestSwitchClick(t *testing.T) {
	s, sw, got := newSwitchSim()
	s.Click(sw.rect.X+10, sw.rect.Y+5)
	if !sw.On {
		t.Fatal("track click did not turn it on")
	}
	if err := s.ClickText("Wi-Fi"); err != nil || sw.On {
		t.Fatalf("label click: %v on %v", err, sw.On)
	}
	if len(*got) != 2 || (*got)[0] != true || (*got)[1] != false {
		t.Fatalf("changes %v", *got)
	}
	s.Click(sw.rect.X+sw.rect.W+20, sw.rect.Y+5)
	if sw.On || len(*got) != 2 {
		t.Fatal("click beside it toggled")
	}
}

func TestSwitchKeys(t *testing.T) {
	s, sw, _ := newSwitchSim()
	s.Key(scSpace)
	if sw.On {
		t.Fatal("space works before the switch has focus")
	}
	s.Key(scTab)
	s.Key(scSpace)
	if !sw.On {
		t.Fatal("space")
	}
	s.Key(scReturn)
	if sw.On {
		t.Fatal("enter")
	}
	s.Key(scEscape)
	s.Key(scSpace)
	if sw.On {
		t.Fatal("key after Esc toggled it")
	}
}

func TestSwitchDisabled(t *testing.T) {
	s, sw, got := newSwitchSim()
	sw.Disabled = true
	s.Frame()
	s.Click(sw.rect.X+10, sw.rect.Y+5)
	s.Key(scTab)
	s.Key(scSpace)
	if sw.On || len(*got) != 0 || len(s.App().stops) != 0 {
		t.Fatalf("disabled switch reacted: %v stops %d", sw.On, len(s.App().stops))
	}
}

func TestSwitchNoLabelAndSet(t *testing.T) {
	_, sw, got := newSwitchSim()
	sw.Label = ""
	sw.Set(true)
	sw.Set(true)
	if len(*got) != 1 || !sw.On {
		t.Fatalf("set: %v", *got)
	}
}
