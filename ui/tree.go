package ui

// TreeNode is one line of a Tree and the lines under it.
type TreeNode struct {
	Text     string
	Children []*TreeNode
	Open     bool // Children are shown
	Lazy     bool // Children are not loaded yet: the node shows an arrow, and Tree.OnExpand is asked when it first opens
}

// Tree is a scrolling outline of nodes that open and close. Selected is nil
// when no node is chosen.
//
// Call Draw from the View's Draw and Event from its Event. A click chooses a
// node; a click on its arrow, or a double click, opens or closes it, and a
// double click also activates it. Once the tree has the keyboard, Up, Down,
// PageUp, PageDown, Home and End move the choice, Right opens the node (or
// goes to its first child), Left closes it (or goes to its parent), and Enter
// activates it.
type Tree struct {
	Roots      []*TreeNode
	Selected   *TreeNode
	OnChange   func(n *TreeNode)            // the user (or Select) chose n
	OnActivate func(n *TreeNode)            // double click, or Enter on the chosen node
	OnExpand   func(n *TreeNode)            // n is about to open with Lazy set: add its Children now, or later (App.Post) while it stays open; Lazy is cleared first, set it again to load afresh
	OnMenu     func(n *TreeNode) []MenuItem // right click: n is chosen first (nil for empty space); the items to show

	app     *App
	rect    Rect
	rowH    int32
	top     int // first visible row
	rows    []treeRow
	focused bool
	kbOn    bool // had the Tab focus last frame
	bar     barDrag
	ta      typeahead
}

// expandable is whether n shows an arrow: it has children, or will load them.
func (n *TreeNode) expandable() bool { return len(n.Children) > 0 || n.Lazy }

// treeRow is a node that is shown.
type treeRow struct {
	n      *TreeNode
	depth  int
	parent *TreeNode
}

// rebuild lists the nodes that are shown, in order.
func (t *Tree) rebuild() {
	t.rows = t.rows[:0]
	var walk func(ns []*TreeNode, depth int, parent *TreeNode)
	walk = func(ns []*TreeNode, depth int, parent *TreeNode) {
		for _, n := range ns {
			if n == nil {
				continue
			}
			t.rows = append(t.rows, treeRow{n, depth, parent})
			if n.Open {
				walk(n.Children, depth+1, n)
			}
		}
	}
	walk(t.Roots, 0, nil)
}

// index is the row showing n, or -1.
func (t *Tree) index(n *TreeNode) int {
	if n == nil {
		return -1
	}
	for i, r := range t.rows {
		if r.n == n {
			return i
		}
	}
	return -1
}

// Select chooses node n, scrolls it into view if it is shown, and reports it
// to OnChange.
func (t *Tree) Select(n *TreeNode) {
	if n == nil {
		return
	}
	if i := t.index(n); i >= 0 {
		t.reveal(i)
	}
	if n == t.Selected {
		return
	}
	t.Selected = n
	if t.OnChange != nil {
		t.OnChange(n)
	}
	if t.app != nil {
		t.app.dirty = true
	}
}

// Toggle opens n if it is closed and closes it if it is open. Closing a node
// that holds the choice moves the choice to it.
func (t *Tree) Toggle(n *TreeNode) {
	if n == nil || !n.expandable() {
		return
	}
	n.Open = !n.Open
	if n.Open && n.Lazy {
		n.Lazy = false
		if t.OnExpand != nil {
			t.OnExpand(n)
		}
	}
	t.rebuild()
	if !n.Open && t.Selected != nil && t.index(t.Selected) < 0 && t.within(n, t.Selected) {
		t.Select(n)
	}
	t.clamp()
	if t.app != nil {
		t.app.dirty = true
	}
}

// within reports whether x is under n.
func (t *Tree) within(n, x *TreeNode) bool {
	for _, c := range n.Children {
		if c == x || t.within(c, x) {
			return true
		}
	}
	return false
}

func (t *Tree) inner() Rect {
	return Rect{t.rect.X + 1, t.rect.Y + 1, max(t.rect.W-2, 0), max(t.rect.H-2, 0)}
}

func (t *Tree) pageRows() int {
	if t.rowH <= 0 {
		return 1
	}
	return max(1, int(t.inner().H/t.rowH))
}

func (t *Tree) clamp() {
	t.top = max(0, min(t.top, len(t.rows)-t.pageRows()))
}

func (t *Tree) reveal(i int) {
	if i < t.top {
		t.top = i
	} else if p := t.pageRows(); i >= t.top+p {
		t.top = i - p + 1
	}
	t.clamp()
}

// geom is the row's left padding, the indent per level and the width of the
// expander glyph.
func (t *Tree) geom() (pad, indent, gw int32) {
	a := t.app
	return a.either(6, 0), a.either(16, 2*cellW), a.either(16, 2*cellW)
}

// Draw draws the tree in r.
func (t *Tree) Draw(c *Canvas, r Rect) {
	a := c.a
	t.app, t.rect = a, r
	th := a.theme
	t.rowH = a.uy(a.metrics().ControlH)
	t.rebuild()
	t.clamp()
	if len(t.rows) > 0 {
		a.kbStop(t, r, nil, &t.focused, &t.kbOn)
	}
	border := a.controlLine()
	if t.focused {
		border = th.Accent
	}
	a.panel(r.X, r.Y, r.W, r.H, 0, 1, border, th.Field)
	a.note(Node{Role: RoleList, R: r})
	in := t.inner()
	c.PushClip(in)
	pad, indent, gw := t.geom()
	scroll := len(t.rows) > t.pageRows()
	for i := t.top; i < len(t.rows); i++ {
		y := in.Y + int32(i-t.top)*t.rowH
		if y >= in.Y+in.H {
			break
		}
		row := t.rows[i]
		rr := Rect{in.X, y, in.W, t.rowH}
		switch {
		case row.n == t.Selected:
			c.Fill(rr, th.Selection)
			if t.focused {
				a.rowFocus(rr, th.Accent)
			}
		case c.Hovered(rr):
			c.Fill(rr, th.SurfaceHover)
		}
		x := in.X + pad + int32(row.depth)*indent
		n := row.n
		a.note(Node{Role: RoleListItem, Name: n.Text, R: rr, Focused: t.kbOn && n == t.Selected, Selected: n == t.Selected, Invoke: func() { t.Select(n) }})
		if row.n.expandable() {
			kind := glyphDiscloseShut
			if row.n.Open {
				kind = glyphDiscloseOpen
			}
			a.glyph(kind, Rect{x, y, gw, t.rowH}, th.Muted)
		}
		x += gw + a.deco(2)
		room := in.X + in.W - x - pad
		if scroll {
			room -= a.px(8)
		}
		s := c.Ellipsize(row.n.Text, room, 13, false)
		c.Text(s, x, y+(t.rowH-c.LineHeight(13, false))/2, 13, false, th.Text)
	}
	c.Scrollbar(in.X+in.W-a.px(6), in.Y, in.H, t.top, t.pageRows(), len(t.rows))
	c.PopClip()
}

func (t *Tree) inRect(x, y int32) bool {
	r := t.rect
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Event handles clicks, the wheel and the keys; it reports whether it used
// the event.
func (t *Tree) Event(e Event) bool {
	a := t.app
	if a == nil || t.rowH == 0 {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := t.inRect(e.X, e.Y)
		t.focused = in
		if in && e.Button == 3 {
			var n *TreeNode // nil for empty space
			if i := t.top + int((e.Y-t.inner().Y)/t.rowH); e.Y >= t.inner().Y && i < len(t.rows) {
				n = t.rows[i].n
				t.Select(n)
			}
			if t.OnMenu != nil {
				if items := t.OnMenu(n); len(items) > 0 {
					a.openItems(e.X, e.Y, items, nil)
				}
			}
			return true
		}
		if !in || e.Button != 1 {
			return false
		}
		if box := t.inner(); len(t.rows) > t.pageRows() && e.X >= box.X+box.W-a.barStrip() {
			t.top = t.bar.press(a, box.Y, box.H, t.top, t.pageRows(), len(t.rows), e.Y)
			return true
		}
		i := t.top + int((e.Y-t.inner().Y)/t.rowH)
		if e.Y < t.inner().Y || i >= len(t.rows) {
			return true
		}
		row := t.rows[i]
		t.Select(row.n)
		pad, indent, gw := t.geom()
		glyph := t.inner().X + pad + int32(row.depth)*indent
		switch {
		case e.X >= glyph && e.X < glyph+gw && row.n.expandable():
			t.Toggle(row.n)
		case e.Clicks >= 2:
			t.Toggle(row.n)
			if t.OnActivate != nil {
				t.OnActivate(row.n)
			}
		}
		return true
	case EventMouseMove:
		if !t.bar.on {
			return false
		}
		box := t.inner()
		t.top = t.bar.at(a, box.Y, box.H, t.pageRows(), len(t.rows), e.Y)
		return true
	case EventMouseUp:
		was := t.bar.on
		t.bar.on = false
		return was
	case EventWheel:
		if !t.inRect(e.X, e.Y) || a.popup != nil {
			return false
		}
		t.top -= int(e.Wheel) * 3
		t.clamp()
		return true
	case EventText:
		if !t.focused || a.popup != nil {
			return false
		}
		i := t.ta.find(a.now(), e.Text, t.index(t.Selected), len(t.rows), func(i int) string { return t.rows[i].n.Text })
		if i < 0 {
			return false
		}
		t.Select(t.rows[i].n)
		return true
	case EventKey:
		if t.focused && a.popup == nil && t.OnMenu != nil && isMenuKey(e) {
			return t.keyMenu()
		}
		if !t.focused || a.popup != nil || len(t.rows) == 0 {
			return false
		}
		n := len(t.rows)
		cur := t.index(t.Selected)
		switch e.Key {
		case scDown:
			t.Select(t.rows[min(cur+1, n-1)].n)
		case scUp:
			t.Select(t.rows[max(cur-1, 0)].n)
		case scPageDown:
			t.Select(t.rows[min(max(cur, 0)+t.pageRows(), n-1)].n)
		case scPageUp:
			t.Select(t.rows[max(cur-t.pageRows(), 0)].n)
		case scHome:
			t.Select(t.rows[0].n)
		case scEnd:
			t.Select(t.rows[n-1].n)
		case scRight:
			if cur < 0 || !t.Selected.expandable() {
				return false
			}
			if !t.Selected.Open {
				t.Toggle(t.Selected)
			} else if len(t.Selected.Children) > 0 {
				t.Select(t.Selected.Children[0])
			}
		case scLeft:
			if cur < 0 {
				return false
			}
			if t.Selected.Open && len(t.Selected.Children) > 0 {
				t.Toggle(t.Selected)
			} else if p := t.rows[cur].parent; p != nil {
				t.Select(p)
			} else {
				return false
			}
		case scReturn, scKPEnter:
			if cur < 0 || t.OnActivate == nil {
				return false
			}
			t.OnActivate(t.Selected)
		default:
			return false
		}
		return true
	}
	return false
}

// keyMenu is the Menu key: the selected node's menu, under it.
func (t *Tree) keyMenu() bool {
	var n *TreeNode
	box := t.inner()
	y := box.Y
	if i := t.index(t.Selected); i >= 0 {
		n = t.Selected
		t.reveal(i)
		y = min(box.Y+int32(i-t.top+1)*t.rowH, box.Y+box.H)
	}
	items := t.OnMenu(n)
	if len(items) > 0 {
		t.app.openItems(box.X+t.app.padX(), y, items, nil)
	}
	return len(items) > 0
}

// disclose draws a filled triangle centred in r: pointing down when open,
// right when closed. It is drawn, not typeset, because the built-in font has
// no right-pointing triangle.
func disclose(c *Canvas, r Rect, open bool, col RGBA) {
	long := max(c.Px(8), 2)/2*2 + 1 // odd, so the tip is one pixel
	short := long/2 + 1
	for j := int32(0); j < short; j++ {
		n := long - 2*j
		if open { // widest row on top
			c.Fill(Rect{r.X + (r.W-long)/2 + j, r.Y + (r.H-short)/2 + j, n, 1}, col)
		} else { // tallest column on the left
			c.Fill(Rect{r.X + (r.W-short)/2 + j, r.Y + (r.H-long)/2 + j, 1, n}, col)
		}
	}
}
