package ui

import "sync/atomic"

// windowState is the native window and the loop around it.
type windowState struct {
	grp     *group      // the windows opened by one Run; nil before it
	closed  atomic.Bool // the loop has ended; Post drops
	ctrlDn  bool        // ctrlHeld and shiftHeld as this window left them
	shiftDn bool

	pnt   painter
	frame int
	dirty bool
	quit  bool
}
