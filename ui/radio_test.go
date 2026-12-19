package ui

import "testing"

type radioView struct{ r *Radio }

func (v radioView) Draw(c *Canvas, r Rect) { v.r.Draw(c, r.X+10, r.Y+10, 200) }
func (v radioView) Event(e Event) bool     { return v.r.Event(e) }

func newRadioSim() (*Sim, *Radio, *[]int) {
	var got []int
	r := &Radio{Items: []string{"One", "Two", "Three"}, Selected: -1, OnChange: func(i int) { got = append(got, i) }}
	return NewSim(Config{Root: radioView{r}}, 300, 200), r, &got
}

func TestRadioClick(t *testing.T) {
	s, r, got := newRadioSim()
	s.ClickText("Two")
	if r.Selected != 1 || len(*got) != 1 || (*got)[0] != 1 {
		t.Fatalf("selected %d, changes %v", r.Selected, *got)
	}
	s.ClickText("Two")
	if len(*got) != 1 {
		t.Fatalf("clicking the chosen item again reported %v", *got)
	}
	s.ClickText("Three")
	if r.Selected != 2 {
		t.Fatalf("selected %d", r.Selected)
	}
}

func TestRadioKeys(t *testing.T) {
	s, r, _ := newRadioSim()
	s.Key(scDown)
	if r.Selected != -1 {
		t.Fatal("keys work before the group has focus")
	}
	s.ClickText("One")
	s.Key(scDown)
	s.Key(scRight)
	if r.Selected != 2 {
		t.Fatalf("down, right: %d", r.Selected)
	}
	s.Key(scDown)
	if r.Selected != 2 {
		t.Fatalf("wrapped past the end: %d", r.Selected)
	}
	s.Key(scUp)
	s.Key(scLeft)
	s.Key(scUp)
	if r.Selected != 0 {
		t.Fatalf("up, left, up: %d", r.Selected)
	}
}

func TestTabReachesRadio(t *testing.T) {
	s, r, _ := newRadioSim()
	if len(s.App().stops) != 1 {
		t.Fatalf("stops %d, want one for the group", len(s.App().stops))
	}
	s.Key(scTab)
	s.Key(scDown)
	if r.Selected != 0 {
		t.Fatalf("Down after Tab: %d", r.Selected)
	}
	s.Key(scEscape)
	s.Key(scDown)
	if r.Selected != 0 {
		t.Fatalf("Down after Esc changed it: %d", r.Selected)
	}
}

func TestRadioDisabled(t *testing.T) {
	s, r, got := newRadioSim()
	r.Disabled = true
	s.Frame()
	s.ClickText("Two")
	s.Key(scTab)
	s.Key(scDown)
	if r.Selected != -1 || len(*got) != 0 || len(s.App().stops) != 0 {
		t.Fatalf("disabled group reacted: %d %v stops %d", r.Selected, *got, len(s.App().stops))
	}
}

func TestRadioEmpty(t *testing.T) {
	r := &Radio{Selected: -1}
	s := NewSim(Config{Root: radioView{r}}, 300, 200)
	s.Click(20, 20)
	s.Key(scTab)
	s.Key(scDown)
	if r.Selected != -1 {
		t.Fatal("empty group chose something")
	}
}
