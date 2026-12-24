package ui

// Radio is a vertical group of round buttons of which one is chosen.
// Selected is -1 when none is.
//
// Call Draw from the View's Draw and Event from its Event. The group is one
// Tab stop: once it has the keyboard, Up and Left choose the item before the
// current one, Down and Right the one after it (no wrapping).
type Radio struct {
	Items    []string
	Selected int // the chosen item; -1 for none (the zero value is item 0)
	Disabled bool
	OnChange func(i int) // the user (or Select) chose item i

	app     *App
	rect    Rect
	rowH    int32
	focused bool
	kbOn    bool // had the Tab focus last frame
}

// Select chooses item i; -1 clears the choice.
func (r *Radio) Select(i int) {
	if i < -1 || i >= len(r.Items) || i == r.Selected {
		return
	}
	r.Selected = i
	if r.OnChange != nil {
		r.OnChange(i)
	}
	if r.app != nil {
		r.app.dirty = true
	}
}

// Draw draws the group at x, y, w wide and returns its height.
func (r *Radio) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	r.app = a
	th := a.theme
	r.rowH = a.uy(a.metrics().ControlH)
	h := r.rowH * int32(len(r.Items))
	r.rect = Rect{x, y, w, h}
	if !r.Disabled && len(r.Items) > 0 {
		on := a.stop(r, r.rect, nil, nil)
		if on {
			r.focused = true
		} else if r.kbOn {
			r.focused = false
		}
		r.kbOn = on
	}
	s := a.either(18, 3*cellW)
	gap := a.ux(a.metrics().LabelPad)
	for i, it := range r.Items {
		ry := y + int32(i)*r.rowH
		by := ry + (r.rowH-s)/2
		row := Rect{x, ry, w, r.rowH}
		on := i == r.Selected
		border, inside, tcol := a.controlLine(), th.Field, th.Text
		switch {
		case r.Disabled:
			border, tcol = th.Disabled, th.Faint
		case c.Hovered(row):
			border = th.Muted
		}
		// the focus ring goes round the chosen item, or the first if none
		focus := r.kbOn && (on || (r.Selected < 0 && i == 0))
		dot := th.Accent
		if r.Disabled {
			dot = th.Faint
		}
		box := Rect{x, by, s, s}
		if a.rd.cell { // one row, on the row of the item
			box = Rect{x, ry, s, r.rowH}
		}
		a.note(Node{Role: RoleRadio, Name: it, R: row, Focused: focus && !r.Disabled, Checked: on, Selected: on, Disabled: r.Disabled, Invoke: func() { r.Select(i) }})
		a.radioDot(box, on, border, inside, dot, focus)
		label := c.Ellipsize(it, w-s-gap, 13, false)
		c.Text(label, x+s+gap, ry+(r.rowH-c.LineHeight(13, false))/2, 13, false, tcol)
	}
	return h
}

// rowAt is the item under pixel y, or -1.
func (r *Radio) rowAt(x, y int32) int {
	if r.rowH <= 0 || x < r.rect.X || x >= r.rect.X+r.rect.W || y < r.rect.Y || y >= r.rect.Y+r.rect.H {
		return -1
	}
	return int((y - r.rect.Y) / r.rowH)
}

// Event handles a click on an item and the arrow keys; it reports whether it
// used the event.
func (r *Radio) Event(e Event) bool {
	a := r.app
	if a == nil || r.Disabled || len(r.Items) == 0 {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		i := r.rowAt(e.X, e.Y)
		r.focused = i >= 0
		if i >= 0 && e.Button == 1 {
			r.Select(i)
			return true
		}
	case EventKey:
		if !r.focused || a.popup != nil {
			return false
		}
		n := len(r.Items)
		switch e.Key {
		case scDown, scRight:
			r.Select(min(r.Selected+1, n-1))
		case scUp, scLeft:
			r.Select(max(r.Selected-1, 0))
		default:
			return false
		}
		return true
	}
	return false
}
