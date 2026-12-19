package ui

import "testing"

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
