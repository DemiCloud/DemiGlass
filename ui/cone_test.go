package ui

import "testing"

func TestHeading(t *testing.T) {
	// A parent at x 0..200; its submenu to the right, y 0..90, from x 198.
	p := &popup{drawR: Rect{0, 0, 200, 90}, anchor: [2]int32{100, 15}}
	p.child = &popup{drawR: Rect{198, 0, 150, 90}}
	if !p.heading(150, 45) {
		t.Error("diagonal move toward the submenu should be held")
	}
	if p.heading(100, 300) {
		t.Error("a move far down and away should not be held")
	}
	if p.heading(20, 60) {
		t.Error("a move back left should not be held")
	}
	// Submenu opened leftward (near the right screen edge).
	q := &popup{drawR: Rect{400, 0, 200, 90}, anchor: [2]int32{500, 15}}
	q.child = &popup{drawR: Rect{252, 0, 150, 90}}
	if !q.heading(450, 45) {
		t.Error("leftward: diagonal move toward the submenu should be held")
	}
	if q.heading(580, 60) {
		t.Error("leftward: a move away from the submenu should not be held")
	}
}
