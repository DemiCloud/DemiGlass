package ui

// List is a scrolling list of text rows with one chosen. Selected is -1 when
// none is.
//
// Call Draw from the View's Draw and Event from its Event. A click chooses a
// row and a double click (or Enter) activates it. Once the list has the
// keyboard, Up, Down, PageUp, PageDown, Home and End move the choice, and
// typing the start of a row's text chooses it.
type List struct {
	Items      []string
	Selected   int         // the chosen row; -1 for none (the zero value is row 0)
	OnChange   func(i int) // the user (or Select) chose row i
	OnActivate func(i int) // double click, or Enter on the chosen row

	app     *App
	rect    Rect
	rowH    int32
	top     int // first visible row
	focused bool
	kbOn    bool // had the Tab focus last frame
	bar     barDrag
	ta      typeahead
}

// Select chooses row i, scrolls it into view, and reports it to OnChange.
func (l *List) Select(i int) {
	if i < 0 || i >= len(l.Items) {
		return
	}
	l.reveal(i)
	if i == l.Selected {
		return
	}
	l.Selected = i
	if l.OnChange != nil {
		l.OnChange(i)
	}
	if l.app != nil {
		l.app.dirty = true
	}
}

// inner is the area the rows use, inside the border.
func (l *List) inner() Rect {
	return Rect{l.rect.X + 1, l.rect.Y + 1, max(l.rect.W-2, 0), max(l.rect.H-2, 0)}
}

func (l *List) pageRows() int {
	if l.rowH <= 0 {
		return 1
	}
	return max(1, int(l.inner().H/l.rowH))
}

func (l *List) clamp() {
	l.top = max(0, min(l.top, len(l.Items)-l.pageRows()))
}

func (l *List) reveal(i int) {
	if i < l.top {
		l.top = i
	} else if p := l.pageRows(); i >= l.top+p {
		l.top = i - p + 1
	}
	l.clamp()
}

// Draw draws the list in r.
func (l *List) Draw(c *Canvas, r Rect) {
	a := c.a
	l.app, l.rect = a, r
	th := a.theme
	l.rowH = a.uy(a.metrics().ControlH)
	if !(l.Selected < len(l.Items)) {
		l.Selected = len(l.Items) - 1
	}
	l.clamp()
	if len(l.Items) > 0 {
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
	pad := a.padX()
	scroll := len(l.Items) > l.pageRows()
	room := in.W - 2*pad
	if scroll {
		room -= a.padX()
	}
	for i := l.top; i < len(l.Items); i++ {
		y := in.Y + int32(i-l.top)*l.rowH
		if y >= in.Y+in.H {
			break
		}
		row := Rect{in.X, y, in.W, l.rowH}
		if scroll {
			row.W -= a.scrollOff() + a.scrollW() // leave the scrollbar clear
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
		i := i
		a.note(Node{Role: RoleListItem, Name: l.Items[i], Pos: i + 1, Of: len(l.Items), R: row, Focused: l.kbOn && i == l.Selected, Selected: i == l.Selected, Invoke: func() { l.Select(i) }})
		s := c.Ellipsize(l.Items[i], room, 13, false)
		c.Text(s, in.X+pad, y+(l.rowH-c.LineHeight(13, false))/2, 13, false, th.Text)
	}
	c.Scrollbar(in.X+in.W-a.scrollOff(), in.Y, in.H, l.top, l.pageRows(), len(l.Items))
	c.PopClip()
}

func (l *List) inRect(x, y int32) bool {
	r := l.rect
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Event handles clicks, the wheel and the keys; it reports whether it used
// the event.
func (l *List) Event(e Event) bool {
	a := l.app
	if a == nil || l.rowH == 0 {
		return false
	}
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
		if box := l.inner(); len(l.Items) > l.pageRows() && e.X >= box.X+box.W-a.barStrip() {
			l.top = l.bar.press(a, box.Y, box.H, l.top, l.pageRows(), len(l.Items), e.Y)
			return true
		}
		if i := l.top + int((e.Y-l.inner().Y)/l.rowH); e.Y >= l.inner().Y && i < len(l.Items) {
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
		l.top = l.bar.at(a, box.Y, box.H, l.pageRows(), len(l.Items), e.Y)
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
	case EventText:
		if !l.focused || a.popup != nil {
			return false
		}
		i := l.ta.find(a.now(), e.Text, l.Selected, len(l.Items), func(i int) string { return l.Items[i] })
		if i < 0 {
			return false
		}
		l.Select(i)
		return true
	case EventKey:
		if !l.focused || a.popup != nil || len(l.Items) == 0 {
			return false
		}
		n := len(l.Items)
		switch e.Key {
		case scDown:
			l.Select(min(l.Selected+1, n-1))
		case scUp:
			l.Select(max(l.Selected-1, 0))
		case scPageDown:
			l.Select(min(max(l.Selected, 0)+l.pageRows(), n-1))
		case scPageUp:
			l.Select(max(l.Selected-l.pageRows(), 0))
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
