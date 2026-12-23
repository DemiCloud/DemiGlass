//go:build tui && !windows

package ui

import "syscall"

// suspend is Ctrl+Z: give the terminal back, stop the process like a shell
// job (continue with fg), and redraw everything when it is resumed.
func (b *tuiBackend) suspend() {
	if b.scr == nil || b.scr.Suspend() != nil {
		return
	}
	_ = syscall.Kill(syscall.Getpid(), syscall.SIGTSTP)
	// Execution continues here after SIGCONT.
	if b.scr.Resume() == nil {
		b.scr.Sync()
		b.shown = nil
	}
}
