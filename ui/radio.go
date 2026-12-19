package ui

// Radio is a vertical group of round buttons of which one is chosen.
// Selected is -1 when none is.
//
// Call Draw from the View's Draw and Event from its Event. The group is one
// Tab stop: once it has the keyboard, Up and Left choose the item before the
// current one, Down and Right the one after it (no wrapping).
type Radio struct {
	Items    []string
	Selected int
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
	r.rowH = a.px(th.ControlH)
	h := r.rowH * int32(len(r.Items))
	r.rect = Rect{x, y, w, h}
	if !r.Disabled && len(r.Items) > 0 {
		on := a.stop(r.rect, nil, nil)
		if on {
			r.focused = true
		} else if r.kbOn {
			r.focused = false
		}
		r.kbOn = on
	}
	s := a.px(18)
	for i, it := range r.Items {
		ry := y + int32(i)*r.rowH
		by := ry + (r.rowH-s)/2
		row := Rect{x, ry, w, r.rowH}
		on := i == r.Selected
		border, inside, tcol := th.Line, th.Field, th.Text
		switch {
		case r.Disabled:
			border, tcol = th.Disabled, th.Faint
			if on {
				border = th.Faint
			}
		case on:
			border = th.Accent
			if c.Hovered(row) {
				border = th.Text
			}
		case c.Hovered(row):
			border = th.Muted
		}
		// the focus ring goes round the chosen item, or the first if none
		if r.focused && (on || (r.Selected < 0 && i == 0)) {
			g := a.px(2)
			a.round(x-g, by-g, s+2*g, s+2*g, (s+2*g)/2, th.Accent)
		}
		a.outline(x, by, s, s, s/2, a.px(1.5), border, inside)
		if on {
			d := a.px(8)
			dot := th.Accent
			if r.Disabled {
				dot = th.Faint
			}
			a.round(x+(s-d)/2, by+(s-d)/2, d, d, d/2, dot)
		}
		gap := a.px(10)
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
