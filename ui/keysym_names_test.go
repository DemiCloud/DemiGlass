//go:build linux

package ui

import "testing"

func TestKeysymByNameNonLatin(t *testing.T) {
	for name, want := range map[string]rune{
		"Cyrillic_a": 'а', "Cyrillic_YA": 'Я', "Greek_alpha": 'α', "Greek_OMEGA": 'Ω',
		"hebrew_aleph": 'א', "Arabic_alef": 'ا', "kana_A": 'ア', "Thai_kokai": 'ก',
		"eacute": 'é', "U20AC": '€', "Aogonek": 'Ą',
	} {
		ks := keysymByName(name)
		if ks == 0 {
			t.Errorf("%s: no keysym", name)
			continue
		}
		if got := keysymRune(ks); got != want {
			t.Errorf("%s: rune %q, want %q", name, got, want)
		}
	}
}

func TestParseXKBKeymapCyrillic(t *testing.T) {
	km := parseXKBKeymap(`xkb_keycodes { <AD01> = 24; };
xkb_symbols { key <AD01> { [ Cyrillic_shorti, Cyrillic_SHORTI ] }; };`)
	var row []uint32
	for _, r := range km {
		row = r
	}
	if len(row) < 2 {
		t.Fatalf("keymap %v", km)
	}
	if keysymRune(row[0]) != 'й' || keysymRune(row[1]) != 'Й' {
		t.Errorf("row runes %q %q", keysymRune(row[0]), keysymRune(row[1]))
	}
}
