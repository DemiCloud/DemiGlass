package ui

import (
	"strings"
	"unicode"
	"unicode/utf16"
)

// textUnit is how much text a screen reader asks for around an offset.
type textUnit int

const (
	unitChar textUnit = iota
	unitWord
	unitLine
	unitAll
)

// textAround is the unit of r at rune offset at, and where it starts and
// ends. A word runs to the start of the next one and a line includes its
// break, so that the units cover the text. Past the end there is nothing,
// except that the caret there is still in the last line.
func textAround(r []rune, at int, unit textUnit) (s string, from, to int) {
	at = max(0, min(at, len(r)))
	if unit == unitAll {
		return string(r), 0, len(r)
	}
	starts := func(i int) bool {
		switch {
		case i <= 0:
			return true
		case unit == unitChar:
			return true
		case r[i-1] == '\n':
			return true
		case unit == unitWord:
			return unicode.IsSpace(r[i-1]) && !unicode.IsSpace(r[i])
		}
		return false
	}
	from = at
	if at == len(r) {
		if unit != unitLine {
			return "", at, at
		}
		for from > 0 && r[from-1] != '\n' {
			from--
		}
		return string(r[from:]), from, at
	}
	for !starts(from) {
		from--
	}
	for to = at + 1; to < len(r) && !starts(to); to++ {
	}
	return string(r[from:to]), from, to
}

// selectedText is the runes of s from from to to.
func selectedText(s string, from, to int) string {
	r := []rune(s)
	from = max(0, min(from, len(r)))
	return string(r[from:max(from, min(to, len(r)))])
}

// utf16Span is the rune range from..to of s as a position and length in
// UTF-16 units, which is how macOS counts text.
func utf16Span(s string, from, to int) (loc, n int) {
	loc = len(utf16.Encode([]rune(selectedText(s, 0, from))))
	return loc, len(utf16.Encode([]rune(selectedText(s, from, to))))
}

// lineOf is the zero-based line of rune offset at.
func lineOf(s string, at int) int {
	return strings.Count(selectedText(s, 0, at), "\n")
}

// A text range is a pair of rune offsets. These move ranges the way UI
// Automation describes it.

// stepText moves at by up to count unit boundaries, and reports how many it
// passed. The end of the text is the last boundary.
func stepText(r []rune, at int, unit textUnit, count int) (int, int) {
	moved := 0
	for ; moved < count && at < len(r); moved++ {
		_, _, to := textAround(r, at, unit)
		at = max(to, at+1)
	}
	for ; moved > count && at > 0; moved-- {
		_, from, _ := textAround(r, at-1, unit)
		at = from
	}
	return at, moved
}

// moveRange moves the range from..to by count units. A caret stays a caret;
// a range becomes the whole unit it lands on, and stops at the last one.
func moveRange(r []rune, from, to int, unit textUnit, count int) (int, int, int) {
	switch {
	case count == 0:
		return from, to, 0
	case from == to:
		at, n := stepText(r, from, unit, count)
		return at, at, n
	}
	_, at, _ := textAround(r, from, unit)
	n := 0
	for ; n < count; n++ {
		next, k := stepText(r, at, unit, 1)
		if k == 0 || next >= len(r) {
			break
		}
		at = next
	}
	for ; n > count && at > 0; n-- {
		at, _ = stepText(r, at, unit, -1)
	}
	end, _ := stepText(r, at, unit, 1)
	return at, end, n
}

// moveEnd moves one end of the range by count units, taking the other end
// with it if it would pass it.
func moveEnd(r []rune, from, to int, end bool, unit textUnit, count int) (int, int, int) {
	if end {
		to, count = stepText(r, to, unit, count)
		return min(from, to), to, count
	}
	from, count = stepText(r, from, unit, count)
	return from, max(from, to), count
}

// findText is where want is in the range from..to of r, the last such place
// if backward.
func findText(r []rune, from, to int, want string, backward, fold bool) (int, int, bool) {
	w := []rune(want)
	same := func(at int) bool {
		for i, c := range w {
			d := r[at+i]
			if c != d && (!fold || unicode.ToLower(c) != unicode.ToLower(d)) {
				return false
			}
		}
		return true
	}
	at, step := from, 1
	if backward {
		at, step = to-len(w), -1
	}
	for ; len(w) > 0 && at >= from && at <= to-len(w); at += step {
		if same(at) {
			return at, at + len(w), true
		}
	}
	return 0, 0, false
}
