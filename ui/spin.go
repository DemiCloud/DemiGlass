package ui

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Spin is a number box with an up and a down arrow on its right. Value stays
// within Min and Max and is shown with Decimals digits after the point; Step
// is what an arrow click or the wheel adds (1 if Step is 0).
//
// Call Draw from the View's Draw and Event from its Event. Once it has the
// keyboard, Up and Down move by Step, PageUp and PageDown by ten times that,
// Home and End go to Min and Max. Clicking the text, or typing a digit, edits
// it: digits, '-' (first character, only if Min is below zero), '.' (only if
// Decimals is above zero) and Backspace type, anything else is ignored; Enter
// commits (clamped and rounded as Set does), Esc cancels.
//
// Pressing on the text and dragging sideways scrubs the value like an
// invisible slider: one Step per six logical pixels, ten times as fast with
// Shift held. The drag goes on if the pointer leaves the box. A press that
// does not move starts editing.
// With Max not above Min (the zero value) Value stays at Min.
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

	editing bool   // the text is being typed
	buf     string // what has been typed
	fresh   bool   // buf is untouched: the next character replaces it

	pressed bool  // the left button went down on the text and is still down
	scrub   bool  // the press has moved far enough to be a scrub
	pressX  int32 // where the press started
	lastX   int32 // the pointer's x at the last scrub update
	acc     int32 // sideways pixels not yet turned into steps
}

// Scrub sizes in logical pixels: the move that starts a scrub, and the move
// that is one Step.
const (
	spinScrubStart = 3
	spinScrubStep  = 6
)

// accepts reports whether r may be typed after cur.
func (s *Spin) accepts(r rune, cur string) bool {
	switch {
	case r >= '0' && r <= '9':
		return true
	case r == '-':
		return cur == "" && s.Min < 0
	case r == '.':
		return s.Decimals > 0 && !strings.Contains(cur, ".")
	}
	return false
}

// textRect is the part of the box left of the arrows.
func (s *Spin) textRect() Rect {
	r := s.rect
	r.W -= s.arrowsW()
	return r
}

func spinAbs(n int32) int32 {
	if n < 0 {
		return -n
	}
	return n
}

// begin starts typing, with the current text selected.
func (s *Spin) begin() {
	s.editing, s.fresh = true, true
	s.buf = strconv.FormatFloat(s.Value, 'f', max(s.Decimals, 0), 64)
	s.app.dirty = true
}

// commit ends typing, taking the text as the value if it is a number.
func (s *Spin) commit() {
	if !s.editing {
		return
	}
	s.editing = false
	s.app.dirty = true
	if v, err := strconv.ParseFloat(s.buf, 64); err == nil && !s.fresh {
		s.Set(v)
	}
}

// Set makes v the value, rounded to Decimals and kept within Min and Max.
func (s *Spin) Set(v float64) {
	s.editing = false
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
func (s *Spin) arrowsW() int32 { return min(s.app.either(20, 2*cellW), s.rect.W/2) }

// upHit reports whether a press at x, y in the arrow column raises the value:
// the top half in a window, the left cell in a terminal, where one row has
// no halves.
func (s *Spin) upHit(x, y int32) bool {
	if s.app.rd.cell {
		return x < s.rect.X+s.rect.W-s.arrowsW()/2
	}
	return y < s.rect.Y+s.rect.H/2
}

// Draw draws the box at x, y, w wide (ControlH tall) and returns its width.
func (s *Spin) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	s.app = a
	th := a.theme
	h := a.uy(a.metrics().ControlH)
	s.rect = Rect{x, y, w, h}
	if !s.Disabled {
		a.kbStop(s, s.rect, nil, &s.focused, &s.kbOn)
	}
	if !s.focused || s.Disabled {
		s.editing = false
	}
	if !s.Disabled && a.popup == nil && (s.scrub || !s.editing && c.Hovered(s.textRect())) {
		a.win.cursor = CursorResizeH
	}
	txt := strconv.FormatFloat(s.Value, 'f', max(s.Decimals, 0), 64)
	if s.editing {
		txt = s.buf
	}
	node := Node{Role: RoleEdit, Value: txt, R: s.rect, Focused: s.kbOn && !s.Disabled, Disabled: s.Disabled}
	if s.editing { // the caret stays at the end; a fresh value is all selected
		node.text, node.caret = true, utf8.RuneCountInString(txt)
		node.from, node.to = node.caret, node.caret
		if s.fresh {
			node.from = 0
		}
	}
	a.note(node)
	border, tcol, acol := a.controlLine(), th.Text, th.Muted
	switch {
	case s.Disabled:
		border, tcol, acol = th.Disabled, th.Faint, th.Faint
	case s.focused:
		border = th.Accent
	case c.Hovered(s.rect):
		border = th.Muted
	}
	a.border(x, y, w, h, a.deco(6), a.hair(), border, th.Field, s.focused && !s.Disabled)

	aw := s.arrowsW()
	ax := x + w - aw
	up, down := Rect{ax, y + 1, aw - 1, h / 2}, Rect{ax, y + h/2, aw - 1, h - h/2 - 1}
	if a.rd.cell { // side by side: ▴ raises, ▾ lowers
		up, down = Rect{ax, y, aw / 2, h}, Rect{ax + aw/2, y, aw - aw/2, h}
	}
	c.Fill(Rect{ax - 1, y + a.px(4), 1, max(h-2*a.px(4), 0)}, th.Line)
	for i, r := range []Rect{up, down} {
		if !s.Disabled && c.Hovered(r) {
			c.Fill(r, th.SurfaceHover)
		}
		g, lh := "▲", c.LineHeight(7, false)
		if i == 1 {
			g = "▼"
		}
		if a.rd.cell {
			g = [2]string{"▴", "▾"}[i]
		}
		c.Text(g, r.X+(r.W-c.TextWidth(g, 7, false))/2, r.Y+(r.H-lh)/2, 7, false, acol)
	}

	pad := a.px(10)
	txt = c.Ellipsize(txt, w-aw-2*pad, 13, false)
	lh := c.LineHeight(13, false)
	ty := y + (h-lh)/2
	tw := c.TextWidth(txt, 13, false)
	if s.editing && s.fresh {
		c.Fill(Rect{x + pad, ty, tw, lh}, th.Highlight)
	}
	c.Text(txt, x+pad, ty, 13, false, tcol)
	if s.editing && !s.fresh {
		c.Fill(Rect{x + pad + tw, ty, max(a.px(1), 1), lh}, tcol)
	}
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
		if !in {
			s.commit()
		}
		if !in || e.Button != 1 {
			return false
		}
		if e.X < s.rect.X+s.rect.W-s.arrowsW() {
			s.pressed, s.scrub, s.pressX, s.lastX, s.acc = true, false, e.X, e.X, 0
		} else {
			if s.upHit(e.X, e.Y) {
				s.Set(s.Value + s.step())
			} else {
				s.Set(s.Value - s.step())
			}
		}
		return true
	case EventMouseMove:
		if !s.pressed {
			return false
		}
		if !s.scrub {
			if spinAbs(e.X-s.pressX) < a.px(spinScrubStart) {
				return true
			}
			s.scrub = true
			s.editing = false
		}
		s.acc += e.X - s.lastX
		s.lastX = e.X
		unit := a.px(spinScrubStep)
		if n := s.acc / unit; n != 0 {
			s.acc -= n * unit
			k := float64(n) * s.step()
			if shiftHeld {
				k *= 10
			}
			s.Set(s.Value + k)
		}
		a.dirty = true
		return true
	case EventMouseUp:
		if !s.pressed || e.Button != 1 {
			return false
		}
		s.pressed = false
		if !s.scrub && !s.editing {
			s.begin()
		}
		s.scrub = false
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
	case EventText:
		if !s.focused || a.popup != nil {
			return false
		}
		ok := false
		for _, r := range e.Text {
			cur := s.buf
			if !s.editing || s.fresh {
				cur = ""
			}
			if !s.accepts(r, cur) {
				continue
			}
			if !s.editing {
				s.begin()
			}
			if s.fresh {
				s.buf, s.fresh = "", false
			}
			s.buf += string(r)
			ok = true
		}
		if ok {
			a.dirty = true
		}
		return ok
	case EventKey:
		if !s.focused || a.popup != nil {
			return false
		}
		if s.editing {
			switch e.Key {
			case scReturn, scKPEnter:
				s.commit()
				return true
			case scEscape:
				s.editing = false
				a.dirty = true
				return true
			case scBackspace:
				if s.fresh {
					s.buf, s.fresh = "", false
				} else if s.buf != "" {
					s.buf = s.buf[:len(s.buf)-1]
				}
				a.dirty = true
				return true
			}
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
