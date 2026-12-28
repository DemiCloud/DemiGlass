package ui

import "testing"

func TestSimClipboard(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 100, 100)
	defer s.Close()
	a := s.App()

	a.SetClipboard("token")
	if a.Clipboard() != "token" {
		t.Fatalf("clipboard %q", a.Clipboard())
	}
	a.SetClipboard("")
	if a.Clipboard() != "" {
		t.Fatalf("not cleared: %q", a.Clipboard())
	}
	a.SetClipboardSecret("hunter2") // no secret hint under Sim: a plain copy
	if a.Clipboard() != "hunter2" {
		t.Fatalf("secret copy: %q", a.Clipboard())
	}
	clipboard("") // copying an empty selection leaves the clipboard alone
	if a.Clipboard() != "hunter2" {
		t.Fatalf("empty copy wiped the clipboard: %q", a.Clipboard())
	}
	a.SetClipboard("")
}
