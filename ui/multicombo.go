package ui

import "strings"

// MultiCombo is a drop-down that chooses several items from Items. Each
// chosen item is a chip in the box with its own "×" to remove it; the caret
// follows the chips, and typing filters the list of the items not yet chosen
// (ignoring case). The list opens under the box, or above it when that has
// more room, shows at most 10 rows and scrolls, and stays open while items are
// added, so several can be picked in a row. Chips wrap onto more rows when
// they do not fit, so the box grows taller.
//
// Call Draw from the View's Draw and Event from its Event. Draw returns the
// box's height, which depends on the chips and on w, for stacking what is
// below it.
//
// With the mouse: click a chip's × to remove it, click the box to open the
// list, click an item to add it. With the keyboard, once the box has the
// focus: typing filters the list; Up and Down move through it; Enter adds the
// highlighted item, else the first match, and clears the typed text (the list
// stays open); Backspace on empty text removes the last chip; Esc closes the
// list. F4, Down, Up or Enter open it.
//
// OnChange runs, with the chosen indices in the order they were chosen, when
// the user adds or removes an item, or Add or Remove does. SetChosen is
// silent.
type MultiCombo struct {
	Items       []string
	Placeholder string
	Disabled    bool
	OnChange    func(chosen []int)
	// Groups[i] heads a group of items starting at i, shown as a non-selectable
	// row in the list; "" is just a divider.
	Groups map[int]string
	// ChipWidth, when > 0, is the widest a chip may be (logical px): longer
	// labels are cut with an ellipsis, so chips can share a width.
	ChipWidth float64

	app     *App
	rect    Rect
	arrow   Rect
	clearR  Rect // the clear-all button; empty when nothing is chosen
	q       Rect // where the typed text goes: after the last chip
	chips   []multiChip
	chosen  []int
	focused bool
	kbOn    bool  // had the Tab focus last frame
	fld     Field // the text typed to filter the list: caret, selection, clipboard, undo
	match   []int // the Items the open list shows
	pop     *popup
}

type multiChip struct {
	r, x Rect // the whole chip, and its ×
	k    int  // its place in chosen
}

// Chosen returns the chosen item indices, in the order they were chosen.
func (mc *MultiCombo) Chosen() []int { return append([]int(nil), mc.chosen...) }

// Has reports whether item i is chosen.
func (mc *MultiCombo) Has(i int) bool { return mc.at(i) >= 0 }

// at is i's place in chosen, or -1.
func (mc *MultiCombo) at(i int) int {
	for k, v := range mc.chosen {
		if v == i {
			return k
		}
	}
	return -1
}

// SetChosen sets the chosen items without calling OnChange. Indices out of
// range, and repeats, are dropped.
func (mc *MultiCombo) SetChosen(idx []int) {
	mc.chosen = mc.chosen[:0]
	for _, i := range idx {
		if i >= 0 && i < len(mc.Items) && mc.at(i) < 0 {
			mc.chosen = append(mc.chosen, i)
		}
	}
	mc.changed(false)
}

// Add chooses item i, calling OnChange; it does nothing if i is chosen or out
// of range.
func (mc *MultiCombo) Add(i int) {
	if i < 0 || i >= len(mc.Items) || mc.at(i) >= 0 {
		return
	}
	mc.chosen = append(mc.chosen, i)
	mc.changed(true)
}

// Remove unchooses item i, calling OnChange; it does nothing if i is not chosen.
func (mc *MultiCombo) Remove(i int) {
	if k := mc.at(i); k >= 0 {
		mc.chosen = append(mc.chosen[:k], mc.chosen[k+1:]...)
		mc.changed(true)
	}
}

// Clear unchooses every item, calling OnChange if any was chosen.
func (mc *MultiCombo) Clear() {
	if len(mc.chosen) == 0 {
		return
	}
	mc.chosen = mc.chosen[:0]
	mc.changed(true)
}

// changed refreshes the open list after the chips changed, and runs OnChange.
func (mc *MultiCombo) changed(notify bool) {
	if mc.app != nil {
		mc.app.dirty = true
		if mc.isOpen() {
			mc.refilter()
		}
	}
	if notify && mc.OnChange != nil {
		mc.OnChange(mc.Chosen())
	}
}

// Text is what the box holds as text: the chosen items, comma separated.
func (mc *MultiCombo) Text() string {
	names := make([]string, len(mc.chosen))
	for k, i := range mc.chosen {
		names[k] = mc.Items[i]
	}
	return strings.Join(names, ", ")
}

func (mc *MultiCombo) style() ChipStyle {
	st := ChipStyle{Closable: !mc.Disabled}
	if mc.ChipWidth > 0 && mc.app != nil {
		st.Width = mc.app.ux(mc.ChipWidth)
	}
	if mc.Disabled && mc.app != nil {
		st.Text = mc.app.theme.Faint
	}
	return st
}

func (mc *MultiCombo) isOpen() bool { return mc.pop != nil && mc.app != nil && mc.app.popup == mc.pop }

func (mc *MultiCombo) listY() int32 {
	return mc.rect.Y + mc.rect.H + mc.app.deco(mc.app.metrics().DropGap)
}

func (mc *MultiCombo) clearText() { mc.fld = Field{} }

// layout places the chips and the typed text in a box w wide at x, y, and
// returns its height.
func (mc *MultiCombo) layout(c *Canvas, x, y, w int32) int32 {
	a := c.a
	m := a.metrics()
	st := mc.style()
	_, chH := c.ChipSize("", 0, st)
	vp := max(a.uy(m.PadSmall), (a.uy(m.ControlH)-chH)/2)
	left := x + a.ux(m.FieldPad)
	right := x + w - a.ux(m.DropW)
	gx := a.ux(m.Gap)
	mc.clearR = Rect{}
	if len(mc.chosen) > 0 && !mc.Disabled {
		cw := c.TextWidth("×", 16, false) + 2*gx
		right -= cw
		mc.clearR = Rect{right, y, cw, a.uy(m.ControlH)}
	}
	px, py := left, y+vp
	mc.chips = mc.chips[:0]
	for k := range mc.chosen {
		cw, _ := c.ChipSize(mc.Items[mc.chosen[k]], right-left, st)
		if px > left && px+cw > right {
			px, py = left, py+chH+vp
		}
		r := Rect{px, py, cw, chH}
		mc.chips = append(mc.chips, multiChip{r, c.ChipClose(r), k})
		px += cw + gx
	}
	if len(mc.chips) > 0 && px+a.ux(m.DropW) > right {
		px, py = left, py+chH+vp
	}
	mc.q = Rect{px, py, max(0, right-px), chH}
	return py + chH + vp - y
}

// Draw draws the box at x, y, w wide and returns its height.
func (mc *MultiCombo) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	mc.app = a
	th := a.theme
	m := a.metrics()
	h := mc.layout(c, x, y, w)
	mc.rect = Rect{x, y, w, h}
	padR := a.ux(m.DropW)
	mc.arrow = Rect{x + w - padR, y, padR, h}
	if !mc.Disabled && len(mc.Items) > 0 {
		on := a.stop(mc, mc.rect, mc.openList, nil)
		if on {
			mc.focused = true
		} else if mc.kbOn && a.layer >= a.top() { // a popup over it hides the stop but keeps the focus
			mc.focused = false
		}
		if a.layer >= a.top() {
			mc.kbOn = on
		}
	}
	if (!mc.focused || mc.Disabled) && mc.fld.Text != "" {
		mc.clearText()
	}
	open := mc.isOpen()
	if open { // the box grew or moved: the list follows
		mc.pop.x, mc.pop.y, mc.pop.w, mc.pop.ctl, mc.pop.pass = x, mc.listY(), w, y, mc.rect
	}
	border, tcol := a.controlLine(), th.Text
	switch {
	case mc.Disabled:
		border, tcol = th.Disabled, th.Faint
	case open || mc.focused:
		border = th.Accent
	case c.Hovered(mc.rect):
		border = th.Muted
	}
	rad, hr := a.deco(m.ControlH/4), max(1, a.deco(m.DropBorder/2))
	a.border(x, y, w, h, rad, hr, border, th.Field, !mc.Disabled && (open || mc.focused))
	lh := c.LineHeight(13, false)
	st := mc.style()
	for _, ch := range mc.chips {
		c.Chip(ch.r.X, ch.r.Y, mc.rect.W, mc.Items[mc.chosen[ch.k]], st)
	}
	if mc.clearR.W > 0 {
		col := th.Muted
		if c.Hovered(mc.clearR) {
			col = th.Text
		}
		cr := mc.clearR
		c.Text("×", cr.X+(cr.W-c.TextWidth("×", 16, false))/2, cr.Y+(cr.H-c.LineHeight(16, false))/2, 16, false, col)
	}
	mc.drawQuery(c, tcol, lh, hr)
	ac := th.Muted
	if mc.Disabled {
		ac = th.Faint
	}
	c.Text("▼", mc.arrow.X+(mc.arrow.W-c.TextWidth("▼", 9, false))/2, y+(a.uy(m.ControlH)-c.LineHeight(9, false))/2, 9, false, ac)
	return h
}

// drawQuery draws the typed text, or the placeholder (beside chips only when it
// fits whole),
// with a caret while the box has the keyboard.
func (mc *MultiCombo) drawQuery(c *Canvas, tcol RGBA, lh, hr int32) {
	a := mc.app
	th := a.theme
	q := mc.q
	ty := q.Y + (q.H-lh)/2
	txt := mc.fld.Text
	if txt == "" {
		if len(mc.chips) == 0 || c.TextWidth(mc.Placeholder, 13, false) <= q.W { // beside chips only when it fits whole
			c.Text(c.Ellipsize(mc.Placeholder, q.W, 13, false), q.X, ty, 13, false, a.placeholder())
		}
		if mc.focused && !mc.Disabled {
			r := Rect{q.X, ty, hr, lh}
			a.caret(r, th.Accent)
			a.imeAt(r)
		}
		return
	}
	cur := min(mc.fld.cur, len(txt))
	cx := c.TextWidth(txt[:cur], 13, false)
	tx := q.X - max(0, cx-q.W+2*hr)
	a.pushClip(q.X, q.Y, q.W, q.H)
	if lo, hi := mc.fld.span(); lo != hi {
		x0 := c.TextWidth(txt[:lo], 13, false)
		c.Fill(Rect{tx + x0, ty, c.TextWidth(txt[:hi], 13, false) - x0, lh}, th.Selection)
	}
	c.Text(txt, tx, ty, 13, false, tcol)
	r := Rect{tx + cx, ty, hr, lh}
	if mc.focused && !mc.Disabled {
		a.caret(r, th.Accent)
	}
	a.popClip()
	a.imeAt(r)
}

// openList opens the list of items not yet chosen.
func (mc *MultiCombo) openList() {
	if !mc.Disabled {
		mc.refilter()
	}
}

// refilter shows the unchosen items that contain the typed text, or closes
// the list when there are none.
func (mc *MultiCombo) refilter() {
	a := mc.app
	q := strings.ToLower(mc.fld.Text)
	var vis []int
	for i, it := range mc.Items {
		if mc.at(i) < 0 && strings.Contains(strings.ToLower(it), q) {
			vis = append(vis, i)
		}
	}
	a.dirty = true
	if len(vis) == 0 {
		mc.match = mc.match[:0]
		mc.closeList()
		return
	}
	names, idx, off, head := groupRows(mc.Items, mc.Groups, vis)
	mc.match = idx
	keep := map[int]bool{}
	for r := range names {
		keep[r] = true // choosing an item leaves the list open
	}
	if mc.isOpen() {
		p := mc.pop
		p.items, p.keep, p.off, p.head, p.first, p.tgt = names, keep, off, head, 0, 0
		p.mark = q
		p.kb = min(p.kb, len(names))
		if p.kb > 0 && idx[p.kb-1] < 0 {
			p.kb = 0
		}
		return
	}
	a.openPopup(mc.rect.X, mc.listY(), mc.rect.W, names, -1, func(j int) {
		if j < len(mc.match) && mc.match[j] >= 0 {
			mc.pick(mc.match[j])
		}
	})
	a.dropdown(mc.rect.Y)
	p := a.popup
	p.keep, p.off, p.head, p.pass, p.onKey, p.dismiss = keep, off, head, mc.rect, mc.listKey, mc.dismiss
	p.mark = q
	mc.pop = p
}

func (mc *MultiCombo) closeList() {
	if mc.isOpen() {
		mc.app.popup = nil
	}
	mc.app.dirty = true
}

// dismiss runs when a click outside closes the list: a click elsewhere takes
// the focus too, unless it was on the box, which handles that click itself.
func (mc *MultiCombo) dismiss() {
	a := mc.app
	r := mc.rect
	if a.mx >= r.X && a.mx < r.X+r.W && a.my >= r.Y && a.my < r.Y+r.H {
		return
	}
	mc.focused, mc.kbOn = false, false
	mc.clearText()
}

// pick adds item i from the list and starts the typed text afresh.
func (mc *MultiCombo) pick(i int) {
	mc.focused = true
	mc.clearText()
	mc.Add(i)
	if mc.isOpen() { // Add refiltered with the text still in; do it again with it gone
		mc.refilter()
	}
}

// editKey handles the editing keys: Backspace on empty text removes the last
// chip, the rest edit the typed text like a Field.
func (mc *MultiCombo) editKey(sc int32, ctrl bool) bool {
	switch sc {
	case scLeft, scRight, scHome, scEnd, scDelete, scBackspace:
	case scA, scC, scX, scV, scZ, scY:
		if !ctrl {
			return false
		}
	default:
		return false
	}
	if sc == scBackspace && mc.fld.Text == "" {
		if n := len(mc.chosen); n > 0 {
			mc.Remove(mc.chosen[n-1])
		}
		return true
	}
	before := mc.fld.Text
	mc.fld.key(sc, ctrl)
	if mc.fld.Text != before {
		mc.refilter()
	}
	mc.app.dirty = true
	return true
}

// typed adds typed text, narrowing the list.
func (mc *MultiCombo) typed(s string) bool {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	if s == "" {
		return false
	}
	typed(&mc.fld, s)
	mc.refilter()
	return true
}

// listKey is the open list's first look at a key.
func (mc *MultiCombo) listKey(sc int32) bool {
	switch sc {
	case scEscape:
		mc.clearText()
		mc.closeList()
	case scReturn, scKPEnter:
		switch p := mc.app.popup; {
		case p.kb > 0:
			mc.app.choose(p, p.kb-1)
		case mc.fld.Text != "" && firstItem(mc.match) >= 0:
			mc.pick(mc.match[firstItem(mc.match)])
		default:
			mc.closeList()
		}
	default:
		return mc.editKey(sc, ctrlHeld)
	}
	return true
}

// Event handles a click on the box and the keys; it reports whether it used
// the event.
func (mc *MultiCombo) Event(e Event) bool {
	a := mc.app
	if a == nil || mc.Disabled {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		r := mc.rect
		in := e.X >= r.X && e.X < r.X+r.W && e.Y >= r.Y && e.Y < r.Y+r.H
		mc.focused = in
		if !in {
			mc.clearText()
			return false
		}
		mc.kbOn = false
		if e.Button != 1 {
			return true
		}
		if r := mc.clearR; r.W > 0 && e.X >= r.X && e.X < r.X+r.W && e.Y >= r.Y && e.Y < r.Y+r.H {
			mc.Clear()
			mc.refilter()
			return true
		}
		for _, ch := range mc.chips {
			if e.X >= ch.x.X && e.X < ch.x.X+ch.x.W && e.Y >= ch.x.Y && e.Y < ch.x.Y+ch.x.H {
				mc.Remove(mc.chosen[ch.k])
				mc.refilter()
				return true
			}
		}
		mc.refilter()
		return true
	case EventText:
		if !mc.focused || a.popup != nil && !mc.isOpen() {
			return false
		}
		return mc.typed(e.Text)
	case EventKey:
		if !mc.focused || a.popup != nil || len(mc.Items) == 0 {
			return false
		}
		switch {
		case mc.editKey(e.Key, e.Ctrl):
		case e.Key == scEscape && mc.fld.Text != "":
			mc.clearText()
		case e.Key == scReturn, e.Key == scKPEnter, e.Key == scF4, e.Key == scDown, e.Key == scUp:
			mc.refilter()
		default:
			return false
		}
		return true
	}
	return false
}
