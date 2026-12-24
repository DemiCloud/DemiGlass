package ui

import "testing"

// TestDisplaySizeNoPanic: whatever the host has, it answers sensibly.
func TestDisplaySizeNoPanic(t *testing.T) {
	w, h, ok := DisplaySize()
	if ok && (w <= 0 || h <= 0) {
		t.Fatalf("ok with size %d x %d", w, h)
	}
}
