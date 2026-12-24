package ui

// ScrollView is a viewport onto content taller than itself. Sizes are device
// pixels, as in Table.
//
// Call Draw from the View's Draw, draw the content in the rectangle it
// returns, then call End. Widgets scrolled out of the viewport are clipped,
// and Canvas.OnClick ignores the clipped part. Widgets that take their own
// events (Spin, Combo and the like) don't know about the clip, so pass them
// mouse events only where Visible says the pointer is in the viewport.
//
// The wheel scrolls it over the viewport. Once it has the Tab focus, Up, Down,
// PageUp, PageDown, Home and End do.
type ScrollView struct {
	ContentH int32 // height of the content, in device pixels (the Rect unit)
	Top      int32 // how far the content is scrolled up

	app     *App
	rect    Rect
	focused bool
	kbOn    bool // had the Tab focus last frame
}

// maxTop is the furthest the content scrolls.
func (s *ScrollView) maxTop() int32 { return max(s.ContentH-s.rect.H, 0) }

func (s *ScrollView) clamp() { s.Top = max(0, min(s.Top, s.maxTop())) }

// ScrollTo scrolls the least that brings the span y to y+h into view; y is
// measured from the top of the content.
func (s *ScrollView) ScrollTo(y, h int32) {
	if y < s.Top || h >= s.rect.H {
		s.Top = y
	} else if y+h > s.Top+s.rect.H {
		s.Top = y + h - s.rect.H
	}
	s.clamp()
	if s.app != nil {
		s.app.dirty = true
	}
}

// Visible reports whether the point x, y is inside the viewport.
func (s *ScrollView) Visible(x, y int32) bool {
	r := s.rect
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Draw starts the view in r, clipping to it, and returns the content's
// rectangle: ContentH high, scrolled up by Top, narrower by the scroll bar
// when there is one. End finishes it.
func (s *ScrollView) Draw(c *Canvas, r Rect) Rect {
	a := c.a
	s.app, s.rect = a, r
	s.clamp()
	on := a.stop(s, r, nil, nil)
	if on {
		s.focused = true
	} else if s.kbOn {
		s.focused = false
	}
	s.kbOn = on
	c.PushClip(r)
	w := r.W
	if s.ContentH > r.H {
		w = max(w-a.either(10, cellW), 0)
	}
	return Rect{r.X, r.Y - s.Top, w, s.ContentH}
}

// End draws the scroll bar and the focus mark, and ends the clip Draw began.
func (s *ScrollView) End(c *Canvas) {
	a := c.a
	r := s.rect
	c.Scrollbar(r.X+r.W-a.either(6, cellW), r.Y, r.H, int(s.Top), int(r.H), int(s.ContentH))
	c.PopClip()
	if s.focused {
		b := max(a.px(1), 1)
		for _, e := range []Rect{{r.X, r.Y, r.W, b}, {r.X, r.Y + r.H - b, r.W, b}, {r.X, r.Y, b, r.H}, {r.X + r.W - b, r.Y, b, r.H}} {
			c.Fill(e, a.theme.Accent)
		}
	}
}

func (s *ScrollView) scrollBy(d int32) {
	old := s.Top
	s.Top += d
	s.clamp()
	if s.Top != old && s.app != nil {
		s.app.dirty = true
	}
}

// Event handles the wheel and the keys; it reports whether it used the event.
func (s *ScrollView) Event(e Event) bool {
	a := s.app
	if a == nil {
		return false
	}
	line, page := a.either(40, 3*cellH), max(s.rect.H*9/10, 1)
	switch e.Kind {
	case EventWheel:
		if a.popup != nil || !s.Visible(e.X, e.Y) || e.Wheel == 0 || s.maxTop() == 0 {
			return false
		}
		s.scrollBy(-e.Wheel * a.either(48, 3*cellH))
		return true
	case EventKey:
		if !s.focused || a.popup != nil {
			return false
		}
		switch e.Key {
		case scUp:
			s.scrollBy(-line)
		case scDown:
			s.scrollBy(line)
		case scPageUp:
			s.scrollBy(-page)
		case scPageDown:
			s.scrollBy(page)
		case scHome:
			s.Top = 0
			a.dirty = true
		case scEnd:
			s.Top = s.maxTop()
			a.dirty = true
		default:
			return false
		}
		return true
	}
	return false
}
