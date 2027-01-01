//go:build linux

package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// useCompose makes root the Compose file sequences for the test (nil: the
// built-in rules alone), whatever the machine has.
func useCompose(t *testing.T, root *composeNode) {
	t.Helper()
	composeTrieOnce.Do(func() {})
	old := composeTrie
	composeTrie = root
	t.Cleanup(func() { composeTrie = old })
}

func TestComposeFile(t *testing.T) {
	dir := t.TempDir()
	inc := filepath.Join(dir, "inc")
	main := filepath.Join(dir, "Compose")
	must(t, os.WriteFile(inc, []byte("<Multi_key> <o> <o> <o> : \"°\" degree\n"), 0o600))
	must(t, os.WriteFile(main, []byte(`# comment
include "`+inc+`"
<Multi_key> <a> <e> : "æ" ae
<Multi_key> <f> <i> <x> : "FIX!" # three keys
<dead_acute> <Cyrillic_a> : "а́"
<Multi_key> <less> <3> : "\342\231\245" heart
Shift<Multi_key> <a> : "no"
<Multi_key> <z> <z> : "q\"r"
`), 0o600))
	root := &composeNode{}
	if n := root.load(main, dir, 0); n != 6 {
		t.Errorf("loaded %d sequences, want 6", n)
	}
	useCompose(t, root)
	type k = composeKey
	for _, c := range []struct {
		name string
		keys []k
		want string
	}{
		{"two keys", []k{{keysymMultiKey, 0}, {'a', 'a'}, {'e', 'e'}}, "æ"},
		{"three keys", []k{{keysymMultiKey, 0}, {'f', 'f'}, {'i', 'i'}, {'x', 'x'}}, "FIX!"},
		{"included", []k{{keysymMultiKey, 0}, {'o', 'o'}, {'o', 'o'}, {'o', 'o'}}, "°"},
		{"octal escapes", []k{{keysymMultiKey, 0}, {'<', '<'}, {'3', '3'}}, "♥"},
		{"quote escape", []k{{keysymMultiKey, 0}, {'z', 'z'}, {'z', 'z'}}, `q"r`},
		{"dead key and non-Latin", []k{{0xFE51, 0}, {keysymByName("Cyrillic_a"), 'а'}}, "а́"},
		{"miss falls back to built-in", []k{{0xFE51, 0}, {'e', 'e'}}, "é"},
		{"miss on compose falls back", []k{{keysymMultiKey, 0}, {'=', '='}, {'e', 'e'}}, "€"},
	} {
		var cp composer
		got := ""
		for _, key := range c.keys {
			s, _ := cp.feed(key.sym, key.r)
			got += s
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	var cp composer
	cp.feed(keysymMultiKey, 0)
	if _, took := cp.feed(0xFF51, 0); took { // an arrow key ends the sequence and acts as usual
		t.Error("arrow key taken")
	}
	if _, took := cp.feed('x', 'x'); took {
		t.Error("sequence still open after the arrow key")
	}
}
