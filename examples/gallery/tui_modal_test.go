package main

import (
	"testing"

	"github.com/DemiCloud/DemiGlass/ui"
)

// A toast is one row per line, and a dialog keeps rows between its title and
// its buttons, and Enter presses the default button.
func TestGalleryToastAndDialogRows(t *testing.T) {
	_, sim := realGallery(0)
	sim.App().Toast("Saved")
	sim.Frame()
	tr := rowOf(sim, "Saved")
	if tr < 0 || tr >= rowOf(sim, "Ctrl+Tab") {
		t.Errorf("toast not above the status bar:\n%s", sim.Grid())
	}
	d := &ui.Dialog{Title: "About", BodySize: ui.Size{W: 280, H: 60},
		Right: []ui.DialogButton{{Label: "OK", Default: true}}}
	d.Open(sim.App())
	sim.Frame()
	title, ok := rowOf(sim, "About"), rowOf(sim, "OK")
	if title < 0 || ok < 0 || ok-title < 4 {
		t.Errorf("dialog title row %d, button row %d:\n%s", title, ok, sim.Grid())
	}
	sim.Key(ui.KeyReturn)
	if rowOf(sim, "About") >= 0 {
		t.Errorf("Enter did not press the default button:\n%s", sim.Grid())
	}
}
