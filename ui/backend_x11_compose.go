//go:build linux

package ui

import (
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Dead keys and the Compose key make text on X11 without an input method: a
// small built-in composer stands in for XIM's Latin handling.

const keysymMultiKey = 0xFF20

// deadMarks maps the dead_* keysyms (0xFE50 and up) to the combining mark each
// one adds and the spacing character a doubled or spaced press makes.
var deadMarks = map[uint32]struct{ comb, space rune }{
	0xFE50: {'\u0300', '`'},      // grave
	0xFE51: {'\u0301', '\u00B4'}, // acute
	0xFE52: {'\u0302', '^'},      // circumflex
	0xFE53: {'\u0303', '~'},      // tilde
	0xFE54: {'\u0304', '\u00AF'}, // macron
	0xFE55: {'\u0306', '\u02D8'}, // breve
	0xFE56: {'\u0307', '\u02D9'}, // abovedot
	0xFE57: {'\u0308', '\u00A8'}, // diaeresis
	0xFE58: {'\u030A', '\u02DA'}, // abovering
	0xFE59: {'\u030B', '\u02DD'}, // doubleacute
	0xFE5A: {'\u030C', '\u02C7'}, // caron
	0xFE5B: {'\u0327', '\u00B8'}, // cedilla
	0xFE5C: {'\u0328', '\u02DB'}, // ogonek
}

// composeAccent is the dead key a character stands for after Compose.
var composeAccent = map[rune]uint32{'`': 0xFE50, '\'': 0xFE51, '^': 0xFE52, '~': 0xFE53, '-': 0xFE54,
	'"': 0xFE57, 'o': 0xFE58, ',': 0xFE5B, ';': 0xFE5C}

// composeTable holds the two-key sequences after Compose that are not an accent.
var composeTable = map[[2]rune]rune{
	{'a', 'e'}: 'æ', {'A', 'E'}: 'Æ', {'o', 'e'}: 'œ', {'O', 'E'}: 'Œ', {'s', 's'}: 'ß',
	{'<', '<'}: '«', {'>', '>'}: '»', {'o', 'c'}: '©', {'o', 'r'}: '®', {'C', 'O'}: '©', {'R', 'O'}: '®',
	{'o', 'o'}: '°', {'+', '-'}: '±', {'x', 'x'}: '×', {'/', 'o'}: 'ø', {'/', 'O'}: 'Ø', {'!', '!'}: '¡',
	{'?', '?'}: '¿', {'1', '2'}: '½', {'1', '4'}: '¼', {'3', '4'}: '¾', {'-', '-'}: '–', {'=', 'e'}: '€',
	{'E', '='}: '€', {'-', 'L'}: '£', {'L', '-'}: '£', {'Y', '='}: '¥', {'.', '.'}: '…', {'m', 'u'}: 'µ',
}

// composer is the pending part of a dead-key or Compose sequence.
type composer struct {
	dead     uint32 // a dead key waits for its letter
	multi    bool   // Compose was pressed
	first    rune   // the first key after Compose
	hasFirst bool

	node *composeNode // the place in the Compose file's sequences, nil outside one
	seq  []composeKey // the keys of that sequence so far
}

// composeKey is a key press of a sequence.
type composeKey struct {
	sym uint32
	r   rune
}

// feed takes a key press with its keysym sym and character r (0 for none). It
// reports the text the press makes and whether the composer took the key; a
// key it did not take should be handled as usual.
func (c *composer) feed(sym uint32, r rune) (string, bool) {
	if sym >= 0xFFE1 && sym <= 0xFFEE || sym == 0xFE03 { // a modifier does not end a sequence
		return "", false
	}
	if root := loadedCompose(); root != nil {
		_, isDead := deadMarks[sym]
		if c.multi || c.dead != 0 {
			return c.feedBuiltin(sym, r)
		}
		if c.node != nil || isDead || sym == keysymMultiKey {
			return c.feedTrie(root, sym, r)
		}
		return "", false
	}
	return c.feedBuiltin(sym, r)
}

// feedTrie follows the sequences of the Compose files. A sequence they do not
// hold falls back to the built-in rules.
func (c *composer) feedTrie(root *composeNode, sym uint32, r rune) (string, bool) {
	if c.node == nil {
		c.node, c.seq = root, nil
	}
	_, isDead := deadMarks[sym]
	next := c.node.step(sym)
	c.seq = append(c.seq, composeKey{sym, r})
	if next == nil {
		seq := c.seq
		c.node, c.seq = nil, nil
		if r == 0 && !isDead && sym != keysymMultiKey {
			return "", sym == 0xFF1B // Escape ends it; other keys act as usual
		}
		out := ""
		for _, k := range seq { // the built-in rules may still be mid-sequence
			s, _ := c.feedBuiltin(k.sym, k.r)
			out += s
		}
		return out, true
	}
	if next.end {
		c.node, c.seq = nil, nil
		return next.out, true
	}
	c.node = next
	return "", true
}

// feedBuiltin is feed with the built-in Latin rules alone.
func (c *composer) feedBuiltin(sym uint32, r rune) (string, bool) {
	_, isDead := deadMarks[sym]
	if sym >= 0xFFE1 && sym <= 0xFFEE || sym == 0xFE03 { // a modifier does not end a sequence
		return "", false
	}
	switch {
	case c.dead != 0:
		d := c.dead
		c.dead = 0
		if r == 0 && !isDead {
			return "", false
		}
		return composeWith(d, sym, r), true
	case c.multi:
		if r == 0 {
			if sym == keysymMultiKey || sym == 0xFF1B { // Compose again or Escape
				c.multi, c.hasFirst = false, false
				return "", true
			}
			return "", false
		}
		if !c.hasFirst {
			c.first, c.hasFirst = r, true
			return "", true
		}
		a, b := c.first, r
		c.multi, c.hasFirst = false, false
		if o, ok := composeTable[[2]rune{a, b}]; ok {
			return string(o), true
		}
		if d, ok := composeAccent[a]; ok {
			return composeWith(d, 0, b), true
		}
		if d, ok := composeAccent[b]; ok {
			return composeWith(d, 0, a), true
		}
		return "", true
	case sym == keysymMultiKey:
		c.multi = true
		return "", true
	case isDead:
		c.dead = sym
		return "", true
	}
	return "", false
}

// composeWith is what dead key d and the next key (sym, r) make together.
func composeWith(d, sym uint32, r rune) string {
	m := deadMarks[d]
	if r == ' ' || sym == d {
		return string(m.space)
	}
	if s2, ok := deadMarks[sym]; ok && r == 0 {
		return string(m.space) + string(s2.space)
	}
	if r == 0 || !unicode.IsLetter(r) {
		return string(m.space) + string(r)
	}
	if s := norm.NFC.String(string(r) + string(m.comb)); len([]rune(s)) == 1 {
		return s
	}
	return string(m.space) + string(r)
}

// keySym is the keysym a key makes with the modifiers in state, from the
// key's row of the keymap, ignoring Caps Lock.
func keySym(syms []uint32, state uint16) uint32 {
	sym := func(i int) uint32 {
		if i < len(syms) {
			return syms[i]
		}
		return 0
	}
	base := 0
	switch {
	case state>>13&3 == 1 && len(syms) >= 4:
		base = 2
	case state&xMod5 != 0 && len(syms) >= 6:
		base = 4
	}
	s0, s1 := sym(base), sym(base+1)
	if s0 == 0 {
		s0 = sym(0)
	}
	if s1 == 0 {
		s1 = s0
	}
	if state&xShift != 0 {
		return s1
	}
	return s0
}
