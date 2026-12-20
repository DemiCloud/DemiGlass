package ui

import "testing"

func TestReachable(t *testing.T) {
	one := []Rect{{0, 0, 1920, 1080}}
	two := []Rect{{0, 0, 1920, 1080}, {1920, 0, 1280, 1024}}
	// An L: a wide monitor with a narrower one below its left end. The
	// bounding box would also cover the empty corner at the lower right.
	ell := []Rect{{0, 0, 1920, 1080}, {0, 1080, 1280, 1024}}
	for _, c := range []struct {
		name    string
		p       Point
		screens []Rect
		want    bool
	}{
		{"inside", Point{100, 100}, one, true},
		{"half off the right edge", Point{1500, 100}, one, true}, // the title's middle is still on screen
		{"off the right edge", Point{2500, 100}, one, false},
		{"second monitor gone", Point{2200, 100}, one, false},
		{"second monitor present", Point{2200, 100}, two, true},
		{"above the screen", Point{100, -400}, one, false},
		{"below the screen", Point{100, 1070}, one, false},
		{"title just on screen", Point{100, -16}, one, true},
		{"empty corner of an L layout", Point{1600, 1300}, ell, false},
		{"L layout's lower monitor", Point{400, 1300}, ell, true},
		{"no screens", Point{0, 0}, nil, false},
	} {
		if got := reachable(c.p, 640, c.screens); got != c.want {
			t.Errorf("%s: reachable(%v) = %v, want %v", c.name, c.p, got, c.want)
		}
	}
}
