package ui

import "fmt"

// VirtualList is a scrolling list whose rows the app draws itself: cards,
// rows with buttons or bars, rows of different heights. It asks for only the
// rows in view, so a million rows cost no more than ten.
//
// Set Len and Row. Call Draw from the View's Draw and Event from its Event.
// Row gets the Canvas, the row's index and its rectangle, already filled for
// the chosen, hovered and keyboard-focused states; it draws the content.
// Scrolling moves a row at a time. The keys, wheel, scrollbar and Enter or
// double click work as in List.
type VirtualList struct {
	Len        func() int                     // number of rows
	Row        func(c *Canvas, i int, r Rect) // draws row i inside r
	RowH       func(i int) int32              // optional: height of row i in logical pixels; 0 is Metrics.ControlH
	FixedH     int32                          // logical height of every row when RowH is nil; 0 is Metrics.ControlH
	Name       func(i int) string             // optional: row i as a screen reader says it
	Selected   int                            // the chosen row; -1 for none (the zero value is row 0)
	OnChange   func(i int)                    // the user (or Select) chose row i
	OnActivate func(i int)                    // double click, or Enter on the chosen row
	Key        func(i int) string             // optional: identity of row i, so the choice follows its row through Refresh

	app     *App
	rect    Rect
	n       int
	top     int // first visible row
	focused bool
	kbOn    bool
	bar     barDrag
	selKey  string
	drawn   int // rows drawn (even partly) in the last frame
}

func (l *VirtualList) count() int {
	if l.Len == nil {
		return 0
	}
	return l.Len()
}

// height is row i's height in pixels.
func (l *VirtualList) height(i int) int32 {
	h := l.FixedH
	if l.RowH != nil {
		h = l.RowH(i)
	}
	if h <= 0 {
		return max(l.app.uy(l.app.metrics().ControlH), 1)
	}
	return max(l.app.uy(float64(h)), 1)
}

func (l *VirtualList) inner() Rect {
	return Rect{l.rect.X + 1, l.rect.Y + 1, max(l.rect.W-2, 0), max(l.rect.H-2, 0)}
}

// fit counts the rows that fit whole in the height h from row first.
func (l *VirtualList) fit(first int, h int32) int {
	n, c := 0, l.count()
	for i := first; i < c; i++ {
		rh := l.height(i)
		if rh > h {
			break
		}
		h -= rh
		n++
	}
	return n
}

// fitBack counts the rows that fit whole in h, ending with the last row.
func (l *VirtualList) fitBack(h int32) int {
	n := 0
	for i := l.count() - 1; i >= 0; i-- {
		rh := l.height(i)
		if rh > h {
			break
		}
		h -= rh
		n++
	}
	return max(n, 1)
}

// page is how many rows a page moves by: at least one.
func (l *VirtualList) page() int {
	return max(1, l.fit(l.top, l.inner().H))
}

func (l *VirtualList) clamp() {
	l.top = max(0, min(l.top, l.count()-l.fitBack(l.inner().H)))
}

// ScrollTo scrolls so row i is the first one shown, as far as the end allows.
func (l *VirtualList) ScrollTo(i int) {
	if l.app == nil {
		return
	}
	l.top = i
	l.clamp()
	l.app.dirty = true
}

func (l *VirtualList) reveal(i int) {
	if i < l.top {
		l.top = i
	} else {
		for l.top < i && l.fit(l.top, l.inner().H) <= i-l.top {
			l.top++
		}
	}
	l.clamp()
}

// Select chooses row i, scrolls it into view, and reports it to OnChange.
func (l *VirtualList) Select(i int) {
	if l.app == nil || i < 0 || i >= l.count() {
		return
	}
	l.reveal(i)
	if i == l.Selected {
		return
	}
	l.Selected = i
	l.remember()
	if l.OnChange != nil {
		l.OnChange(i)
	}
	l.app.dirty = true
}

func (l *VirtualList) remember() {
	if l.Key != nil && l.Selected >= 0 && l.Selected < l.count() {
		l.selKey = l.Key(l.Selected)
	}
}

// Refresh tells the list the rows changed. A change of Len is noticed by
// itself. With Key set the choice stays on its row when rows come and go; the
// scan to find it costs one Key call per row, so call it when the data
// changed, not every frame.
func (l *VirtualList) Refresh() {
	n := l.count()
	if l.Key != nil && l.Selected >= 0 && l.selKey != "" &&
		!(l.Selected < n && l.Key(l.Selected) == l.selKey) {
		l.Selected = -1
		for i := 0; i < n; i++ {
			if l.Key(i) == l.selKey {
				l.Selected = i
				break
			}
		}
	}
	l.n = n
	if l.Selected >= n {
		l.Selected = n - 1
	}
	l.remember()
	if l.app != nil {
		l.clamp()
		l.app.dirty = true
	}
}

// Draw draws the list in r.
func (l *VirtualList) Draw(c *Canvas, r Rect) {
	a := c.a
	l.app, l.rect = a, r
	th := a.theme
	if n := l.count(); n != l.n {
		l.Refresh()
	}
	n := l.count()
	l.clamp()
	if n > 0 {
		on := a.stop(l, r, nil, nil)
		if on {
			l.focused = true
		} else if l.kbOn {
			l.focused = false
		}
		l.kbOn = on
	}
	border := a.controlLine()
	if l.focused {
		border = th.Accent
	}
	a.panel(r.X, r.Y, r.W, r.H, 0, 1, border, th.Field)
	in := l.inner()
	a.note(Node{Role: RoleList, R: r})
	c.PushClip(in)
	scroll := l.fit(0, in.H) < n
	y := in.Y
	l.drawn = 0
	for i := l.top; i < n && y < in.Y+in.H; i++ {
		h := l.height(i)
		row := Rect{in.X, y, in.W, h}
		if scroll {
			row.W -= a.scrollOff() + a.scrollW()
		}
		switch {
		case i == l.Selected:
			c.Fill(row, th.Selection)
			if l.focused {
				a.rowFocus(row, th.Accent)
			}
		case c.Hovered(row):
			c.Fill(row, th.SurfaceHover)
		}
		name := fmt.Sprintf("Row %d", i+1)
		if l.Name != nil {
			name = l.Name(i)
		}
		i := i
		a.note(Node{Role: RoleListItem, Name: name, Pos: i + 1, Of: n, R: row, Focused: l.kbOn && i == l.Selected, Selected: i == l.Selected, Invoke: func() { l.Select(i) }})
		if l.Row != nil {
			c.PushClip(row)
			l.Row(c, i, row)
			c.PopClip()
		}
		l.drawn++
		y += h
	}
	if scroll {
		c.Scrollbar(in.X+in.W-a.scrollOff(), in.Y, in.H, l.top, max(l.fit(l.top, in.H), 1), n)
	}
	c.PopClip()
}

func (l *VirtualList) inRect(x, y int32) bool {
	r := l.rect
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// rowAt is the row under window y, or -1.
func (l *VirtualList) rowAt(y int32) int {
	in := l.inner()
	if y < in.Y {
		return -1
	}
	py := in.Y
	for i := l.top; i < l.count() && py < in.Y+in.H; i++ {
		py += l.height(i)
		if y < py {
			return i
		}
	}
	return -1
}

// Event handles clicks, the wheel and the keys; it reports whether it used
// the event.
func (l *VirtualList) Event(e Event) bool {
	a := l.app
	if a == nil {
		return false
	}
	n := l.count()
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := l.inRect(e.X, e.Y)
		l.focused = in
		if !in || e.Button != 1 {
			return false
		}
		box := l.inner()
		if l.fit(0, box.H) < n && e.X >= box.X+box.W-a.barStrip() {
			l.top = l.bar.press(a, box.Y, box.H, l.top, max(l.fit(l.top, box.H), 1), n, e.Y)
			l.clamp()
			return true
		}
		if i := l.rowAt(e.Y); i >= 0 {
			l.Select(i)
			if e.Clicks >= 2 && l.OnActivate != nil {
				l.OnActivate(i)
			}
		}
		return true
	case EventMouseMove:
		if !l.bar.on {
			return false
		}
		box := l.inner()
		l.top = l.bar.at(a, box.Y, box.H, max(l.fit(l.top, box.H), 1), n, e.Y)
		l.clamp()
		return true
	case EventMouseUp:
		was := l.bar.on
		l.bar.on = false
		return was
	case EventWheel:
		if !l.inRect(e.X, e.Y) || a.popup != nil {
			return false
		}
		l.top -= int(e.Wheel) * 3
		l.clamp()
		return true
	case EventKey:
		if !l.focused || a.popup != nil || n == 0 {
			return false
		}
		switch e.Key {
		case scDown:
			l.Select(min(l.Selected+1, n-1))
		case scUp:
			l.Select(max(l.Selected-1, 0))
		case scPageDown:
			l.Select(min(max(l.Selected, 0)+l.page(), n-1))
		case scPageUp:
			l.Select(max(l.Selected-l.page(), 0))
		case scHome:
			l.Select(0)
		case scEnd:
			l.Select(n - 1)
		case scReturn, scKPEnter:
			if l.Selected < 0 || l.OnActivate == nil {
				return false
			}
			l.OnActivate(l.Selected)
		default:
			return false
		}
		return true
	}
	return false
}
