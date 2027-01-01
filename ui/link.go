package ui

// Link is clickable text in the accent colour, underlined while the pointer
// is over it.
//
// Call Draw from the View's Draw and Event from its Event. A click, or Enter
// or Space once it has the keyboard, calls OnClick (nil: nothing happens).
type Link struct {
	Text     string
	OnClick  func()
	Disabled bool

	room    int32 // widest the text is drawn, in pixels; 0 for all of it
	app     *App
	rect    Rect
	focused bool
	kbOn    bool // had the Tab focus last frame
}

// Draw draws the link at x, y (ControlH tall) and returns its width.
func (l *Link) Draw(c *Canvas, x, y int32) int32 {
	a := c.a
	l.app = a
	th := a.theme
	h := a.uy(a.metrics().ControlH)
	text := l.Text // the node keeps all of it
	if l.room > 0 {
		text = c.Ellipsize(text, l.room, 13, false)
	}
	w := c.TextWidth(text, 13, false)
	l.rect = Rect{x, y, w, h}
	if !l.Disabled {
		a.kbStop(l, l.rect, nil, &l.focused, &l.kbOn)
	}
	a.note(Node{Role: RoleLink, Name: l.Text, R: l.rect, Focused: l.kbOn && !l.Disabled, Disabled: l.Disabled, Invoke: func() {
		if l.OnClick != nil {
			l.OnClick()
		}
	}})
	col := th.Accent
	hover := !l.Disabled && c.Hovered(l.rect)
	if l.Disabled {
		col = th.Faint
	} else if hover {
		col = lighten(th.Accent, 0.15)
		a.win.cursor = CursorHand
	}
	lh := c.LineHeight(13, false)
	ty := y + (h-lh)/2
	c.Text(text, x, ty, 13, false, col)
	if hover || l.focused && !l.Disabled {
		a.underline(Rect{x, ty + lh, w, a.hair()}, ty, col)
	}
	return w
}

// Event handles a click and the keys; it reports whether it used the event.
func (l *Link) Event(e Event) bool {
	a := l.app
	if a == nil || l.Disabled {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		r := l.rect
		in := e.X >= r.X && e.X < r.X+r.W && e.Y >= r.Y && e.Y < r.Y+r.H
		l.focused = in
		if in && e.Button == 1 {
			l.fire()
			return true
		}
	case EventKey:
		if !l.focused || a.popup != nil {
			return false
		}
		if e.Key != scSpace && e.Key != scReturn && e.Key != scKPEnter {
			return false
		}
		l.fire()
		return true
	}
	return false
}

func (l *Link) fire() {
	if l.OnClick != nil {
		l.OnClick()
	}
	if l.app != nil {
		l.app.dirty = true
	}
}
