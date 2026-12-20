package ui

// Expander is a header row with a disclosure triangle and a Title that shows
// or hides content below it. The caller draws the content, only if Open.
//
// Call Draw from the View's Draw and Event from its Event. A click on the
// header, or Enter or Space once it has the keyboard, toggles it; Left
// closes and Right opens.
type Expander struct {
	Title    string
	Open     bool
	OnChange func(open bool) // the user (or Set) changed Open

	app     *App
	rect    Rect
	focused bool
	kbOn    bool // had the Tab focus last frame
}

// Set opens or closes the expander.
func (x *Expander) Set(open bool) {
	if open == x.Open {
		return
	}
	x.Open = open
	if x.OnChange != nil {
		x.OnChange(open)
	}
	if x.app != nil {
		x.app.dirty = true
	}
}

// Draw draws the header at x, y, w wide and returns its height; draw the
// content below it if Open.
func (e *Expander) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	e.app = a
	th := a.theme
	h := a.uy(a.metrics().ControlH)
	e.rect = Rect{x, y, w, h}
	on := a.stop(e, e.rect, nil, nil)
	if on {
		e.focused = true
	} else if e.kbOn {
		e.focused = false
	}
	e.kbOn = on
	a.note(Node{Role: RoleButton, Name: e.Title, R: e.rect, Focused: e.kbOn, Expandable: true, Expanded: e.Open, Invoke: func() { e.Set(!e.Open) }})
	if c.Hovered(e.rect) {
		a.round(x, y, w, h, a.px(4), th.Highlight)
	}
	if e.focused {
		a.focusFrame(e.rect, th.Accent)
	}
	gw := a.either(24, 2*cellW)
	kind := glyphDiscloseShut
	if e.Open {
		kind = glyphDiscloseOpen
	}
	a.glyph(kind, Rect{x, y, gw, h}, th.Muted)
	lh := c.LineHeight(13, true)
	c.Text(c.Ellipsize(e.Title, w-gw-a.px(8), 13, true), x+gw, y+(h-lh)/2, 13, true, th.Text)
	return h
}

// Event handles a click on the header and the keys; it reports whether it
// used the event.
func (e *Expander) Event(ev Event) bool {
	a := e.app
	if a == nil {
		return false
	}
	switch ev.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		r := e.rect
		in := ev.X >= r.X && ev.X < r.X+r.W && ev.Y >= r.Y && ev.Y < r.Y+r.H
		e.focused = in
		if in && ev.Button == 1 {
			e.Set(!e.Open)
			return true
		}
	case EventKey:
		if !e.focused || a.popup != nil {
			return false
		}
		switch ev.Key {
		case scSpace, scReturn, scKPEnter:
			e.Set(!e.Open)
		case scLeft:
			e.Set(false)
		case scRight:
			e.Set(true)
		default:
			return false
		}
		return true
	}
	return false
}
