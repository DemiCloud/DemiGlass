package ui

import "testing"

func TestPopupStepSkipsDisabledAndSeparators(t *testing.T) {
	p := &popup{items: []string{"A", "-", "B", "C"}, off: map[int]bool{2: true}}
	// from "A" (1) down: separator and disabled B are skipped, C (4) is next.
	if got := p.step(1, 1); got != 4 {
		t.Errorf("down from A = %d, want 4", got)
	}
	if got := p.step(4, -1); got != 1 {
		t.Errorf("up from C = %d, want 1", got)
	}
	if got := p.step(4, 1); got != 1 {
		t.Errorf("down from C wraps to %d, want 1", got)
	}
	all := &popup{items: []string{"A"}, off: map[int]bool{0: true}}
	if got := all.step(0, 1); got != 0 {
		t.Errorf("all disabled = %d, want 0", got)
	}
}
