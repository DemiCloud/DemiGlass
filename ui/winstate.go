package ui

import "sync/atomic"

// windowState is the native window and the loop around it.
type windowState struct {
	grp     *group      // the windows opened by one Run; nil before it
	closed  atomic.Bool // the loop has ended; Post drops
	ctrlDn  bool        // ctrlHeld and shiftHeld as this window left them
	shiftDn bool

	drv   driver // nil until Run opens the window
	pnt   painter
	w, h  int32
	ratio float64
	scale float64
	frame int
	dirty bool

	cursor, curSet Cursor // the shape the page asked for this frame, and the one applied
	quit           bool
}
