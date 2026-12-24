//go:build linux

package ui

import "testing"

func TestComposer(t *testing.T) {
	useCompose(t, nil)
	const (
		acute, grave, circ, diaer = 0xFE51, 0xFE50, 0xFE52, 0xFE57
		shiftL                    = 0xFFE1
	)
	type k struct {
		sym uint32
		r   rune
	}
	for _, c := range []struct {
		name string
		keys []k
		want string
	}{
		{"acute e", []k{{acute, 0}, {'e', 'e'}}, "é"},
		{"grave A with shift between", []k{{grave, 0}, {shiftL, 0}, {'A', 'A'}}, "À"},
		{"diaeresis o", []k{{diaer, 0}, {'o', 'o'}}, "ö"},
		{"circumflex space", []k{{circ, 0}, {' ', ' '}}, "^"},
		{"doubled acute", []k{{acute, 0}, {acute, 0}}, "\u00B4"},
		{"no composition keeps both", []k{{acute, 0}, {'x', 'x'}}, "\u00B4x"},
		{"compose a e", []k{{keysymMultiKey, 0}, {'a', 'a'}, {'e', 'e'}}, "æ"},
		{"compose accent", []k{{keysymMultiKey, 0}, {'\'', '\''}, {'e', 'e'}}, "é"},
		{"compose reversed accent", []k{{keysymMultiKey, 0}, {'e', 'e'}, {'\'', '\''}}, "é"},
		{"compose euro", []k{{keysymMultiKey, 0}, {'=', '='}, {'e', 'e'}}, "€"},
		{"plain key not taken", []k{{'x', 'x'}}, ""},
	} {
		var cp composer
		got, took := "", false
		for _, key := range c.keys {
			var s string
			s, took = cp.feed(key.sym, key.r)
			got += s
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if c.name == "plain key not taken" && took {
			t.Error("plain key was taken")
		}
	}
}

func TestKeySym(t *testing.T) {
	row := []uint32{'a', 'A', 0xE4, 0xC4, 0xFE51, 0xFE52}
	if s := keySym(row, 0); s != 'a' {
		t.Errorf("plain %x", s)
	}
	if s := keySym(row, xShift); s != 'A' {
		t.Errorf("shift %x", s)
	}
	if s := keySym(row, xMod5); s != 0xFE51 {
		t.Errorf("level 3 %x", s)
	}
}
