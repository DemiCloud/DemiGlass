//go:build tui && windows

package ui

// suspend does nothing: Windows has no job control.
func (b *tuiBackend) suspend() {}
