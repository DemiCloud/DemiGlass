package ui

import "testing"

func TestParseProbeReplies(t *testing.T) {
	full := "\x1b_Gi=31;OK\x1b\\\x1b[6;18;9t\x1b[?62;4;22c"
	c, done := parseProbeReplies([]byte(full))
	if !done || !c.Kitty || !c.Sixel || c.CellW != 9 || c.CellH != 18 {
		t.Fatalf("full reply: %+v done=%v", c, done)
	}
	c, done = parseProbeReplies([]byte("\x1b[?1;2c"))
	if !done || c.Kitty || c.Sixel || c.CellW != 0 {
		t.Fatalf("plain DA1: %+v done=%v", c, done)
	}
	if _, done = parseProbeReplies([]byte("\x1b_Gi=31;OK\x1b\\\x1b[6;18")); done {
		t.Fatal("a partial reply must not finish")
	}
	c, _ = parseProbeReplies([]byte("\x1b_Gi=31;ENOTSUPPORTED\x1b\\\x1b[?4c"))
	if c.Kitty || !c.Sixel {
		t.Fatalf("kitty error reply: %+v", c)
	}
}

func TestCapsFromEnv(t *testing.T) {
	env := map[string]string{"COLORTERM": "truecolor", "DEMIGLASS_TUI_SIXEL": "1", "DEMIGLASS_TUI_KITTY": "0"}
	get := func(k string) string { return env[k] }
	c := capsFromEnv(termCaps{Kitty: true}, get)
	if !c.Truecolor || !c.Sixel || c.Kitty {
		t.Fatalf("%+v", c)
	}
	if canProbe(func(k string) string {
		if k == "TMUX" {
			return "x"
		}
		return ""
	}) {
		t.Fatal("must not probe under tmux")
	}
}
