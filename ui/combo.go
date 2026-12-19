package ui

const (
	scSpace = 44
	scF4    = 61
)

// Combo is a drop-down list: a closed box showing the chosen item that opens
// a list of Items under it. Selected is -1 when nothing is chosen, which
// shows Placeholder.
//
// Call Draw from the View's Draw and Event from its Event. Clicking the box,
// or Enter, Space, F4 or Alt+Down once it has the keyboard, opens the list;
// Up, Down, Home and End change the item without opening it.
type Combo struct {
	Items       []string
	Selected    int
	Placeholder string
	Disabled    bool
	OnChange    func(i int) // the user (or Select) chose item i

	app     *App
	rect    Rect
	focused bool
	kbOn    bool // had the Tab focus last frame
}

// Select chooses item i; -1 clears the choice.
func (cb *Combo) Select(i int) {
	if i < -1 || i >= len(cb.Items) || i == cb.Selected {
		return
	}
	cb.Selected = i
	if cb.OnChange != nil {
		cb.OnChange(i)
	}
	if cb.app != nil {
		cb.app.dirty = true
	}
}

// Draw draws the box at x, y, w wide (ControlH tall) and returns its width.
func (cb *Combo) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	cb.app = a
	th := a.theme
	h := a.px(th.ControlH)
	cb.rect = Rect{x, y, w, h}
	if !cb.Disabled && len(cb.Items) > 0 {
		on := a.stop(cb.rect, cb.open, nil)
		if on {
			cb.focused = true
		} else if cb.kbOn {
			cb.focused = false
		}
		cb.kbOn = on
	}
	open := a.popup != nil && a.popup.owner == nil && cb.isOpen()
	border, tcol := th.Line, th.Text
	switch {
	case cb.Disabled:
		border, tcol = th.Disabled, th.Faint
	case open || cb.focused:
		border = th.Accent
	case c.Hovered(cb.rect):
		border = th.Muted
	}
	a.outline(x, y, w, h, a.px(6), a.px(1), border, th.Field)
	label, lcol := cb.Placeholder, th.Faint
	if cb.Selected >= 0 && cb.Selected < len(cb.Items) {
		label, lcol = cb.Items[cb.Selected], tcol
	}
	room := w - a.px(12) - a.px(28)
	c.Text(c.Ellipsize(label, room, 13, false), x+a.px(12), y+(h-c.LineHeight(13, false))/2, 13, false, lcol)
	ac := th.Muted
	if cb.Disabled {
		ac = th.Faint
	}
	c.Text("▼", x+w-a.px(22), y+(h-c.LineHeight(9, false))/2, 9, false, ac)
	return w
}

// isOpen reports whether the open popup is this box's list.
func (cb *Combo) isOpen() bool {
	p := cb.app.popup
	return p != nil && p.x == cb.rect.X && p.w == cb.rect.W && p.y == cb.listY()
}

func (cb *Combo) listY() int32 { return cb.rect.Y + cb.rect.H + cb.app.px(2) }

func (cb *Combo) open() {
	a := cb.app
	// openPopup puts the list 36px under the y it is given.
	a.openPopup(cb.rect.X, cb.listY()-a.px(36), cb.rect.W, cb.Items, cb.Selected, func(i int) {
		cb.Select(i)
		cb.focused = true
	})
}

// Event handles a click on the box and the keys; it reports whether it used
// the event.
func (cb *Combo) Event(e Event) bool {
	a := cb.app
	if a == nil || cb.Disabled {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := e.X >= cb.rect.X && e.X < cb.rect.X+cb.rect.W && e.Y >= cb.rect.Y && e.Y < cb.rect.Y+cb.rect.H
		cb.focused = in
		if in && e.Button == 1 && len(cb.Items) > 0 {
			cb.open()
			return true
		}
	case EventKey:
		if !cb.focused || a.popup != nil || len(cb.Items) == 0 {
			return false
		}
		n := len(cb.Items)
		switch {
		case e.Key == scReturn, e.Key == scKPEnter, e.Key == scSpace, e.Key == scF4, e.Alt && e.Key == scDown:
			cb.open()
		case e.Key == scDown:
			cb.Select(min(cb.Selected+1, n-1))
		case e.Key == scUp:
			cb.Select(max(cb.Selected-1, 0))
		case e.Key == scHome:
			cb.Select(0)
		case e.Key == scEnd:
			cb.Select(n - 1)
		default:
			return false
		}
		return true
	}
	return false
}
