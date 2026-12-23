package ui

import (
	"slices"
	"testing"
)

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		name   string
		length int32
		gap    int32
		tracks []Track
		want   []int32
	}{
		{"fixed and flex", 100, 0, []Track{Fixed(30), Flex(1)}, []int32{30, 70}},
		{"gap", 100, 10, []Track{Fixed(20), Flex(1), Flex(1)}, []int32{20, 30, 30}},
		{"weights round exactly", 10, 0, []Track{Flex(1), Flex(1), Flex(1)}, []int32{3, 3, 4}},
		{"pref fits", 100, 0, []Track{Pref(40), Flex(1)}, []int32{40, 60}},
		{"pref shrinks to min", 50, 0, []Track{Pref(80).Min(30), Flex(1)}, []int32{50, 0}},
		{"pref stops at min", 20, 0, []Track{Pref(80).Min(30), Flex(1)}, []int32{30, 0}},
		{"fixed never shrinks", 20, 0, []Track{Fixed(50), Pref(40).Min(10)}, []int32{50, 10}},
		{"shortfall shared by slack", 60, 0, []Track{Pref(40).Min(20), Pref(40).Min(30)}, []int32{27, 33}},
		{"flex min is a floor under the share", 100, 0, []Track{Flex(1).Min(70), Flex(1)}, []int32{85, 15}},
		{"flex max passes the rest on", 100, 0, []Track{Flex(1).Max(20), Flex(1)}, []int32{20, 80}},
		{"all capped leaves space", 100, 0, []Track{Flex(1).Max(10), Flex(1).Max(20)}, []int32{10, 20}},
		{"pref max", 100, 0, []Track{Pref(80).Max(30), Flex(1)}, []int32{30, 70}},
		{"content", 100, 0, []Track{Content(Span{Min: 10, Pref: 40, Max: 60}), Flex(1)}, []int32{40, 60}},
		{"no space", 0, 5, []Track{Flex(1), Flex(1)}, []int32{0, 0}},
	} {
		got := split(c.length, c.gap, c.tracks)
		sizes := make([]int32, len(got))
		var end int32
		for i, g := range got {
			sizes[i] = g[1]
			if g[0] < end {
				t.Errorf("%s: track %d starts at %d, inside the one before (ends %d)", c.name, i, g[0], end)
			}
			end = g[0] + g[1] + c.gap
		}
		if !slices.Equal(sizes, c.want) {
			t.Errorf("%s: sizes %v, want %v", c.name, sizes, c.want)
		}
	}
}

func TestAcross(t *testing.T) {
	got := Across(Rect{X: 5, Y: 7, W: 100, H: 40}, 10, Fixed(20), Flex(1), Flex(1))
	want := []Rect{
		{X: 5, Y: 7, W: 20, H: 40},
		{X: 35, Y: 7, W: 30, H: 40},
		{X: 75, Y: 7, W: 30, H: 40},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Across = %v, want %v", got, want)
	}
	if n := len(Across(Rect{W: 10, H: 10}, 3)); n != 0 {
		t.Errorf("Across with no tracks gave %d rects", n)
	}
}

func TestDown(t *testing.T) {
	got := Down(Rect{X: 5, Y: 7, W: 40, H: 100}, 10, Fixed(20), Flex(1), Flex(1))
	want := []Rect{
		{X: 5, Y: 7, W: 40, H: 20},
		{X: 5, Y: 37, W: 40, H: 30},
		{X: 5, Y: 77, W: 40, H: 30},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Down = %v, want %v", got, want)
	}
}

func TestGrid(t *testing.T) {
	got := Grid(Rect{X: 10, Y: 20, W: 50, H: 25}, 2, 2, 5)
	want := []Rect{
		{X: 10, Y: 20, W: 22, H: 10}, {X: 37, Y: 20, W: 23, H: 10},
		{X: 10, Y: 35, W: 22, H: 10}, {X: 37, Y: 35, W: 23, H: 10},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Grid = %v, want %v", got, want)
	}
	if n := len(Grid(Rect{W: 10, H: 10}, 0, 3, 0)); n != 0 {
		t.Errorf("Grid with 0 cols gave %d cells", n)
	}
}

func TestInset(t *testing.T) {
	if got, want := (Rect{X: 10, Y: 20, W: 100, H: 50}).Inset(8), (Rect{X: 18, Y: 28, W: 84, H: 34}); got != want {
		t.Errorf("Inset = %v, want %v", got, want)
	}
	if got := (Rect{W: 10, H: 6}).Inset(8); got.W != 0 || got.H != 0 {
		t.Errorf("Inset past the size = %v, want zero W and H", got)
	}
}

func TestStack(t *testing.T) {
	s := NewStack(Rect{X: 4, Y: 6, W: 80, H: 100}, 5)
	var gx, gy, gw int32
	s.Put(func(x, y, w int32) int32 { gx, gy, gw = x, y, w; return 20 })
	if gx != 4 || gy != 6 || gw != 80 {
		t.Errorf("Put called with %d,%d,%d, want 4,6,80", gx, gy, gw)
	}
	if r, want := s.Rest(), (Rect{X: 4, Y: 31, W: 80, H: 75}); r != want {
		t.Errorf("Rest after Put = %v, want %v", r, want)
	}
	s.Skip(10)
	if r, want := s.Rest(), (Rect{X: 4, Y: 46, W: 80, H: 60}); r != want {
		t.Errorf("Rest after Skip = %v, want %v", r, want)
	}
	s.Skip(500)
	if r := s.Rest(); r.H != 0 {
		t.Errorf("Rest height after overrun = %d, want 0", r.H)
	}
}
