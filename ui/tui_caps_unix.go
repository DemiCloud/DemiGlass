//go:build tui && unix

package ui

import (
	"os"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// probeQuery asks for the Kitty graphics protocol and the cell size, then for
// the primary device attributes. Nearly every terminal answers the last, so
// its reply marks the end of the answers: whatever has not answered by then is
// unsupported.
const probeQuery = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\" + "\x1b[16t" + "\x1b[c"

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
	defer func() { _ = tty.Close() }()
	old, err := term.MakeRaw(int(tty.Fd()))
	if err != nil {
		return c
	}
	defer func() { _ = term.Restore(int(tty.Fd()), old) }()
	if _, err := tty.WriteString(probeQuery); err != nil {
		return c
	}
	deadline := time.Now().Add(probeTimeout)
	var buf []byte
	tmp := make([]byte, 256)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		// A read on the tty can ignore its deadline, so wait with poll first.
		fds := []unix.PollFd{{Fd: int32(tty.Fd()), Events: unix.POLLIN}}
		if n, err := unix.Poll(fds, int(left/time.Millisecond)+1); err != nil && err != unix.EINTR {
			break
		} else if n <= 0 {
			continue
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
