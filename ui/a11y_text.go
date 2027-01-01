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
)

// textAround is the unit of r at rune offset at, and where it starts and
// ends. A word runs to the start of the next one and a line includes its
// break, so that the units cover the text. Past the end there is nothing,
// except that the caret there is still in the last line.
func textAround(r []rune, at int, unit textUnit) (s string, from, to int) {
	at = max(0, min(at, len(r)))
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
