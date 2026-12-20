package ui

// Layout helpers split a Rect into child Rects. Sizes are in device pixels
// (use Canvas.Px); the helpers are plain functions, so they cost nothing
// between frames and nest by passing one result into the next.

// Span is what a widget needs along one axis, in device pixels. Widgets only
// report it; the layout functions below are the one place that negotiates it
// against the space on offer.
type Span struct {
	Min  int32 // the least it is usable at
	Pref int32 // what it wants when there is room
	Max  int32 // the most it will take; 0 is no limit
}

// Track sizes one band of a layout: Fixed, content-sized (Pref or Content),
// or a Flex share of what is left. Min and Max bound the last two.
type Track struct {
	fixed int32
	flex  int32
	pref  int32
	conte bool // sized by pref, and may shrink to min when short of room
	min   int32
	max   int32 // 0 is no limit
}

// Fixed is a track of exactly n pixels. It never shrinks, even when the
// space runs out.
func Fixed(n int32) Track { return Track{fixed: n} }

// Flex is a track that takes a share of the space left after the Fixed and
// content tracks and gaps, in proportion to weight.
func Flex(weight int32) Track { return Track{flex: max(weight, 1)} }

// Pref is a track that wants n pixels and gives up space, down to its Min
// (0 unless set), when the others need it.
func Pref(n int32) Track { return Track{conte: true, pref: n} }

// Content is a Pref track sized from what a widget reports.
func Content(s Span) Track { return Track{conte: true, pref: s.Pref, min: s.Min, max: s.Max} }

// Min sets the least a Pref or Flex track gets. A Flex track's minimum is
// claimed before any space is shared.
func (t Track) Min(n int32) Track { t.min = n; return t }

// Max caps a Pref or Flex track; the space it leaves goes to the others.
func (t Track) Max(n int32) Track { t.max = n; return t }

// Across splits r left to right into one Rect per track, with gap pixels between.
func Across(r Rect, gap int32, tracks ...Track) []Rect {
	out := split(r.W, gap, tracks)
	res := make([]Rect, len(out))
	for i, s := range out {
		res[i] = Rect{X: r.X + s[0], Y: r.Y, W: s[1], H: r.H}
	}
	return res
}

// Down splits r top to bottom into one Rect per track, with gap pixels between.
func Down(r Rect, gap int32, tracks ...Track) []Rect {
	out := split(r.H, gap, tracks)
	res := make([]Rect, len(out))
	for i, s := range out {
		res[i] = Rect{X: r.X, Y: r.Y + s[0], W: r.W, H: s[1]}
	}
	return res
}

// Grid splits r into cols x rows equal cells, row by row, with gap pixels between.
func Grid(r Rect, cols, rows int, gap int32) []Rect {
	cs, rs := make([]Track, cols), make([]Track, rows)
	for i := range cs {
		cs[i] = Flex(1)
	}
	for i := range rs {
		rs[i] = Flex(1)
	}
	var out []Rect
	for _, row := range Down(r, gap, rs...) {
		out = append(out, Across(row, gap, cs...)...)
	}
	return out
}

// Inset shrinks r by n pixels on every side.
func (r Rect) Inset(n int32) Rect {
	return Rect{X: r.X + n, Y: r.Y + n, W: max(r.W-2*n, 0), H: max(r.H-2*n, 0)}
}

// split returns an (offset, size) pair per track along a length. This is the
// single place layout constraints are resolved:
//  1. Fixed tracks take their size; Pref tracks their preferred size (within
//     Min and Max); Flex tracks their Min.
//  2. If that is more than the space, the Pref tracks shrink toward their Min,
//     in proportion to how much each can give. Fixed tracks never shrink.
//  3. Otherwise the space left is shared among the Flex tracks by weight, a
//     track that reaches its Max keeping that and passing the rest on.
func split(length, gap int32, tracks []Track) [][2]int32 {
	avail := max(length-gap*int32(max(len(tracks)-1, 0)), 0)
	size := make([]int32, len(tracks))
	var base, give int32
	for i, t := range tracks {
		switch {
		case t.flex > 0:
			size[i] = t.min
			if t.max > 0 {
				size[i] = min(size[i], t.max)
			}
		case t.conte:
			size[i] = max(t.pref, t.min)
			if t.max > 0 {
				size[i] = min(size[i], t.max)
			}
			give += size[i] - min(t.min, size[i])
		default:
			size[i] = t.fixed
		}
		base += size[i]
	}
	if base > avail {
		short, seen, used := base-avail, int32(0), int32(0)
		total := min(short, give)
		for i, t := range tracks {
			if t.flex == 0 && t.conte {
				seen += size[i] - min(t.min, size[i])
				cut := total*seen/max(give, 1) - used
				used += cut
				size[i] -= cut
			}
		}
	} else {
		free := avail - base
		open := make([]bool, len(tracks))
		for i, t := range tracks {
			open[i] = t.flex > 0
		}
		for free > 0 {
			var weight int32
			for i, t := range tracks {
				if open[i] {
					weight += t.flex
				}
			}
			if weight == 0 {
				break
			}
			capped := false
			for i, t := range tracks {
				if open[i] && t.max > 0 && size[i]+free*t.flex/weight > t.max {
					free -= t.max - size[i]
					size[i], open[i], capped = t.max, false, true
					break // the shares changed: start over
				}
			}
			if capped {
				continue
			}
			var seen, used int32
			for i, t := range tracks {
				if open[i] { // cumulative rounding: shares add up exactly
					seen += t.flex
					add := free*seen/weight - used
					used += add
					size[i] += add
				}
			}
			break
		}
	}
	out := make([][2]int32, len(tracks))
	var pos int32
	for i := range tracks {
		out[i] = [2]int32{pos, size[i]}
		pos += size[i] + gap
	}
	return out
}

// Stack places widgets one under another. Widgets that take x, y, w and
// return their height go through Put, which advances by that height plus
// the gap, so each row is sized by its content.
type Stack struct {
	X, Y, W, H int32 // current top, width, and height left
	Gap        int32
}

// NewStack starts a stack at the top of r.
func NewStack(r Rect, gap int32) *Stack {
	return &Stack{X: r.X, Y: r.Y, W: r.W, H: r.H, Gap: gap}
}

// Put calls draw at the current position and moves down by the height it returns.
func (s *Stack) Put(draw func(x, y, w int32) int32) { s.Skip(draw(s.X, s.Y, s.W)) }

// Skip moves down by h pixels plus the gap.
func (s *Stack) Skip(h int32) {
	s.Y += h + s.Gap
	s.H = max(s.H-h-s.Gap, 0)
}

// Rest is the space left below the stack.
func (s *Stack) Rest() Rect { return Rect{X: s.X, Y: s.Y, W: s.W, H: s.H} }
