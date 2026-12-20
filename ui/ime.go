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

// setPreedit makes s, with the cursor at byte offset cur, the pending text,
// and reports whether it changed.
func (m *inputMethod) setPreedit(s string, cur int) bool {
	if s == "" {
		cur = 0
	}
	cur = max(0, min(cur, len(s)))
	for cur < len(s) && !utf8.RuneStart(s[cur]) {
		cur++
	}
	p := preedit{s, cur}
	if p == m.pre {
		return false
	}
	m.pre = p
	return true
}

// at records that a text widget has the caret, spanning r (the pending text,
// or just the caret).
func (m *inputMethod) at(r Rect) { m.rect, m.on = r, true }

// composing reports whether an input method has pending text.
func (m *inputMethod) composing() bool { return m.pre.text != "" }

// sync tells d where the caret is, once per change, and drops pending text
// when no text widget has focus. d may be nil.
func (m *inputMethod) sync(d driver) {
	if !m.on {
		m.pre = preedit{}
	}
	if d == nil || m.on == m.set && (!m.on || m.rect == m.sent) {
		return
	}
	d.setIME(m.on, m.rect)
	m.set, m.sent = m.on, m.rect
}

// begin starts a frame: no text widget has the caret yet.
func (m *inputMethod) begin() { m.on = false }

// inputMethod is the input method's side of an App: the pending composition
// and where the caret is, so the driver can place the candidate window. It
// holds no *App.
type inputMethod struct {
	pre        preedit // text an input method is composing
	rect, sent Rect    // where the caret is this frame, and where the driver was told
	on, set    bool    // a text widget has the caret this frame, and the driver was told
}

// setPreedit makes s, with the cursor at byte offset cur, the pending text.
func (a *App) setPreedit(s string, cur int) {
	if a.ime.setPreedit(s, cur) {
		a.dirty = true
	}
}

// imeAt records that a text widget has the caret, spanning r.
func (a *App) imeAt(r Rect) { a.ime.at(r) }

// imeMark underlines the pending text spanning r and returns r, at least as
// wide as a caret, for imeAt.
func (a *App) imeMark(r Rect, c RGBA) Rect {
	a.fill(r.X, r.Y+r.H-a.hair(), r.W, a.hair(), c)
	r.W = max(r.W, a.hair())
	return r
}

// composing reports whether an input method has pending text.
func (a *App) composing() bool { return a.ime.composing() }

// syncIME tells the driver where the caret is, once per change.
func (a *App) syncIME() { a.ime.sync(a.win.drv) }
