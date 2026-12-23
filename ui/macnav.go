package ui

import "runtime"

// macNav maps the macOS text-navigation chords onto the Ctrl ones the editors
// know. Cmd arrives as Ctrl, so Cmd+Left/Right go to the line's start/end and
// Cmd+Up/Down to the text's; Option+Left/Right and Option+Backspace/Delete
// move or delete by word. Other systems keep the key as it came.
func macNav(goos string, sc int32, ctrl, alt bool) (int32, bool, bool) {
	if goos != "darwin" {
		return sc, ctrl, alt
	}
	switch {
	case ctrl && !alt:
		switch sc {
		case scLeft:
			return scHome, false, false
		case scRight:
			return scEnd, false, false
		case scUp:
			return scHome, true, false
		case scDown:
			return scEnd, true, false
		}
	case alt && !ctrl:
		switch sc {
		case scLeft, scRight, scBackspace, scDelete:
			return sc, true, false
		}
	}
	return sc, ctrl, alt
}

// editorKey is macNav for a key sent to the focused text editor.
func (a *App) editorKey(sc int32, ctrl, alt bool) (int32, bool, bool) {
	if a.popup != nil || a.focus == nil && a.focusArea == nil {
		return sc, ctrl, alt
	}
	return macNav(runtime.GOOS, sc, ctrl, alt)
}
