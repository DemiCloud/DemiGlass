package ui

import "strings"

// shQuote quotes s for a POSIX shell.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// terminalScript is the AppleScript that has Terminal run name with args and
// wait for Enter so the output stays readable, like the Linux and Windows
// versions of RunInTerminal.
func terminalScript(name string, args []string) string {
	cmd := shQuote(name)
	for _, a := range args {
		cmd += " " + shQuote(a)
	}
	cmd += `; printf '\n[exit %s] press Enter to close ' "$?"; read -r _`
	cmd = strings.ReplaceAll(strings.ReplaceAll(cmd, `\`, `\\`), `"`, `\"`)
	return `tell application "Terminal" to activate
tell application "Terminal" to do script "` + cmd + `"`
}
