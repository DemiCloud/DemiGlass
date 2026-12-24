//go:build windows

package ui

func osDisplaySize() (int32, int32, bool) {
	// Per-monitor v2, so the size is real pixels; fails harmlessly if the
	// process already has an awareness.
	call(pSetDpiAwareness, ^uintptr(3))
	w, h := int32(call(pGetSystemMetrics, smCxScreen)), int32(call(pGetSystemMetrics, smCyScreen))
	return w, h, w > 0 && h > 0
}
