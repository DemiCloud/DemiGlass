package ui

// List is a scrolling list of text rows with one chosen. Selected is -1 when
// none is.
//
// Call Draw from the View's Draw and Event from its Event. A click chooses a
// row and a double click (or Enter) activates it. Once the list has the
// keyboard, Up, Down, PageUp, PageDown, Home and End move the choice, and
// typing the start of a row's text chooses it.
//
// With OnMove set, rows are reordered by dragging, or with Alt+Up and
// Alt+Down. With OnRemove set, each row ends in a trash can, and Delete
// removes the chosen row.
type List struct {
	Items      []string
	Selected   int         // the chosen row; -1 for none (the zero value is row 0)
	OnChange   func(i int) // the user (or Select) chose row i
	OnActivate func(i int) // double click, or Enter on the chosen row
	// OnMove asks for row from to end up at index to: reorder Items there.
	// Selected has already followed its row.
	OnMove func(from, to int)
	// OnRemove asks to remove row i. The list changes nothing itself, so it
	// can be confirmed first; then update Items and Selected.
	OnRemove func(i int)

	app     *App
	rect    Rect
	rowH    int32
	top     int // first visible row
	focused bool
	kbOn    bool // had the Tab focus last frame
	bar     barDrag
	ta      typeahead

	held          bool  // a row is pressed and may be dragged
	moving        bool  // it has moved far enough to be a drag
	from          int   // the pressed row
	pressY, dragY int32 // where it was pressed, and the pointer now
	outside       bool  // the pointer is beside the list: releasing drops nothing
	trash         int   // 1 + the row whose trash can is pressed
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

// move asks for row from to end up at to.
func (l *List) move(from, to int) {
	if from < 0 || from >= len(l.Items) || to < 0 || to >= len(l.Items) || to == from {
		return
	}
	switch sel := l.Selected; {
	case sel == from:
		l.Selected = to
		l.reveal(to)
	case from < sel && sel <= to:
		l.Selected--
	case to <= sel && sel < from:
		l.Selected++
	}
	l.OnMove(from, to)
	l.app.dirty = true
}

// target is the index the dragged row would end up at, and the gap (0 to
// len(Items)) it would go into.
func (l *List) target() (to, gap int) {
	in, n := l.inner(), len(l.Items)
	if l.app.rd.cell { // a row is one cell: the row under the pointer is the place
		to = max(0, min(l.top+int((l.dragY-in.Y)/l.rowH), n-1))
		return to, to
	}
	gap = max(0, min(l.top+int((l.dragY-in.Y+l.rowH/2)/l.rowH), n))
	if gap > l.from {
		return gap - 1, gap
	}
	return gap, gap
}

// rowRect is where row i sits, clear of the scrollbar.
func (l *List) rowRect(i int) Rect {
	in := l.inner()
	r := Rect{in.X, in.Y + int32(i-l.top)*l.rowH, in.W, l.rowH}
	if len(l.Items) > l.pageRows() {
		r.W -= l.app.scrollOff() + l.app.scrollW()
	}
	return r
}

// trashRect is the trash can's place at the end of row.
func (l *List) trashRect(row Rect) Rect {
	w := row.H
	if l.app.rd.cell {
		w = l.app.ux(3)
	}
	return Rect{row.X + row.W - w, row.Y, w, row.H}
}

func (l *List) drawTrash(c *Canvas, i int, row Rect) {
	a := c.a
	r := l.trashRect(row)
	ink := a.theme.Muted
	if c.Hovered(r) && !l.moving {
		ink = a.theme.Text
		c.Fill(r, a.theme.SurfaceHover)
	}
	a.note(Node{Role: RoleButton, Name: "Remove " + l.Items[i], R: r, Invoke: func() { l.OnRemove(i) }})
	if !l.moving {
		c.Tooltip(r, "Remove")
	}
	if a.rd.cell {
		c.Text("×", r.X+(r.W-c.TextWidth("×", 13, false))/2, r.Y, 13, false, ink)
		return
	}
	u := max(l.rowH/22, 1) // a can: handle, lid and body with two ribs
	x, y := r.X+r.W/2, r.Y+r.H/2
	c.Fill(Rect{x - 2*u, y - 7*u, 4 * u, 2 * u}, ink)
	c.Fill(Rect{x - 6*u, y - 5*u, 12 * u, 2 * u}, ink)
	c.Fill(Rect{x - 5*u, y - 2*u, u, 9 * u}, ink)
	c.Fill(Rect{x + 4*u, y - 2*u, u, 9 * u}, ink)
	c.Fill(Rect{x - 5*u, y + 6*u, 10 * u, u}, ink)
	c.Fill(Rect{x - 2*u, y - u, u, 6 * u}, ink)
	c.Fill(Rect{x + u, y - u, u, 6 * u}, ink)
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
		a.kbStop(l, r, nil, &l.focused, &l.kbOn)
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
	dragging := l.moving && !l.outside && l.from < len(l.Items)
	for k := l.top; k < len(l.Items); k++ {
		i := k // the item shown at place k
		if dragging && a.rd.cell {
			// No room for a line between cells: show the order it would make.
			if to, _ := l.target(); k == to {
				i = l.from
			} else {
				if k > to {
					i--
				}
				if i >= l.from {
					i++
				}
			}
		}
		row := l.rowRect(k)
		y := row.Y
		if y >= in.Y+in.H {
			break
		}
		switch {
		case i == l.Selected:
			c.Fill(row, th.Selection)
			if l.focused {
				a.rowFocus(row, th.Accent)
			}
		case c.Hovered(row) && !l.moving:
			c.Fill(row, th.SurfaceHover)
		}
		a.note(Node{Role: RoleListItem, Name: l.Items[i], Pos: i + 1, Of: len(l.Items), R: row, Focused: l.kbOn && i == l.Selected, Selected: i == l.Selected, Invoke: func() { l.Select(i) }})
		w := room
		if l.OnRemove != nil {
			w -= l.trashRect(row).W
		}
		s := c.Ellipsize(l.Items[i], w, 13, false)
		c.Text(s, in.X+pad, y+(l.rowH-c.LineHeight(13, false))/2, 13, false, th.Text)
		if l.OnRemove != nil {
			l.drawTrash(c, i, row)
		}
	}
	if dragging && !a.rd.cell {
		_, gap := l.target()
		h := max(l.rowH/12, 2)
		y := in.Y + int32(gap-l.top)*l.rowH - h/2
		c.Fill(Rect{in.X, max(in.Y, min(y, in.Y+in.H-h)), in.W, h}, th.Accent)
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
		l.held, l.moving, l.trash = false, false, 0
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
			if l.OnRemove != nil && l.trashRect(l.rowRect(i)).has(e.X, e.Y) {
				l.trash = i + 1
				return true
			}
			l.Select(i)
			if e.Clicks >= 2 && l.OnActivate != nil {
				l.OnActivate(i)
			} else if l.OnMove != nil {
				l.held, l.from, l.pressY, l.dragY, l.outside = true, i, e.Y, e.Y, false
			}
		}
		return true
	case EventMouseMove:
		if l.held {
			// The threshold keeps a shaky click from reordering.
			slop := l.rowH / 4
			l.moving = l.moving || e.Y-l.pressY > slop || l.pressY-e.Y > slop
			if l.moving {
				box := l.inner()
				l.dragY, l.outside = e.Y, e.X < l.rect.X || e.X >= l.rect.X+l.rect.W
				if e.Y < box.Y {
					l.top--
				} else if e.Y >= box.Y+box.H {
					l.top++
				}
				l.clamp()
				a.dirty = true
			}
			return true
		}
		if !l.bar.on {
			return false
		}
		box := l.inner()
		l.top = l.bar.at(a, box.Y, box.H, l.pageRows(), len(l.Items), e.Y)
		return true
	case EventMouseUp:
		if i := l.trash - 1; i >= 0 {
			l.trash = 0
			// Like a button, it acts on a release over where it was pressed.
			if i < len(l.Items) && l.trashRect(l.rowRect(i)).has(e.X, e.Y) {
				l.OnRemove(i)
			}
			return true
		}
		if l.held {
			drop := l.moving && !l.outside && l.from < len(l.Items)
			l.held, l.moving = false, false
			if drop {
				l.dragY = e.Y
				to, _ := l.target()
				l.move(l.from, to)
			}
			a.dirty = true
			return true
		}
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
		case scEscape:
			if !l.moving {
				return false
			}
			l.held, l.moving = false, false
		case scDelete:
			if l.OnRemove == nil || l.Selected < 0 {
				return false
			}
			l.OnRemove(l.Selected)
		case scDown:
			if e.Alt && l.OnMove != nil {
				l.move(l.Selected, l.Selected+1)
				break
			}
			l.Select(min(l.Selected+1, n-1))
		case scUp:
			if e.Alt && l.OnMove != nil {
				l.move(l.Selected, l.Selected-1)
				break
			}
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
