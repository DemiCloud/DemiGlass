package ui

// Switch is an on/off toggle drawn as a pill with a round knob, with Label to
// its right.
//
// Call Draw from the View's Draw and Event from its Event. A click, or Space
// or Enter once it has the keyboard, toggles it.
type Switch struct {
	Label    string
	On       bool
	Disabled bool
	OnChange func(on bool) // the user (or Set) changed On

	app     *App
	rect    Rect
	focused bool
	kbOn    bool // had the Tab focus last frame
}

// Set turns the switch on or off.
func (s *Switch) Set(on bool) {
	if on == s.On {
		return
	}
	s.On = on
	if s.OnChange != nil {
		s.OnChange(on)
	}
	if s.app != nil {
		s.app.dirty = true
	}
}

// Draw draws the switch at x, y (ControlH tall) and returns its width.
func (s *Switch) Draw(c *Canvas, x, y int32) int32 {
	a := c.a
	s.app = a
	th := a.theme
	h := a.uy(a.metrics().ControlH)
	tw, th2 := a.px(36), a.px(20)
	w := tw
	if s.Label != "" {
		w += a.px(10) + c.TextWidth(s.Label, 13, false)
	}
	s.rect = Rect{x, y, w, h}
	if !s.Disabled {
		on := a.stop(s, s.rect, nil, nil)
		if on {
			s.focused = true
		} else if s.kbOn {
			s.focused = false
		}
		s.kbOn = on
	}
	ty := y + (h-th2)/2
	track, knob, tcol := th.Line, th.Muted, th.Text
	switch {
	case s.Disabled:
		track, knob, tcol = th.Disabled, th.Faint, th.Faint
		if s.On {
			track = th.Faint
			knob = th.Surface
		}
	case s.On:
		track, knob = th.Accent, RGBA{255, 255, 255, 255}
		if c.Hovered(s.rect) {
			track = lighten(th.Accent, 0.15)
		}
	case c.Hovered(s.rect):
		track, knob = th.Muted, th.Surface
	}
	if s.kbOn && !s.Disabled {
		g := a.px(2)
		a.round(x-g, ty-g, tw+2*g, th2+2*g, (th2+2*g)/2, th.Accent)
		a.round(x, ty, tw, th2, th2/2, th.Background)
	}
	a.round(x, ty, tw, th2, th2/2, track)
	d := th2 - 2*a.px(3)
	kx := x + a.px(3)
	if s.On {
		kx = x + tw - a.px(3) - d
	}
	a.round(kx, ty+a.px(3), d, d, d/2, knob)
	if s.Label != "" {
		c.Text(s.Label, x+tw+a.px(10), y+(h-c.LineHeight(13, false))/2, 13, false, tcol)
	}
	return w
}

// Event handles a click on the switch and the keys; it reports whether it
// used the event.
func (s *Switch) Event(e Event) bool {
	a := s.app
	if a == nil || s.Disabled {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		r := s.rect
		in := e.X >= r.X && e.X < r.X+r.W && e.Y >= r.Y && e.Y < r.Y+r.H
		s.focused = in
		if in && e.Button == 1 {
			s.Set(!s.On)
			return true
		}
	case EventKey:
		if !s.focused || a.popup != nil {
			return false
		}
		if e.Key != scSpace && e.Key != scReturn && e.Key != scKPEnter {
			return false
		}
		s.Set(!s.On)
		return true
	}
	return false
}
