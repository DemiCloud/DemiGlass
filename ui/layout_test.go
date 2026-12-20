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
