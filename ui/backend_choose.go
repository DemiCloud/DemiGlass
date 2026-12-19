package ui

// newBackend is the platform's own backend (Win32 or X11); nil elsewhere.
func newBackend() backend { return osBackend() }
