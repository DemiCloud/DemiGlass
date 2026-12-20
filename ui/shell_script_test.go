package ui

import "testing"

func TestShQuote(t *testing.T) {
	if got := shQuote("it's"); got != `'it'\''s'` {
		t.Errorf("got %s", got)
	}
}

func TestTerminalScript(t *testing.T) {
	got := terminalScript("ping", []string{"-c", `a "b"`})
	want := "tell application \"Terminal\" to activate\ntell application \"Terminal\" to do script " +
		`"'ping' '-c' 'a \"b\"'; printf '\\n[exit %s] press Enter to close ' \"$?\"; read -r _"`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
