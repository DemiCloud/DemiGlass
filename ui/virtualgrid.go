package ui

import "fmt"

// VirtualGrid is a scrolling grid of equal cells the app draws itself: an
// icon view, thumbnails, tiles. It asks for only the cells in view, so a
// million cells cost no more than ten.
//
// Set Len and Cell. Call Draw from the View's Draw and Event from its Event.
// As many columns as fit the width are used and cells run left to right, top
// to bottom. Cell gets the Canvas, the cell's index and its rectangle, already
// filled for the chosen, hovered and keyboard-focused states; it draws the
// content. Scrolling moves a row at a time. The arrows move in two dimensions
// (Left and Right wrap between rows); PageUp, PageDown, Home, End, Enter, the
// wheel, scrollbar and double click work as in List.
//
// CellW and CellH are logical pixels (columns and rows in a terminal) and may
// change at any time, to zoom; the first row in view stays in view.
type VirtualGrid struct {
	Len        func() int                     // number of cells
	Cell       func(c *Canvas, i int, r Rect) // draws cell i inside r
	CellW      int32                          // width of every cell; 0 is Metrics.TileW
	CellH      int32                          // height of every cell; 0 is Metrics.TileH
	Name       func(i int) string             // optional: cell i as a screen reader says it
	Selected   int                            // the chosen cell; -1 for none (the zero value is cell 0)
	OnChange   func(i int)                    // the user (or Select) chose cell i
	OnActivate func(i int)                    // double click, or Enter on the chosen cell
	Key        func(i int) string             // optional: identity of cell i, so the choice follows its cell through Refresh

	app     *App
	rect    Rect
	n       int
	first   int // a cell of the first visible row, kept when the columns change
	focused bool
	kbOn    bool
	bar     barDrag
	selKey  string
}

// gridGeom is where the cells go for the current size and count.
type gridGeom struct {
	in     Rect
	w, h   int32 // cell size in device pixels
	cols   int
	rows   int
	page   int // rows that fit whole, at least one
	scroll bool
}

func (g *VirtualGrid) count() int {
	if g.Len == nil {
		return 0
	}
	return g.Len()
}

func (g *VirtualGrid) geom() gridGeom {
	a := g.app
	m := gridGeom{in: Rect{g.rect.X + 1, g.rect.Y + 1, max(g.rect.W-2, 0), max(g.rect.H-2, 0)}}
	w, h := a.ux(float64(g.CellW)), a.uy(float64(g.CellH))
	if g.CellW <= 0 {
		w = a.ux(a.metrics().TileW)
	}
	if g.CellH <= 0 {
		h = a.uy(a.metrics().TileH)
	}
	w, m.h = max(w, 1), max(h, 1)
	m.page = max(int(m.in.H/m.h), 1)
	n := g.count()
	fit := func(avail int32) {
		m.w = max(min(w, avail), 1)
		m.cols = max(int(avail/m.w), 1)
		m.rows = (n + m.cols - 1) / m.cols
	}
	fit(m.in.W)
	if int64(m.rows)*int64(m.h) > int64(m.in.H) {
		m.scroll = true
		fit(m.in.W - a.scrollOff() - a.scrollW())
	}
	return m
}

// top is the first visible row.
func (g *VirtualGrid) top(m gridGeom) int {
	return max(0, min(g.first/m.cols, m.rows-m.page))
}

// scrollTo makes row the first one shown, as far as the ends allow.
func (g *VirtualGrid) scrollTo(m gridGeom, row int) {
	row = max(0, min(row, m.rows-m.page))
	if row != g.first/m.cols {
		g.first = row * m.cols
	}
}

// ScrollTo scrolls so cell i is in the first row shown, as far as the end
// allows.
func (g *VirtualGrid) ScrollTo(i int) {
	if g.app == nil {
		return
	}
	g.first = max(0, min(i, g.count()-1))
	m := g.geom()
	g.scrollTo(m, g.first/m.cols)
	g.app.dirty = true
}

func (g *VirtualGrid) reveal(i int) {
	m := g.geom()
	row, top := i/m.cols, g.top(m)
	switch {
	case row < top:
		g.scrollTo(m, row)
	case row >= top+m.page:
		g.scrollTo(m, row-m.page+1)
	}
}

// Select chooses cell i, scrolls it into view, and reports it to OnChange.
func (g *VirtualGrid) Select(i int) {
	if g.app == nil || i < 0 || i >= g.count() {
		return
	}
	g.reveal(i)
	g.app.dirty = true
	if i == g.Selected {
		return
	}
	g.Selected = i
	g.remember()
	if g.OnChange != nil {
		g.OnChange(i)
	}
}

func (g *VirtualGrid) remember() {
	if g.Key != nil && g.Selected >= 0 && g.Selected < g.count() {
		g.selKey = g.Key(g.Selected)
	}
}

// Refresh tells the grid the cells changed. A change of Len is noticed by
// itself. With Key set the choice stays on its cell when cells come and go;
// the scan to find it costs one Key call per cell, so call it when the data
// changed, not every frame.
func (g *VirtualGrid) Refresh() {
	n := g.count()
	if g.Key != nil && g.Selected >= 0 && g.selKey != "" &&
		!(g.Selected < n && g.Key(g.Selected) == g.selKey) {
		g.Selected = -1
		for i := 0; i < n; i++ {
			if g.Key(i) == g.selKey {
				g.Selected = i
				break
			}
		}
	}
	g.n = n
	if g.Selected >= n {
		g.Selected = n - 1
	}
	g.remember()
	g.first = max(0, min(g.first, n-1))
	if g.app != nil {
		g.app.dirty = true
	}
}

// Draw draws the grid in r.
func (g *VirtualGrid) Draw(c *Canvas, r Rect) {
	a := c.a
	g.app, g.rect = a, r
	th := a.theme
	if g.count() != g.n {
		g.Refresh()
	}
	n := g.n
	if n > 0 {
		on := a.stop(g, r, nil, nil)
		if on {
			g.focused = true
		} else if g.kbOn {
			g.focused = false
		}
		g.kbOn = on
	}
	border := a.controlLine()
	if g.focused {
		border = th.Accent
	}
	a.panel(r.X, r.Y, r.W, r.H, 0, 1, border, th.Field)
	m := g.geom()
	// Forget a scroll position past the end, so growing the view stays put.
	g.scrollTo(m, g.first/m.cols)
	a.note(Node{Role: RoleList, R: r})
	c.PushClip(m.in)
	top := g.top(m)
	for row, y := top, m.in.Y; row < m.rows && y < m.in.Y+m.in.H; row, y = row+1, y+m.h {
		for col := 0; col < m.cols; col++ {
			i := row*m.cols + col
			if i >= n {
				break
			}
			cell := Rect{m.in.X + int32(col)*m.w, y, m.w, m.h}
			switch {
			case i == g.Selected:
				c.Fill(cell, th.Selection)
				if g.focused {
					a.rowFocus(cell, th.Accent)
				}
			case c.Hovered(cell):
				c.Fill(cell, th.SurfaceHover)
			}
			name := fmt.Sprintf("Item %d", i+1)
			if g.Name != nil {
				name = g.Name(i)
			}
			a.note(Node{Role: RoleListItem, Name: name, Pos: i + 1, Of: n, R: cell, Focused: g.kbOn && i == g.Selected, Selected: i == g.Selected, Invoke: func() { g.Select(i) }})
			if g.Cell != nil {
				c.PushClip(cell)
				g.Cell(c, i, cell)
				c.PopClip()
			}
		}
	}
	if m.scroll {
		c.Scrollbar(m.in.X+m.in.W-a.scrollOff(), m.in.Y, m.in.H, top, m.page, m.rows)
	}
	c.PopClip()
}

func (g *VirtualGrid) inRect(x, y int32) bool {
	r := g.rect
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// cellAt is the cell under the window point, or -1.
func (g *VirtualGrid) cellAt(m gridGeom, x, y int32) int {
	if x < m.in.X || y < m.in.Y || y >= m.in.Y+m.in.H {
		return -1
	}
	col := int((x - m.in.X) / m.w)
	i := (g.top(m)+int((y-m.in.Y)/m.h))*m.cols + col
	if col >= m.cols || i >= g.count() {
		return -1
	}
	return i
}

// Event handles clicks, the wheel and the keys; it reports whether it used
// the event.
func (g *VirtualGrid) Event(e Event) bool {
	a := g.app
	if a == nil {
		return false
	}
	n := g.count()
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := g.inRect(e.X, e.Y)
		g.focused = in
		if !in || e.Button != 1 {
			return false
		}
		m := g.geom()
		if m.scroll && e.X >= m.in.X+m.in.W-a.barStrip() {
			g.scrollTo(m, g.bar.press(a, m.in.Y, m.in.H, g.top(m), m.page, m.rows, e.Y))
			return true
		}
		if i := g.cellAt(m, e.X, e.Y); i >= 0 {
			g.Select(i)
			if e.Clicks >= 2 && g.OnActivate != nil {
				g.OnActivate(i)
			}
		}
		return true
	case EventMouseMove:
		if !g.bar.on {
			return false
		}
		m := g.geom()
		g.scrollTo(m, g.bar.at(a, m.in.Y, m.in.H, m.page, m.rows, e.Y))
		return true
	case EventMouseUp:
		was := g.bar.on
		g.bar.on = false
		return was
	case EventWheel:
		if !g.inRect(e.X, e.Y) || a.popup != nil {
			return false
		}
		m := g.geom()
		g.scrollTo(m, g.top(m)-int(e.Wheel))
		return true
	case EventKey:
		if !g.focused || a.popup != nil || n == 0 {
			return false
		}
		return g.key(e)
	}
	return false
}

func (g *VirtualGrid) key(e Event) bool {
	m, n := g.geom(), g.count()
	i := g.Selected
	// down is the cell rows below i in its column, or in the last row the
	// column reaches; a short last row takes its last cell.
	down := func(rows int) int {
		row := min(i/m.cols+rows, m.rows-1)
		if row == i/m.cols {
			return i
		}
		return min(row*m.cols+i%m.cols, n-1)
	}
	up := func(rows int) int { return max(i/m.cols-rows, 0)*m.cols + i%m.cols }
	to := i
	switch e.Key {
	case scLeft:
		to = i - 1
	case scRight:
		to = i + 1
	case scUp:
		to = up(1)
	case scDown:
		to = down(1)
	case scPageUp:
		to = up(m.page)
	case scPageDown:
		to = down(m.page)
	case scHome:
		to = 0
	case scEnd:
		to = n - 1
	case scReturn, scKPEnter:
		if i < 0 || g.OnActivate == nil {
			return false
		}
		g.OnActivate(i)
		return true
	default:
		return false
	}
	if i < 0 && e.Key != scEnd {
		to = 0 // the first key press chooses the first cell
	}
	g.Select(max(0, min(to, n-1)))
	return true
}
