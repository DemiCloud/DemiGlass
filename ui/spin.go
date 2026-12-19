package ui

import (
	"math"
	"strconv"
)

// Spin is a number box with an up and a down arrow on its right. Value stays
// within Min and Max and is shown with Decimals digits after the point; Step
// is what an arrow click or the wheel adds (1 if Step is 0).
//
// Call Draw from the View's Draw and Event from its Event. Once it has the
// keyboard, Up and Down move by Step, PageUp and PageDown by ten times that,
// Home and End go to Min and Max.
type Spin struct {
	Min, Max, Step float64
	Value          float64
	Decimals       int
	Disabled       bool
	OnChange       func(v float64) // the user (or Set) changed Value

	app     *App
	rect    Rect
	focused bool
	kbOn    bool // had the Tab focus last frame
}

// Set makes v the value, rounded to Decimals and kept within Min and Max.
func (s *Spin) Set(v float64) {
	if p := math.Pow10(max(s.Decimals, 0)); !math.IsInf(p, 0) {
		v = math.Round(v*p) / p
	}
	v = math.Max(s.Min, math.Min(v, math.Max(s.Min, s.Max)))
	if v == s.Value {
		return
	}
	s.Value = v
	if s.OnChange != nil {
		s.OnChange(v)
	}
	if s.app != nil {
		s.app.dirty = true
	}
}

func (s *Spin) step() float64 {
	if s.Step > 0 {
		return s.Step
	}
	return 1
}

// arrowsW is the width of the arrow column.
func (s *Spin) arrowsW() int32 { return min(s.app.px(20), s.rect.W/2) }

// Draw draws the box at x, y, w wide (ControlH tall) and returns its width.
func (s *Spin) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	s.app = a
	th := a.theme
	h := a.px(th.ControlH)
	s.rect = Rect{x, y, w, h}
	if !s.Disabled {
		on := a.stop(s.rect, nil, nil)
		if on {
			s.focused = true
		} else if s.kbOn {
			s.focused = false
		}
		s.kbOn = on
	}
	border, tcol, acol := th.Line, th.Text, th.Muted
	switch {
	case s.Disabled:
		border, tcol, acol = th.Disabled, th.Faint, th.Faint
	case s.focused:
		border = th.Accent
	case c.Hovered(s.rect):
		border = th.Muted
	}
	a.outline(x, y, w, h, a.px(6), a.px(1), border, th.Field)

	aw := s.arrowsW()
	ax := x + w - aw
	up, down := Rect{ax, y + 1, aw - 1, h / 2}, Rect{ax, y + h/2, aw - 1, h - h/2 - 1}
	c.Fill(Rect{ax - 1, y + a.px(4), 1, max(h-2*a.px(4), 0)}, th.Line)
	for i, r := range []Rect{up, down} {
		if !s.Disabled && c.Hovered(r) {
			c.Fill(r, th.SurfaceHover)
		}
		g, lh := "▲", c.LineHeight(7, false)
		if i == 1 {
			g = "▼"
		}
		c.Text(g, r.X+(r.W-c.TextWidth(g, 7, false))/2, r.Y+(r.H-lh)/2, 7, false, acol)
	}

	txt := strconv.FormatFloat(s.Value, 'f', max(s.Decimals, 0), 64)
	pad := a.px(10)
	txt = c.Ellipsize(txt, w-aw-2*pad, 13, false)
	c.Text(txt, x+pad, y+(h-c.LineHeight(13, false))/2, 13, false, tcol)
	return w
}

func (s *Spin) inRect(x, y int32) bool {
	r := s.rect
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Event handles clicks on the arrows, the wheel and the keys; it reports
// whether it used the event.
func (s *Spin) Event(e Event) bool {
	a := s.app
	if a == nil || s.Disabled {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := s.inRect(e.X, e.Y)
		s.focused = in
		if !in || e.Button != 1 {
			return false
		}
		if e.X >= s.rect.X+s.rect.W-s.arrowsW() {
			if e.Y < s.rect.Y+s.rect.H/2 {
				s.Set(s.Value + s.step())
			} else {
				s.Set(s.Value - s.step())
			}
		}
		return true
	case EventWheel:
		if a.popup != nil || !s.inRect(e.X, e.Y) || e.Wheel == 0 {
			return false
		}
		if e.Wheel > 0 {
			s.Set(s.Value + s.step())
		} else {
			s.Set(s.Value - s.step())
		}
		return true
	case EventKey:
		if !s.focused || a.popup != nil {
			return false
		}
		switch e.Key {
		case scUp:
			s.Set(s.Value + s.step())
		case scDown:
			s.Set(s.Value - s.step())
		case scPageUp:
			s.Set(s.Value + 10*s.step())
		case scPageDown:
			s.Set(s.Value - 10*s.step())
		case scHome:
			s.Set(s.Min)
		case scEnd:
			s.Set(s.Max)
		default:
			return false
		}
		return true
	}
	return false
}
