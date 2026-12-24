//go:build linux

package ui

import "testing"

func FuzzParseXKBKeymap(f *testing.F) {
	f.Add(`xkb_keymap { xkb_keycodes { <AC01> = 38; }; xkb_symbols { key <AC01> { [ a, A, dead_acute, Multi_key ] }; }; };`)
	f.Add("")
	f.Add("key <")
	f.Fuzz(func(t *testing.T, s string) { parseXKBKeymap(s) })
}
