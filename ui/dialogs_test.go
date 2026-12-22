package ui

import "testing"

func TestAlertConfirmAbout(t *testing.T) {
	s := NewSim(Config{}, 640, 400)
	a := s.App()
	a.Alert("Heads up", "Something happened that the user should know about.")
	s.Frame()
	if !s.Has("Heads up") || !s.Has("OK") {
		t.Fatalf("alert not shown:\n%s", s.Dump())
	}
	s.Key(scReturn)
	if s.Has("Heads up") {
		t.Fatal("Enter did not close the alert")
	}

	n := 0
	a.Confirm("Delete?", "This cannot be undone.", func() { n++ })
	s.Frame()
	if err := s.ClickText("Cancel"); err != nil || n != 0 || s.Has("Delete?") {
		t.Fatalf("cancel: err %v n %d", err, n)
	}
	a.Confirm("Delete?", "This cannot be undone.", func() { n++ })
	s.Frame()
	s.Key(scReturn)
	if n != 1 || s.Has("Delete?") {
		t.Fatalf("Enter on Confirm: n %d", n)
	}
	a.ConfirmDanger("Delete?", "Really.", func() { n++ })
	s.Frame()
	s.Key(scReturn)
	if n != 1 || s.Has("Delete?") {
		t.Fatalf("Enter on ConfirmDanger confirmed or stayed open: n %d", n)
	}
	a.ConfirmDanger("Delete?", "Really.", func() { n++ })
	s.Frame()
	if err := s.ClickText("OK"); err != nil || n != 2 {
		t.Fatalf("danger OK: err %v n %d", err, n)
	}

	a.About(AboutInfo{Name: "Demo", Version: "v1.2.3", Description: "A demo app.", URL: "https://example.com"})
	s.Frame()
	for _, w := range []string{"About Demo", "v1.2.3", "A demo app.", "https://example.com", "Close"} {
		if !s.Has(w) {
			t.Errorf("about lacks %q:\n%s", w, s.Dump())
		}
	}
	s.Key(scEscape)
	if s.Has("About Demo") {
		t.Fatal("Esc did not close About")
	}
}
