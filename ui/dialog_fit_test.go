package ui

import (
	"strings"
	"testing"
)

// A dialog with long labels must stay inside a small window.
func TestDialogFitsSmallWindow(t *testing.T) {
	const W, H = 320, 240
	sim := NewSim(Config{Title: "t"}, W, H)
	long := strings.Repeat("Translated label ", 4)
	d := &Dialog{
		Title: strings.Repeat("A very long dialog title ", 4),
		Left:  []DialogButton{{Label: long}},
		Right: []DialogButton{{Label: long, Default: true}, {Label: long, Cancel: true}},
	}
	d.Open(sim.App())
	sim.Frame()
	n := 0
	for _, nd := range sim.Nodes() {
		if nd.Role != RoleButton {
			continue
		}
		n++
		if nd.R.X < 0 || nd.R.X+nd.R.W > W {
			t.Errorf("button %q at %v leaves the %d px window", nd.Name, nd.R, W)
		}
	}
	if n < 3 { // the window behind the dialog has a button too
		t.Fatalf("found %d buttons, want at least 3", n)
	}
}
