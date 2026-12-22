package ui

import "strconv"

// Splitter lays out two panes with a divider between them that the user can
// drag. Vertical puts the panes side by side (a vertical divider); otherwise
// A is above B. Pos is where the divider sits, as a fraction of the room
// (0.5 when 0), and is the state the user changes. MinA and MinB are the least
// room, in logical pixels, each pane keeps (80 when 0).
//
//	a, b := sp.Draw(c, r)
//
// Call Draw from the View's Draw and Event from its Event. Once it has the
// keyboard, the arrow keys along the split (Left and Right, or Up and Down)
// move the divider by 16 logical pixels. When r is too small for both
// minimums the panes share it in proportion to them.
type Splitter struct {
	Vertical   bool
	Pos        float64
	MinA, MinB int32

	app     *App
	r       Rect
	div     Rect // the divider as drawn
	avail   int32
	focused bool
	kbOn    bool // had the Tab focus last frame
	drag    bool
	grab    int32 // pointer offset into the divider when the drag began
}

// along is the long axis' start and size of r, or the cross one's.
func (s *Splitter) along(r Rect) (start, size int32) {
	if s.Vertical {
		return r.X, r.W
	}
	return r.Y, r.H
}

func (s *Splitter) pos() float64 {
	if s.Pos == 0 {
		return 0.5
	}
	return s.Pos
}

// size is pane A's size in pixels for a divider at fraction p of the room
// avail, kept within the minimums.
func (s *Splitter) size(avail int32, p float64) int32 {
	a := s.app
	minA, minB := s.MinA, s.MinB
	if minA == 0 {
		minA = 80
	}
	if minB == 0 {
		minB = 80
	}
	lo, mb := a.px(float64(minA)), a.px(float64(minB))
	if avail < lo+mb { // not room for both: share it by the minimums
		return int32(int64(avail) * int64(lo) / int64(max(lo+mb, 1)))
	}
	return max(lo, min(int32(p*float64(avail)+.5), avail-mb))
}

// Draw lays the panes out in r, draws the divider, and returns the panes.
func (s *Splitter) Draw(c *Canvas, r Rect) (Rect, Rect) {
	a := c.a
	s.app, s.r = a, r
	th := a.theme
	d := a.either(6, cellW)
	if !s.Vertical {
		d = a.either(6, cellH)
	}
	_, total := s.along(r)
	s.avail = max(total-d, 0)
	n := max(0, min(s.size(s.avail, s.pos()), s.avail))
	var pa, pb Rect
	if s.Vertical {
		pa = Rect{r.X, r.Y, n, r.H}
		s.div = Rect{r.X + n, r.Y, min(d, total), r.H}
		pb = Rect{r.X + n + d, r.Y, s.avail - n, r.H}
	} else {
		pa = Rect{r.X, r.Y, r.W, n}
		s.div = Rect{r.X, r.Y + n, r.W, min(d, total)}
		pb = Rect{r.X, r.Y + n + d, r.W, s.avail - n}
	}

	on := a.stop(s, s.div, nil, nil)
	if on {
		s.focused = true
	} else if s.kbOn {
		s.focused = false
	}
	s.kbOn = on

	a.note(Node{Role: RoleSplitter, Name: lang.Splitter, Value: strconv.Itoa(int(s.pos()*100+.5)) + "%", R: s.div, Focused: s.kbOn})
	hover := !s.drag && c.Hovered(s.div) && a.popup == nil
	if s.drag || hover {
		a.win.cursor = s.cursor()
	}
	col, active := th.Line, s.drag || hover || s.focused
	if active {
		col = th.Accent
	}
	a.divider(s.div, s.Vertical, col, active)
	return pa, pb
}

func (s *Splitter) cursor() Cursor {
	if s.Vertical {
		return CursorResizeH
	}
	return CursorResizeV
}

// setSize puts the divider n pixels from the start of the room.
func (s *Splitter) setSize(n int32) {
	if s.avail <= 0 {
		return
	}
	old := s.Pos
	s.Pos = float64(s.size(s.avail, float64(n)/float64(s.avail))) / float64(s.avail)
	if s.Pos != old {
		s.app.dirty = true
	}
}

func (s *Splitter) hit(x, y int32) bool {
	g := s.app.px(2) // a little easier to grab than it looks
	r := s.div
	if s.Vertical {
		r.X, r.W = r.X-g, r.W+2*g
	} else {
		r.Y, r.H = r.Y-g, r.H+2*g
	}
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Event handles dragging the divider and the keys; it reports whether it used
// the event.
func (s *Splitter) Event(e Event) bool {
	a := s.app
	if a == nil {
		return false
	}
	pos := func(e Event) int32 {
		if s.Vertical {
			return e.X
		}
		return e.Y
	}
	start, _ := s.along(s.r)
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := s.hit(e.X, e.Y)
		s.focused = in
		if in && e.Button == 1 {
			ds, _ := s.along(s.div)
			s.drag, s.grab = true, pos(e)-ds
			return true
		}
	case EventMouseMove:
		if s.drag {
			s.setSize(pos(e) - s.grab - start)
			return true
		}
	case EventMouseUp:
		if s.drag && e.Button == 1 {
			s.drag = false
			return true
		}
	case EventKey:
		if !s.focused || a.popup != nil {
			return false
		}
		less, more := int32(scLeft), int32(scRight)
		if !s.Vertical {
			less, more = scUp, scDown
		}
		ds, _ := s.along(s.div)
		switch e.Key {
		case less:
			s.setSize(ds - start - a.px(16))
		case more:
			s.setSize(ds - start + a.px(16))
		default:
			return false
		}
		return true
	}
	return false
}
