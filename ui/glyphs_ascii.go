//go:build tui

package ui

import (
	"os"
	"strings"
)

// asciiTerm reports whether the terminal needs plain ASCII for the glyphs the
// cell painter draws: a charset that is not UTF-8, the Linux console and dumb
// terminals (whose fonts lack most of them), or DEMIGLASS_GLYPHS=ascii.
func asciiTerm(charset string) bool {
	switch os.Getenv("DEMIGLASS_GLYPHS") {
	case "ascii":
		return true
	case "unicode", "extended":
		return false
	}
	if !strings.EqualFold(charset, "UTF-8") {
		return true
	}
	switch os.Getenv("TERM") {
	case "linux", "dumb", "vt100", "vt102", "vt220":
		return true
	}
	return false
}

var asciiGlyphs = map[rune]rune{
	'─': '-', '━': '=', '│': '|', '┃': '|', '▏': '|', '▕': '|',
	'┌': '+', '┐': '+', '└': '+', '┘': '+', '├': '+', '┤': '+', '┬': '+', '┴': '+', '┼': '+',
	'╭': '+', '╮': '+', '╰': '+', '╯': '+',
	'▲': '^', '▴': '^', '▼': 'v', '▾': 'v', '▸': '>', '▶': '>', '◂': '<', '◀': '<',
	'•': '*', '●': '*', '○': 'o', '◉': '*', '✓': 'x', '✔': 'x', '×': 'x', '↓': 'v',
	'█': '#', '▓': '#', '▒': ':', '░': '.', '▄': '_', '▀': '"',
}

// asciiGlyph is r as plain ASCII: the table's stand-in, a space for private
// use (extended) glyphs, and r itself when it is ASCII already or unknown.
func asciiGlyph(r rune) rune {
	if r < 0x80 {
		return r
	}
	if a, ok := asciiGlyphs[r]; ok {
		return a
	}
	if r >= 0xE000 && r <= 0xF8FF {
		return '*'
	}
	return r
}
