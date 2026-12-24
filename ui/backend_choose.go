package ui

// newBackend is the terminal backend when DEMIGLASS_BACKEND=tui, else the
// platform's own (Win32, Wayland or X11); nil elsewhere.
func newBackend() backend {
	if tuiRequested() {
		return newTUIBackend()
	}
	return osBackend()
}

// DisplaySize is the primary display's size in pixels, known before any
// window exists, for choosing a window size. It follows the backend Run would
// pick. ok is false when the size is unknown: in a terminal, on Wayland
// without an output, on other platforms, or when the display cannot be
// reached. On Wayland the size is the output's current mode, before scaling;
// on macOS it is in points.
func DisplaySize() (w, h int32, ok bool) {
	if tuiRequested() {
		return 0, 0, false
	}
	return osDisplaySize()
}
