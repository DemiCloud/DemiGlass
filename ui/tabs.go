package ui

// Tabs is a strip of page tabs. By default the app owns the pages: it draws
// the one at Selected inside the rectangle Draw returns, and passes events to
// Event. Set Pages and Tabs does that itself.
//
//	body := t.Draw(c, r)
//	switch t.Selected { case 0: ... }
//
// Ctrl+Tab and Ctrl+Shift+Tab (also Ctrl+PageDown and Ctrl+PageUp) change
// tab from anywhere; Left, Right, Home and End do once a tab was clicked.
// Tabs that do not fit share the width and cut their titles short.
type Tabs struct {
	Titles   []string
	Selected int         // the shown tab; -1 for none (the zero value is tab 0)
	OnChange func(i int) // the user (or Select) changed the tab
	// Pages, if set, are the views of the tabs: Draw draws the one at Selected
	// in the area it returns and Event passes it the events Tabs did not use.
	// Move and dragging reorder it with Titles when the lengths match.
	Pages []View

	// Reorderable lets the user drag a tab to another place. Tabs then moves
	// the entry in Titles itself, keeps Selected on the same tab, and calls
	// OnMove(from, to) for each step so the app can move its own data (pages,
	// state) the same way: remove entry from and insert it at to.
	Reorderable bool
	OnMove      func(from, to int)

	// Mark draws a 2px accent line along the top of the selected tab. Off by
	// default: the selected tab already has the page's background.
	Mark bool
	// OnMenu is asked on a right click on tab i for the items of a context
	// menu; none shows no menu. Right click does not change the tab.
	OnMenu func(i int) []MenuItem

	dragTab int // tab being pressed (valid while armed)
	armed   bool
	dragX   int32
	moved   bool // the press became a drag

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
	h := a.uy(a.metrics().TabH)
	t.bar = Rect{r.X, r.Y, r.W, h}
	if len(t.Titles) > 0 {
		t.Selected = min(max(t.Selected, 0), len(t.Titles)-1)
	}
	pad := a.ux(a.metrics().TabPad)
	want := make([]int32, len(t.Titles))
	var total int32
	for i, s := range t.Titles {
		want[i] = max(c.TextWidth(s, 13, false)+2*pad, a.either(80, 0)) // in a terminal a tab is its title and padding
		total += want[i]
	}
	t.rects = t.rects[:0]
	x := r.X
	for i := range t.Titles {
		w := want[i]
		if total > r.W { // share the width, but keep each tab usable
			w = max(int32(int64(w)*int64(r.W)/int64(total)), min(a.px(48), want[i]))
		}
		if a.rd.cell {
			w = w / cellW * cellW // whole columns
		}
		w = max(min(w, r.X+r.W-x), 0) // never past the edge
		t.rects = append(t.rects, Rect{x, r.Y, w, h})
		x += w
	}

	if len(t.Titles) > 0 {
		on := a.stop(t, t.bar, nil, nil)
		if on {
			t.focused = true
		} else if t.kbOn {
			t.focused = false
		}
		t.kbOn = on
	}
	a.note(Node{Role: RoleTabList, R: t.bar})
	c.Fill(t.bar, th.Bar)
	c.Fill(Rect{r.X, r.Y + h - 1, r.W, 1}, th.Line)
	for i, s := range t.Titles {
		tr := t.rects[i]
		if tr.X >= r.X+r.W {
			break
		}
		i := i
		a.note(Node{Role: RoleTab, Name: s, Pos: i + 1, Of: len(t.Titles), R: tr, Focused: t.kbOn && i == t.Selected, Selected: i == t.Selected, Invoke: func() { t.Select(i) }})
		col := th.Muted
		switch {
		case i == t.Selected:
			c.Fill(tr, th.Background)
			c.Fill(Rect{tr.X, tr.Y, tr.W, 1}, th.Line)
			if t.Mark {
				c.Fill(Rect{tr.X, tr.Y, tr.W, 2 * a.hair()}, th.Accent)
			}
			c.Fill(Rect{tr.X, tr.Y, 1, tr.H}, th.Line)
			c.Fill(Rect{tr.X + tr.W - 1, tr.Y, 1, tr.H}, th.Line)
			a.tabMark(tr, th.Accent, t.kbOn) // the bottom line is for keyboard focus only
			col = th.Text
		case c.Hovered(tr):
			c.Fill(Rect{tr.X, tr.Y, tr.W, tr.H - 1}, th.SurfaceHover)
			col = th.Text
		}
		s = c.Ellipsize(s, tr.W-2*pad, 13, false)
		c.Text(s, tr.X+(tr.W-c.TextWidth(s, 13, false))/2, tr.Y+(h-c.LineHeight(13, false))/2+a.deco(1), 13, false, col)
	}
	body := Rect{r.X, r.Y + h, r.W, r.H - h}
	if p := t.page(); p != nil {
		p.Draw(c, body)
	}
	return body
}

// tabAt is the tab at pixel x, or -1.
func (t *Tabs) tabAt(x int32) int {
	for i, r := range t.rects {
		if x >= r.X && x < r.X+r.W {
			return i
		}
	}
	return -1
}

// Move takes the tab at from and puts it at to; Selected stays on the same
// tab. It calls OnMove(from, to), so the app moves its own data the same way.
// Out of range or equal indexes do nothing.
func (t *Tabs) Move(from, to int) {
	n := len(t.Titles)
	if from < 0 || from >= n || to < 0 || to >= n || from == to {
		return
	}
	moveItem(t.Titles, from, to)
	if len(t.Pages) == n {
		moveItem(t.Pages, from, to)
	}
	if t.app != nil {
		t.app.dirty = true
	}
	switch {
	case t.Selected == from:
		t.Selected = to
	case from < to && t.Selected > from && t.Selected <= to:
		t.Selected--
	case from > to && t.Selected >= to && t.Selected < from:
		t.Selected++
	}
	if t.OnMove != nil {
		t.OnMove(from, to)
	}
}

func moveItem[T any](s []T, from, to int) {
	v := s[from]
	if from < to {
		copy(s[from:to], s[from+1:to+1])
	} else {
		copy(s[to+1:from+1], s[to:from])
	}
	s[to] = v
}

// Event handles a mouse press on a tab and the tab keys, then (with Pages)
// gives the event to the selected page; it reports whether it was used.
func (t *Tabs) Event(e Event) bool {
	if t.event(e) {
		return true
	}
	p := t.page()
	return p != nil && p.Event(e)
}

// page is the selected page of Pages, or nil.
func (t *Tabs) page() View {
	if t.Selected < 0 || t.Selected >= len(t.Pages) {
		return nil
	}
	return t.Pages[t.Selected]
}

func (t *Tabs) event(e Event) bool {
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
		t.armed = false
		if !inBar || (e.Button != 1 && e.Button != 3) {
			return false
		}
		at := t.tabAt(e.X)
		if e.Button == 3 {
			if at >= 0 && t.OnMenu != nil {
				if items := t.OnMenu(at); len(items) > 0 {
					t.app.openItems(e.X, e.Y, items, nil)
				}
			}
			return true
		}
		if at >= 0 {
			t.Select(at)
			if t.Reorderable {
				t.dragTab, t.dragX, t.moved, t.armed = at, e.X, false, true
			}
		}
		return true
	case EventMouseMove:
		if !t.armed || !t.Reorderable {
			return false
		}
		if !t.moved {
			if d := e.X - t.dragX; d > -t.app.px(5) && d < t.app.px(5) {
				return true
			}
			t.moved = true
		}
		// Step toward the tab under the pointer one place at a time.
		to := t.tabAt(e.X)
		if e.X < t.bar.X {
			to = 0
		} else if e.X >= t.bar.X+t.bar.W {
			to = len(t.Titles) - 1
		}
		for to >= 0 && t.dragTab != to {
			next := t.dragTab + 1
			if to < t.dragTab {
				next = t.dragTab - 1
			}
			t.Move(t.dragTab, next)
			t.dragTab = next
		}
		t.app.dirty = true
		return true
	case EventMouseUp:
		was := t.moved
		t.armed, t.moved = false, false
		return was && e.Button == 1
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
