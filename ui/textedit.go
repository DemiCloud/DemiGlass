package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// The editing core shared by Field and TextArea: how the caret steps over
// text and how pasted text is cleaned. These are pure functions of one line
// of text and a byte offset, so both widgets behave the same.

// nextStop is the offset after the grapheme cluster that starts at i (a
// letter with its accents, an emoji with its modifiers, a flag), or len(s).
func nextStop(s string, i int) int {
	if i >= len(s) {
		return len(s)
	}
	c, _, _, _ := uniseg.FirstGraphemeClusterInString(s[i:], -1)
	return i + len(c)
}

// prevStop is the offset where the grapheme cluster that ends at i starts.
func prevStop(s string, i int) int {
	i = min(i, len(s))
	at := 0
	for at < i {
		n := nextStop(s, at)
		if n >= i {
			return at
		}
		at = n
	}
	return 0
}

const (
	clsSpace = iota
	clsWord
	clsPunct
)

func runeClass(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return clsSpace
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
		return clsWord
	}
	return clsPunct
}

// prevWord is the start of the word before i: spaces are skipped, then a run
// of letters and digits, or of punctuation.
func prevWord(s string, i int) int {
	i = min(i, len(s))
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if runeClass(r) != clsSpace {
			break
		}
		i -= n
	}
	if i == 0 {
		return 0
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	cls := runeClass(r)
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if runeClass(r) != cls {
			break
		}
		i -= n
	}
	return i
}

// nextWord is the start of the word after i: the rest of the current run of
// letters and digits, or of punctuation, then the spaces that follow it.
func nextWord(s string, i int) int {
	if i >= len(s) {
		return len(s)
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	if cls := runeClass(r); cls != clsSpace {
		for i < len(s) {
			r, n := utf8.DecodeRuneInString(s[i:])
			if runeClass(r) != cls {
				break
			}
			i += n
		}
	}
	for i < len(s) {
		r, n := utf8.DecodeRuneInString(s[i:])
		if runeClass(r) != clsSpace {
			break
		}
		i += n
	}
	return i
}

// cleanPaste removes what must not enter text: control characters other
// than newline and tab, and invalid UTF-8. Line endings become "\n".
func cleanPaste(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r == utf8.RuneError || unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

// cleanLine is cleanPaste for a single line: newlines and tabs go too.
func cleanLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return -1
		}
		return r
	}, cleanPaste(s))
}
