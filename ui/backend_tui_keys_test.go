//go:build tui

package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestASCIIFallback(t *testing.T) {
	for _, c := range []struct {
		term, glyphs, charset string
		want                  bool
	}{
		{"xterm-256color", "", "UTF-8", false},
		{"linux", "", "UTF-8", true},
		{"dumb", "", "UTF-8", true},
		{"xterm", "", "US-ASCII", true},
		{"linux", "unicode", "UTF-8", false},
		{"xterm", "ascii", "UTF-8", true},
	} {
		t.Setenv("TERM", c.term)
		t.Setenv("DEMIGLASS_GLYPHS", c.glyphs)
		if got := asciiTerm(c.charset); got != c.want {
			t.Errorf("TERM=%s GLYPHS=%q %s: %v, want %v", c.term, c.glyphs, c.charset, got, c.want)
		}
	}
	if asciiGlyph('┌') != '+' || asciiGlyph('▼') != 'v' || asciiGlyph('a') != 'a' || asciiGlyph('\ue0b0') != '*' {
		t.Error("asciiGlyph table")
	}
}

// tcell turns on the kitty and modifyOtherKeys protocols itself, so a modified
// key can arrive as a rune with modifiers: it must reach the app as a scancode
// with the same modifiers and no text.
func TestTUIKeyModifiedRunes(t *testing.T) {
	cases := []struct {
		name string
		ev   *tcell.EventKey
		want Event
		text string
	}{
		{"ctrl+shift+s", tcell.NewEventKey(tcell.KeyRune, 'S', tcell.ModCtrl|tcell.ModShift), Event{Key: KeyS, Ctrl: true, Shift: true}, ""},
		{"alt+x", tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModAlt), Event{Key: KeyX, Alt: true}, ""},
		{"plain a", tcell.NewEventKey(tcell.KeyRune, 'a', 0), Event{Key: KeyA}, "a"},
		{"ctrl+enter", tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModCtrl), Event{Key: scReturn, Ctrl: true}, ""},
		{"shift+tab", tcell.NewEventKey(tcell.KeyBacktab, 0, 0), Event{Key: scTab, Shift: true}, ""},
	}
	for _, c := range cases {
		b := &tuiBackend{}
		b.key(c.ev)
		var keys []Event
		text := ""
		for _, e := range b.out {
			if e.Kind == EventText {
				text += e.Text
			} else {
				keys = append(keys, e)
			}
		}
		if text != c.text {
			t.Errorf("%s: text %q, want %q", c.name, text, c.text)
		}
		if len(keys) != 1 || keys[0].Key != c.want.Key || keys[0].Ctrl != c.want.Ctrl || keys[0].Shift != c.want.Shift || keys[0].Alt != c.want.Alt {
			t.Errorf("%s: got %+v, want %+v", c.name, keys, c.want)
		}
	}
}
