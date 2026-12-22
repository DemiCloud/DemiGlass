package ui

import (
	"testing"
	"time"
)

// A menu with a submenu, driven by what it shows.
func TestSimMenu(t *testing.T) {
	var picked string
	s := NewSim(Config{}, 640, 400)
	s.App().openItems(50, 60, []MenuItem{
		{Label: "Grid"},
		{Label: "Theme", Sub: []MenuItem{
			{Label: "Dark", Do: func() { picked = "Dark" }},
			{Label: "Light", Do: func() { picked = "Light" }},
		}},
	}, nil)
	s.Frame()
	if !s.Has("Theme") || s.Has("Light") {
		t.Fatalf("want Theme but not Light yet; have: %s", s.Dump())
	}
	if err := s.Hover("Theme"); err != nil {
		t.Fatal(err)
	}
	if !s.Has("Light") {
		t.Fatalf("submenu not open; have: %s", s.Dump())
	}
	if err := s.ClickText("Light"); err != nil {
		t.Fatal(err)
	}
	if picked != "Light" {
		t.Errorf("picked %q", picked)
	}
	if err := s.ClickText("Nope"); err == nil {
		t.Error("clicking missing text should fail")
	}
}

func TestSimPNG(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	if err := s.PNG(t.TempDir() + "/f.png"); err != nil {
		t.Fatal(err)
	}
}

func TestSimAdvance(t *testing.T) {
	s := NewSim(Config{}, 100, 100)
	a := s.App()
	t0 := a.now()
	s.Advance(time.Hour)
	if d := a.now().Sub(t0); d < time.Hour || d > time.Hour+time.Minute {
		t.Fatalf("now moved %v, want about 1h", d)
	}
}

func TestSimResizeCloseState(t *testing.T) {
	st := &WindowState{}
	closed := 0
	s := NewSim(Config{State: st, OnClose: func() { closed++ }}, 300, 200)
	s.Resize(400, 250)
	if b := s.Image().Bounds(); b.Dx() != 400 || b.Dy() != 250 {
		t.Fatalf("image %v", b)
	}
	s.Close()
	s.Close()
	if closed != 1 || !s.Closed() || st.Width != 400 || st.Height != 250 {
		t.Fatalf("closed %d state %+v", closed, st)
	}
}
