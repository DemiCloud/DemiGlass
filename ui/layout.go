package ui

// Layout helpers split a Rect into child Rects. Sizes are in device pixels
// (use Canvas.Px); the helpers are plain functions, so they cost nothing
// between frames and nest by passing one result into the next.

// Track sizes one band of a layout: a Fixed size, or a Flex share of what is left.
type Track struct {
	fixed int32
	flex  int32
}

// Fixed is a track of exactly n pixels.
func Fixed(n int32) Track { return Track{fixed: n} }

// Flex is a track that takes a share of the space left after the Fixed
// tracks and gaps, in proportion to weight.
func Flex(weight int32) Track { return Track{flex: max(weight, 1)} }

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

// split returns an (offset, size) pair per track along a length.
func split(length, gap int32, tracks []Track) [][2]int32 {
	left := length - gap*int32(max(len(tracks)-1, 0))
	var weight int32
	for _, t := range tracks {
		left -= t.fixed
		weight += t.flex
	}
	left = max(left, 0)
	out := make([][2]int32, len(tracks))
	var pos, used, seen int32
	for i, t := range tracks {
		size := t.fixed
		if t.flex > 0 { // cumulative rounding: shares add up exactly
			seen += t.flex
			size = left*seen/weight - used
			used += size
		}
		out[i] = [2]int32{pos, size}
		pos += size + gap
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
