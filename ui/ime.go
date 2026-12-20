package ui

// Input methods. An IME composes text (pinyin, kana, hangul) in a pending
// "preedit" string before it commits it. The backend reports the preedit with
// EventPreedit; the focused text widget draws it underlined at the caret; the
// committed text arrives as EventText. Each frame the widget that has the
// caret says where it is (imeAt), so the backend can put the IME's candidate
// window beside it, and turn the IME off while no text widget has focus.

import "unicode/utf8"

// preedit is the text an input method is composing.
type preedit struct {
	text string
	cur  int // the IME's cursor, a byte offset in text
}

// setPreedit makes s, with the cursor at byte offset cur, the pending text.
func (a *App) setPreedit(s string, cur int) {
	if s == "" {
		cur = 0
	}
	cur = max(0, min(cur, len(s)))
	for cur < len(s) && !utf8.RuneStart(s[cur]) {
		cur++
	}
	if p := (preedit{s, cur}); p != a.pre {
		a.pre = p
		a.dirty = true
	}
}

// imeAt records that a text widget has the caret, spanning r (the pending
// text, or just the caret).
func (a *App) imeAt(r Rect) {
	a.imeRect, a.imeOn = r, true
}

// imeMark underlines the pending text spanning r and returns r, at least as
// wide as a caret, for imeAt.
func (a *App) imeMark(r Rect, c RGBA) Rect {
	a.fill(r.X, r.Y+r.H-a.hair(), r.W, a.hair(), c)
	r.W = max(r.W, a.hair())
	return r
}

// composing reports whether an input method has pending text.
func (a *App) composing() bool { return a.pre.text != "" }

// syncIME tells the driver where the caret is, once per change, and drops
// pending text when no text widget has focus.
func (a *App) syncIME() {
	if !a.imeOn {
		a.pre = preedit{}
	}
	if a.win.drv == nil || a.imeOn == a.imeSet && (!a.imeOn || a.imeRect == a.imeSent) {
		return
	}
	a.win.drv.setIME(a.imeOn, a.imeRect)
	a.imeSet, a.imeSent = a.imeOn, a.imeRect
}

// imeState is the input method's side of an App: the pending composition and
// where the caret is, so the driver can place the candidate window.
type imeState struct {
	pre              preedit // text an input method is composing
	imeRect, imeSent Rect    // where the caret is this frame, and where the driver was told
	imeOn, imeSet    bool    // a text widget has the caret this frame, and the driver was told
}

// beginIME starts a frame: no text widget has the caret yet.
func (s *imeState) beginIME() { s.imeOn = false }
