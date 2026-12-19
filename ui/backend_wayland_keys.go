//go:build linux

package ui

// Key layout for the Wayland driver. The compositor sends its keymap as an
// xkb text file; parseXKBKeymap reads the part the driver needs, the keysyms
// of each evdev key code, and builds the same per-key rows that keyRune takes
// for X11. The dead accent keysyms read as the combining mark of the accent
// (wlDeadMarks), which composeDead joins to the next key. Keysym names it does not know (outside Latin-1, ASCII, the keypad
// and U+XXXX) read as no symbol, so such keys make no text; they still make
// key events. With no keymap at all, usLayout stands in.

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	xkbKeycodeRe = regexp.MustCompile(`<([^>\s]+)>\s*=\s*(\d+)\s*;`)
	xkbAliasRe   = regexp.MustCompile(`alias\s*<([^>\s]+)>\s*=\s*<([^>\s]+)>\s*;`)
	xkbKeyRe     = regexp.MustCompile(`(?s)\bkey\s*<([^>\s]+)>\s*\{(.*?)\}\s*;`)
	xkbSkipRe    = regexp.MustCompile(`(?s)\b(?:type|actions|vmods|overlay\d*|repeat)\w*(?:\[\s*\w+\s*\])?\s*=\s*(?:\[[^\]]*\]|"[^"]*"|\w+)`)
	xkbGroupRe   = regexp.MustCompile(`(?:symbols\s*\[\s*Group(\d)\s*\]\s*=\s*)?\[([^\]]*)\]`)
)

// parseXKBKeymap maps evdev key codes to rows of keysyms in the layout keyRune
// reads: group 1 levels 1 and 2, group 2 levels 1 and 2, then levels 3 and up
// of group 1. The map is nil if the text holds no keys.
func parseXKBKeymap(text string) map[uint32][]uint32 {
	codes := map[string]uint32{}
	for _, m := range xkbKeycodeRe.FindAllStringSubmatch(text, -1) {
		if n, err := strconv.ParseUint(m[2], 10, 32); err == nil {
			codes[m[1]] = uint32(n)
		}
	}
	for _, m := range xkbAliasRe.FindAllStringSubmatch(text, -1) {
		if n, ok := codes[m[2]]; ok {
			codes[m[1]] = n
		}
	}
	rows := map[uint32][]uint32{}
	for _, m := range xkbKeyRe.FindAllStringSubmatch(text, -1) {
		code, ok := codes[m[1]]
		if !ok {
			continue
		}
		body := xkbSkipRe.ReplaceAllString(m[2], "")
		var groups [][]uint32
		for _, g := range xkbGroupRe.FindAllStringSubmatch(body, -1) {
			var syms []uint32
			for _, name := range strings.Split(g[2], ",") {
				syms = append(syms, keysymByName(strings.Trim(strings.TrimSpace(name), "{} ")))
			}
			if g[1] != "" { // symbols[GroupN]=: place by number
				n, _ := strconv.Atoi(g[1])
				for len(groups) < n {
					groups = append(groups, nil)
				}
				groups[n-1] = syms
				continue
			}
			groups = append(groups, syms)
		}
		if row := xkbRow(groups); row != nil {
			rows[code-8] = row // xkb key codes are evdev + 8
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return rows
}

// xkbRow lays the groups' levels out as X11's keymap rows do; nil for a key
// with no symbols.
func xkbRow(groups [][]uint32) []uint32 {
	at := func(g, l int) uint32 {
		if g < len(groups) && l < len(groups[g]) {
			return groups[g][l]
		}
		return 0
	}
	n := 2
	switch {
	case len(groups) > 0 && len(groups[0]) > 2:
		n = 2 + 2 + len(groups[0]) - 2
	case len(groups) > 1:
		n = 4
	}
	row := make([]uint32, n)
	found := false
	for i := range row {
		var v uint32
		switch {
		case i < 2:
			v = at(0, i)
		case i < 4:
			v = at(1, i-2)
		default:
			v = at(0, i-2)
		}
		row[i], found = v, found || v != 0
	}
	if !found {
		return nil
	}
	return row
}

// keysymNames are the names of the ASCII punctuation keysyms (0x20 to 0x7E,
// those that are not a single character) and of Latin-1 (0xA0 to 0xFF).
var keysymNames = func() map[string]uint32 {
	m := map[string]uint32{}
	for i, n := range strings.Fields(`space exclam quotedbl numbersign dollar percent ampersand apostrophe
		parenleft parenright asterisk plus comma minus period slash`) {
		m[n] = uint32(0x20 + i)
	}
	for i, n := range strings.Fields(`colon semicolon less equal greater question at`) {
		m[n] = uint32(0x3A + i)
	}
	for i, n := range strings.Fields(`bracketleft backslash bracketright asciicircum underscore grave`) {
		m[n] = uint32(0x5B + i)
	}
	for i, n := range strings.Fields(`braceleft bar braceright asciitilde`) {
		m[n] = uint32(0x7B + i)
	}
	for i, n := range strings.Fields(`nobreakspace exclamdown cent sterling currency yen brokenbar section
		diaeresis copyright ordfeminine guillemotleft notsign hyphen registered macron degree plusminus
		twosuperior threesuperior acute mu paragraph periodcentered cedilla onesuperior masculine
		guillemotright onequarter onehalf threequarters questiondown Agrave Aacute Acircumflex Atilde
		Adiaeresis Aring AE Ccedilla Egrave Eacute Ecircumflex Ediaeresis Igrave Iacute Icircumflex
		Idiaeresis ETH Ntilde Ograve Oacute Ocircumflex Otilde Odiaeresis multiply Oslash Ugrave Uacute
		Ucircumflex Udiaeresis Yacute THORN ssharp agrave aacute acircumflex atilde adiaeresis aring ae
		ccedilla egrave eacute ecircumflex ediaeresis igrave iacute icircumflex idiaeresis eth ntilde
		ograve oacute ocircumflex otilde odiaeresis division oslash ugrave uacute ucircumflex udiaeresis
		yacute thorn ydiaeresis`) {
		m[n] = uint32(0xA0 + i)
	}
	m["Ooblique"], m["ooblique"] = 0xD8, 0xF8
	for n, mark := range map[string]uint32{"dead_grave": 0x300, "dead_acute": 0x301, "dead_circumflex": 0x302,
		"dead_tilde": 0x303, "dead_diaeresis": 0x308} {
		m[n] = 0x01000000 + mark
	}
	for i, n := range strings.Fields(`KP_Space`) {
		m[n] = 0xFF80 + uint32(i)
	}
	for n, v := range map[string]uint32{
		"KP_Enter": 0xFF8D, "KP_Home": 0xFF95, "KP_Left": 0xFF96, "KP_Up": 0xFF97, "KP_Right": 0xFF98,
		"KP_Down": 0xFF99, "KP_Prior": 0xFF9A, "KP_Next": 0xFF9B, "KP_End": 0xFF9C, "KP_Begin": 0xFF9D,
		"KP_Insert": 0xFF9E, "KP_Delete": 0xFF9F, "KP_Multiply": 0xFFAA, "KP_Add": 0xFFAB,
		"KP_Separator": 0xFFAC, "KP_Subtract": 0xFFAD, "KP_Decimal": 0xFFAE, "KP_Divide": 0xFFAF,
		"KP_Equal": 0xFFBD,
	} {
		m[n] = v
	}
	for i := uint32(0); i < 10; i++ {
		m["KP_"+strconv.Itoa(int(i))] = 0xFFB0 + i
	}
	return m
}()

// keysymByName is the keysym an xkb name stands for, or 0 (NoSymbol or a name
// the driver does not know).
func keysymByName(n string) uint32 {
	if len(n) == 1 && n[0] >= 0x21 && n[0] <= 0x7E {
		return uint32(n[0])
	}
	if v, ok := keysymNames[n]; ok {
		return v
	}
	if h, ok := strings.CutPrefix(n, "U"); ok && len(h) >= 4 && len(h) <= 6 {
		if v, err := strconv.ParseUint(h, 16, 32); err == nil && v >= 0x100 && v <= 0x10FFFF {
			return 0x01000000 + uint32(v)
		}
	}
	if strings.HasPrefix(n, "0x") {
		if v, err := strconv.ParseUint(n[2:], 16, 32); err == nil {
			return uint32(v)
		}
	}
	return 0
}

// wlDeadMarks are the combining marks the dead keysyms stand for, with the
// accent each makes alone and the letters it composes.
var wlDeadMarks = map[rune]struct{ accent, from, to string }{
	0x300: {"`", "aeiouAEIOU", "àèìòùÀÈÌÒÙ"},
	0x301: {"´", "aeiouyAEIOUY", "áéíóúýÁÉÍÓÚÝ"},
	0x302: {"^", "aeiouAEIOU", "âêîôûÂÊÎÔÛ"},
	0x303: {"~", "aonAON", "ãõñÃÕÑ"},
	0x308: {"¨", "aeiouyAEIOUY", "äëïöüÿÄËÏÖÜŸ"},
}

// isDeadMark reports whether r is the mark of a dead key.
func isDeadMark(r rune) bool { _, ok := wlDeadMarks[r]; return ok }

// composeDead is the text of the dead key with mark dead followed by the key
// that made next: the composed letter, the bare accent for space or the same
// dead key again, else the accent then the key.
func composeDead(dead, next rune) string {
	d, ok := wlDeadMarks[dead]
	if !ok {
		return string(next)
	}
	if next == ' ' || next == dead {
		return d.accent
	}
	if n, ok := wlDeadMarks[next]; ok {
		return d.accent + n.accent
	}
	to := []rune(d.to)
	for i, r := range []rune(d.from) {
		if r == next {
			return string(to[i])
		}
	}
	return d.accent + string(next)
}

// usLayout is the keymap used when the compositor sends none: the US layout.
var usLayout = func() map[uint32][]uint32 {
	m := map[uint32][]uint32{}
	put := func(first uint32, lower, upper string) {
		for i := range lower {
			m[first+uint32(i)] = []uint32{uint32(lower[i]), uint32(upper[i])}
		}
	}
	put(2, "1234567890-=", "!@#$%^&*()_+")
	put(16, "qwertyuiop[]", "QWERTYUIOP{}")
	put(30, "asdfghjkl;'`", `ASDFGHJKL:"~`)
	put(43, `\zxcvbnm,./`, "|ZXCVBNM<>?")
	m[57] = []uint32{' ', ' '}
	m[55] = []uint32{0xFFAA, 0xFFAA}
	m[98] = []uint32{0xFFAF, 0xFFAF}
	for i, p := range [][2]uint32{{0xFF95, 0xFFB7}, {0xFF97, 0xFFB8}, {0xFF9A, 0xFFB9}, {0xFFAD, 0xFFAD},
		{0xFF96, 0xFFB4}, {0xFF9D, 0xFFB5}, {0xFF98, 0xFFB6}, {0xFFAB, 0xFFAB}, {0xFF9C, 0xFFB1},
		{0xFF99, 0xFFB2}, {0xFF9B, 0xFFB3}, {0xFF9E, 0xFFB0}, {0xFF9F, 0xFFAE}} {
		m[71+uint32(i)] = []uint32{p[0], p[1]}
	}
	return m
}()
