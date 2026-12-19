package main

import "testing"

func TestShellExpanderHitsItsText(t *testing.T) {
	s, sim := realShell(0)
	r := rowOf(sim, "▸ Details")
	if r < 0 {
		t.Fatalf("no expander:\n%s", sim.Grid())
	}
	c := colOf(sim, r, "Details")
	sim.Click(c+2, r-1) // the row above the text is not the header
	sim.Click(c+2, r+1) // nor the one below
	if s.exp.Open {
		t.Fatal("a click beside the expander's text opened it")
	}
	sim.Click(c+2, r)
	if !s.exp.Open || rowOf(sim, "Hidden until expanded") < 0 {
		t.Errorf("a click on the text did not open it:\n%s", sim.Grid())
	}
	if rowOf(sim, "▾ Details") != r {
		t.Errorf("open arrow moved off row %d:\n%s", r, sim.Grid())
	}
}
