//go:build unix

package ui

import (
	"os"
	"time"

	"golang.org/x/term"
)

// probeTimeout bounds the wait for the DA1 reply, which only a terminal that
// ignores queries (or a slow link) leaves unanswered.
const probeTimeout = 250 * time.Millisecond

// probeTerminal sends probeQuery on the controlling terminal and collects the
// answers. It does nothing unless stdin and stdout are terminals.
func probeTerminal() (c termCaps) {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return c
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return c
	}
	defer tty.Close()
	old, err := term.MakeRaw(int(tty.Fd()))
	if err != nil {
		return c
	}
	defer term.Restore(int(tty.Fd()), old)
	if _, err := tty.WriteString(probeQuery); err != nil {
		return c
	}
	deadline := time.Now().Add(probeTimeout)
	var buf []byte
	tmp := make([]byte, 256)
	for time.Now().Before(deadline) {
		if tty.SetReadDeadline(deadline) != nil {
			return c // not pollable: skip rather than risk a stuck read
		}
		n, err := tty.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if got, done := parseProbeReplies(buf); done {
			return got
		}
		if err != nil {
			break
		}
	}
	c, _ = parseProbeReplies(buf)
	return c
}
