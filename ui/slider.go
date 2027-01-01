package ui

import (
	"math"
	"strconv"
)

// Slider picks a number between Min and Max by dragging a thumb along a
// track. With Max not above Min (the zero value) Value stays at Min and the
// thumb sits at the start. Step, when above zero, is what Value snaps to (counted from Min).
//
// Call Draw from the View's Draw and Event from its Event. Once it has the
// keyboard, Left and Right move by Step (1% of the range if Step is 0),
// PageUp and PageDown by ten times that, Home and End go to Min and Max.
type Slider struct {
	Min, Max, Step float64
	Value          float64
	Disabled       bool
	OnChange       func(v float64) // the user (or Set) changed Value

	app      *App
	rect     Rect
	focused  bool
	kbOn     bool // had the Tab focus last frame
	dragging bool
}

// Set makes v the value, snapped to Step and kept within Min and Max.
func (s *Slider) Set(v float64) {
	if s.Step > 0 {
		v = s.Min + math.Round((v-s.Min)/s.Step)*s.Step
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

// frac is Value as a position along the track, 0 to 1.
func (s *Slider) frac() float64 {
	if s.Max <= s.Min {
		return 0
	}
	return math.Max(0, math.Min((s.Value-s.Min)/(s.Max-s.Min), 1))
}

// Draw draws the slider at x, y, w wide and returns its height.
func (s *Slider) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	s.app = a
	th := a.theme
	h := a.uy(a.metrics().ControlH)
	s.rect = Rect{x, y, w, h}
	if !s.Disabled {
		a.kbStop(s, s.rect, nil, &s.focused, &s.kbOn)
	}
	var set func(float64)
	if !s.Disabled {
		set = s.Set
	}
	a.note(Node{set: set, Role: RoleSlider, Value: strconv.FormatFloat(s.Value, 'f', -1, 64), Min: s.Min, Max: s.Max, R: s.rect, Focused: s.kbOn && !s.Disabled, Disabled: s.Disabled})
	d := a.ux(a.metrics().ThumbW)
	th4 := a.deco(4)
	ty := y + (h-th4)/2
	cx := x + d/2 + int32(s.frac()*float64(w-d)+.5)
	track, fill, border, inside := th.Line, th.Accent, th.Accent, th.Field
	switch {
	case s.Disabled:
		track, fill, border = th.Disabled, th.Faint, th.Faint
	case s.dragging || c.Hovered(s.rect):
		inside = th.Accent
	}
	a.slider(Rect{x, ty, w, th4}, Rect{cx - d/2, y + (h-d)/2, d, d}, track, fill, border, inside, s.kbOn)
	return h
}

// setAt sets the value from pixel x on the track.
func (s *Slider) setAt(x int32) {
	d := s.app.ux(s.app.metrics().ThumbW)
	span := float64(s.rect.W - d)
	if span <= 0 {
		return
	}
	f := math.Max(0, math.Min(float64(x-s.rect.X-d/2)/span, 1))
	s.Set(s.Min + f*(s.Max-s.Min))
}

// Event handles pressing and dragging on the track and the keys; it reports
// whether it used the event.
func (s *Slider) Event(e Event) bool {
	a := s.app
	if a == nil || s.Disabled {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := e.X >= s.rect.X && e.X < s.rect.X+s.rect.W && e.Y >= s.rect.Y && e.Y < s.rect.Y+s.rect.H
		s.focused = in
		if in && e.Button == 1 {
			s.dragging = true
			s.setAt(e.X)
			return true
		}
	case EventMouseMove:
		if s.dragging {
			s.setAt(e.X)
			return true
		}
	case EventMouseUp:
		if s.dragging && e.Button == 1 {
			s.dragging = false
			return true
		}
	case EventKey:
		if !s.focused || a.popup != nil {
			return false
		}
		step := s.Step
		if step <= 0 {
			step = (s.Max - s.Min) / 100
		}
		switch e.Key {
		case scRight:
			s.Set(s.Value + step)
		case scLeft:
			s.Set(s.Value - step)
		case scPageUp:
			s.Set(s.Value + 10*step)
		case scPageDown:
			s.Set(s.Value - 10*step)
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
