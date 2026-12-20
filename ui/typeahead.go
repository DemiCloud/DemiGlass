package ui

import (
	"strings"
	"time"
	"unicode/utf8"
)

// typeahead is type-to-select for lists, trees and closed combo boxes: typed
// text picks the next item whose label starts with it. The text is forgotten
// after a second without typing; one letter typed again and again cycles
// through the items that start with it.
type typeahead struct {
	buf string
	at  time.Time
}

// find takes the text just typed and returns the item to choose among n, or -1
// when the text is ignored or nothing matches. cur is the chosen item (-1 for
// none) and label(i) the text of item i.
func (t *typeahead) find(now time.Time, text string, cur, n int, label func(i int) string) int {
	if n <= 0 || strings.ContainsFunc(text, func(r rune) bool { return r < 0x20 }) {
		return -1
	}
	if now.Sub(t.at) > time.Second {
		t.buf = ""
	}
	if t.buf == "" && strings.TrimSpace(text) == "" {
		return -1
	}
	t.at = now
	t.buf += strings.ToLower(text)

	want, start := t.buf, max(cur, 0)
	if r, size := utf8.DecodeRuneInString(t.buf); strings.Count(t.buf, string(r)) == utf8.RuneCountInString(t.buf) && len(t.buf) > size {
		want, start = string(r), cur+1 // one letter again and again: step on to the next
	}
	for i := 0; i < n; i++ {
		idx := (start + i) % n
		if strings.HasPrefix(strings.ToLower(label(idx)), want) {
			return idx
		}
	}
	return -1
}
