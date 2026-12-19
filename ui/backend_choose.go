package ui

// newBackend is the terminal backend when DEMIGLASS_BACKEND=tui, else the
// platform's own (Win32, Wayland or X11); nil elsewhere.
func newBackend() backend {
	if tuiRequested() {
		return newTUIBackend()
	}
	return osBackend()
}
