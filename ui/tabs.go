package ui

// Tabs is a strip of page tabs. The app owns the pages: it draws the one at
// Selected inside the rectangle Draw returns, and passes events to Event.
//
//	body := t.Draw(c, r)
//	switch t.Selected { case 0: ... }
//
// Ctrl+Tab and Ctrl+Shift+Tab (also Ctrl+PageDown and Ctrl+PageUp) change
// tab from anywhere; Left, Right, Home and End do once a tab was clicked.
// Tabs that do not fit share the width and cut their titles short.
type Tabs struct {
	Titles   []string
	Selected int
	OnChange func(i int) // the user (or Select) changed the tab

	app     *App
	rects   []Rect
	bar     Rect
	focused bool
	kbOn    bool // had the Tab focus last frame
}

// Select makes tab i the current one.
func (t *Tabs) Select(i int) {
	if i < 0 || i >= len(t.Titles) || i == t.Selected {
		return
	}
	t.Selected = i
	if t.OnChange != nil {
		t.OnChange(i)
	}
	if t.app != nil {
		t.app.dirty = true
	}
}

// Draw draws the strip along the top of r and returns the rest of r, where
// the current page goes.
func (t *Tabs) Draw(c *Canvas, r Rect) Rect {
	a := c.a
	t.app = a
	th := a.theme
	h := a.px(30)
	t.bar = Rect{r.X, r.Y, r.W, h}
	if len(t.Titles) > 0 {
		t.Selected = min(max(t.Selected, 0), len(t.Titles)-1)
	}
	pad := a.px(14)
	want := make([]int32, len(t.Titles))
	var total int32
	for i, s := range t.Titles {
		want[i] = max(c.TextWidth(s, 13, false)+2*pad, a.px(80))
		total += want[i]
	}
	t.rects = t.rects[:0]
	x := r.X
	for i := range t.Titles {
		w := want[i]
		if total > r.W { // share the width, but keep each tab usable
			w = max(int32(int64(w)*int64(r.W)/int64(total)), min(a.px(48), want[i]))
		}
		w = max(min(w, r.X+r.W-x), 0) // never past the edge
		t.rects = append(t.rects, Rect{x, r.Y, w, h})
		x += w
	}

	if len(t.Titles) > 0 {
		on := a.stop(t.bar, nil, nil)
		if on {
			t.focused = true
		} else if t.kbOn {
			t.focused = false
		}
		t.kbOn = on
	}
	c.Fill(t.bar, th.Bar)
	c.Fill(Rect{r.X, r.Y + h - 1, r.W, 1}, th.Line)
	for i, s := range t.Titles {
		tr := t.rects[i]
		if tr.X >= r.X+r.W {
			break
		}
		col := th.Muted
		switch {
		case i == t.Selected:
			c.Fill(tr, th.Background)
			c.Fill(Rect{tr.X, tr.Y, 1, tr.H}, th.Line)
			c.Fill(Rect{tr.X + tr.W - 1, tr.Y, 1, tr.H}, th.Line)
			c.Fill(Rect{tr.X, tr.Y, tr.W, a.px(2)}, th.Accent)
			if t.focused {
				c.Fill(Rect{tr.X, tr.Y + tr.H - a.px(2), tr.W, a.px(2)}, th.Accent)
			}
			col = th.Text
		case c.Hovered(tr):
			c.Fill(Rect{tr.X, tr.Y, tr.W, tr.H - 1}, th.SurfaceHover)
			col = th.Text
		}
		s = c.Ellipsize(s, tr.W-2*pad, 13, false)
		c.Text(s, tr.X+pad, tr.Y+(h-c.LineHeight(13, false))/2+a.px(1), 13, false, col)
	}
	return Rect{r.X, r.Y + h, r.W, r.H - h}
}

// Event handles a mouse press on a tab and the tab keys; it reports whether
// it used the event.
func (t *Tabs) Event(e Event) bool {
	if t.app == nil || len(t.Titles) == 0 {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if t.app.popup != nil {
			return false
		}
		inBar := e.X >= t.bar.X && e.X < t.bar.X+t.bar.W && e.Y >= t.bar.Y && e.Y < t.bar.Y+t.bar.H
		t.focused = inBar
		if !inBar || e.Button != 1 {
			return false
		}
		for i, r := range t.rects {
			if e.X >= r.X && e.X < r.X+r.W {
				t.Select(i)
				break
			}
		}
		return true
	case EventKey:
		if t.app.popup != nil {
			return false
		}
		n := len(t.Titles)
		switch {
		case e.Ctrl && e.Key == scTab && !e.Shift, e.Ctrl && e.Key == scPageDown:
			t.Select((t.Selected + 1) % n)
		case e.Ctrl && e.Key == scTab, e.Ctrl && e.Key == scPageUp:
			t.Select((t.Selected + n - 1) % n)
		case !t.focused:
			return false
		case e.Key == scRight:
			t.Select(min(t.Selected+1, n-1))
		case e.Key == scLeft:
			t.Select(max(t.Selected-1, 0))
		case e.Key == scHome:
			t.Select(0)
		case e.Key == scEnd:
			t.Select(n - 1)
		default:
			return false
		}
		return true
	}
	return false
}
