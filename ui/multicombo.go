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
// OnChange runs, with the chips' text in the order they were chosen (Values),
// when the user adds or removes an item, or Add, Remove or Clear does.
// SetValues is silent.
//
// With AllowCustom, text that is none of the Items can be a chip too: the list
// ends in an Add "text" row, and Enter commits the typed text (an item that
// matches it whole, ignoring case, is chosen instead of a copy). CustomSep
// lists runes, such as " ,", that commit the text typed before them. A custom
// chips are read and set as strings (Values, SetValues, Add, Remove), so Items
// can change under them.
type MultiCombo struct {
	Items       []string
	Placeholder string
	Disabled    bool
	OnChange    func(values []string)
	// AllowCustom lets the user add text that is none of Items as a chip.
	AllowCustom bool
	// CustomSep holds the runes that commit the typed text as a chip (AllowCustom
	// only); empty means Enter alone does.
	CustomSep string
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
	extra   []string // the custom chips' text: chosen index -k-1 is extra[k]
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

// indices returns the chosen indices (negative for custom chips), in order.
func (mc *MultiCombo) indices() []int { return append([]int(nil), mc.chosen...) }

// Has reports whether the chip s (ignoring case) is chosen.
func (mc *MultiCombo) Has(s string) bool { return mc.find(s) >= 0 }

// find is the place in chosen of the chip with text s (ignoring case), or -1.
func (mc *MultiCombo) find(s string) int {
	s = strings.TrimSpace(s)
	for k, i := range mc.chosen {
		if strings.EqualFold(mc.label(i), s) {
			return k
		}
	}
	return -1
}

// label is the text of chosen index i: an item, or a custom chip when i < 0.
func (mc *MultiCombo) label(i int) string {
	if i < 0 {
		return mc.extra[-i-1]
	}
	return mc.Items[i]
}

// Values returns the text of the chips, Items and custom ones, in the order
// they were chosen.
func (mc *MultiCombo) Values() []string {
	v := make([]string, len(mc.chosen))
	for k, i := range mc.chosen {
		v[k] = mc.label(i)
	}
	return v
}

// SetValues sets the chips from their text without calling OnChange: a text
// that is an item (ignoring case) chooses it; any other becomes a custom chip
// when AllowCustom is set, and is dropped otherwise. Repeats are dropped.
func (mc *MultiCombo) SetValues(vals []string) {
	mc.chosen, mc.extra = mc.chosen[:0], nil
	for _, s := range vals {
		mc.addText(s)
	}
	mc.changed(false)
}

// Add chooses the item with this text, or adds it as a custom chip under
// AllowCustom, calling OnChange; it does nothing for text already chosen, empty
// text, or text that is no item without AllowCustom.
func (mc *MultiCombo) Add(s string) {
	if mc.addText(s) {
		mc.changed(true)
	}
}

// addText chooses s as an item or a custom chip without notifying, and reports
// whether the chips changed.
func (mc *MultiCombo) addText(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for i, it := range mc.Items {
		if strings.EqualFold(it, s) {
			if mc.at(i) >= 0 {
				return false
			}
			mc.chosen = append(mc.chosen, i)
			return true
		}
	}
	if !mc.AllowCustom {
		return false
	}
	for _, i := range mc.chosen {
		if i < 0 && strings.EqualFold(mc.extra[-i-1], s) {
			return false
		}
	}
	mc.extra = append(mc.extra, s)
	mc.chosen = append(mc.chosen, -len(mc.extra))
	return true
}

// at is i's place in chosen, or -1.
func (mc *MultiCombo) at(i int) int {
	for k, v := range mc.chosen {
		if v == i {
			return k
		}
	}
	return -1
}

// setIdx sets the chosen indices without notifying. Indices out of range, and
// repeats, are dropped.
func (mc *MultiCombo) setIdx(idx []int) {
	mc.chosen = mc.chosen[:0]
	for _, i := range idx {
		if i >= 0 && i < len(mc.Items) && mc.at(i) < 0 || i < 0 && -i <= len(mc.extra) && mc.at(i) < 0 {
			mc.chosen = append(mc.chosen, i)
		}
	}
	mc.changed(false)
}

// addIdx chooses item i, calling OnChange; it does nothing if i is chosen or
// out of range.
func (mc *MultiCombo) addIdx(i int) {
	if i < 0 || i >= len(mc.Items) || mc.at(i) >= 0 {
		return
	}
	mc.chosen = append(mc.chosen, i)
	mc.changed(true)
}

// removeIdx unchooses chosen index i, calling OnChange; it does nothing if i
// is not chosen.
func (mc *MultiCombo) removeIdx(i int) {
	if k := mc.at(i); k >= 0 {
		mc.chosen = append(mc.chosen[:k], mc.chosen[k+1:]...)
		mc.changed(true)
	}
}

// Remove unchooses the chip with this text (ignoring case), calling OnChange;
// it does nothing if there is none.
func (mc *MultiCombo) Remove(s string) {
	if k := mc.find(s); k >= 0 {
		mc.removeIdx(mc.chosen[k])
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
		mc.OnChange(mc.Values())
	}
}

// Text is what the box holds as text: the chosen items, comma separated.
func (mc *MultiCombo) Text() string {
	return strings.Join(mc.Values(), ", ")
}

func (mc *MultiCombo) style() ChipStyle {
	st := ChipStyle{Closable: !mc.Disabled, MaxWidth: mc.ChipWidth}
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

// blur ends the typing when the focus leaves the box: with AllowCustom the
// pending text becomes a chip (Esc is the way to discard it), otherwise it is
// dropped.
func (mc *MultiCombo) blur() {
	s := mc.fld.Text
	mc.clearText()
	if mc.AllowCustom && !mc.Disabled {
		mc.Add(s)
	}
}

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
		cw, _ := c.ChipSize(mc.label(mc.chosen[k]), right-left, st)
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
	if !mc.Disabled && (len(mc.Items) > 0 || mc.AllowCustom) {
		a.kbStop(mc, mc.rect, mc.openList, &mc.focused, &mc.kbOn)
	}
	if (!mc.focused || mc.Disabled) && mc.fld.Text != "" {
		mc.blur()
	}
	open := mc.isOpen()
	if open { // the box grew or moved: the list follows
		mc.pop.x, mc.pop.y, mc.pop.w, mc.pop.ctl, mc.pop.pass = x, mc.listY(), w, y, mc.rect
	}
	node := Node{Role: RoleEdit, Name: mc.Placeholder, Value: mc.Text(), R: mc.rect, Focused: mc.kbOn && !mc.Disabled, Disabled: mc.Disabled}
	if !mc.Disabled {
		node.Invoke = mc.openList
	}
	if mc.fld.Text != "" { // what is being typed is what there is to read
		node.Value = mc.fld.Text
		node = mc.fld.axText(node)
	}
	a.note(node)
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
		c.Chip(ch.r.X, ch.r.Y, mc.rect.W, mc.label(mc.chosen[ch.k]), st)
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
	add := mc.addRow()
	if len(vis) == 0 && !add {
		mc.match = mc.match[:0]
		mc.closeList()
		return
	}
	names, idx, off, head := groupRows(mc.Items, mc.Groups, vis)
	if add { // the Add "text" row ends the list
		names, idx = append(names, `Add "`+strings.TrimSpace(mc.fld.Text)+`"`), append(idx, multiAdd)
	}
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
		if p.kb > 0 && idx[p.kb-1] < 0 && idx[p.kb-1] != multiAdd {
			p.kb = 0
		}
		return
	}
	a.openPopup(mc.rect.X, mc.listY(), mc.rect.W, names, -1, func(j int) {
		if j < len(mc.match) && mc.match[j] >= 0 {
			mc.pick(mc.match[j])
		} else if j < len(mc.match) && mc.match[j] == multiAdd {
			mc.commitText()
		}
	})
	a.dropdown(mc.rect.Y)
	p := a.popup
	p.keep, p.off, p.head, p.pass, p.onKey, p.dismiss = keep, off, head, mc.rect, mc.listKey, mc.dismiss
	p.through, p.leave = true, mc.leave
	p.mark = q
	mc.pop = p
}

// multiAdd marks the Add "text" row in match.
const multiAdd = -2

// addRow reports whether the list ends in an Add "text" row: the typed text is
// none of the items and no custom chip.
func (mc *MultiCombo) addRow() bool {
	s := strings.TrimSpace(mc.fld.Text)
	if !mc.AllowCustom || s == "" {
		return false
	}
	for _, it := range mc.Items {
		if strings.EqualFold(it, s) {
			return false
		}
	}
	for _, i := range mc.chosen {
		if i < 0 && strings.EqualFold(mc.extra[-i-1], s) {
			return false
		}
	}
	return true
}

// commitText makes the typed text a chip (an item it matches whole, else a
// custom one) and starts the text afresh, keeping the list open.
func (mc *MultiCombo) commitText() {
	mc.focused = true
	s := mc.fld.Text
	mc.clearText()
	mc.Add(s)
	if mc.isOpen() {
		mc.refilter()
	}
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
	mc.leave()
}

// leave takes the focus away and turns the typed text into a chip.
func (mc *MultiCombo) leave() {
	mc.focused, mc.kbOn = false, false
	mc.blur()
}

// pick adds item i from the list and starts the typed text afresh.
func (mc *MultiCombo) pick(i int) {
	mc.focused = true
	mc.clearText()
	mc.addIdx(i)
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
			mc.removeIdx(mc.chosen[n-1])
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
	if mc.AllowCustom && mc.CustomSep != "" {
		for _, r := range s {
			if strings.ContainsRune(mc.CustomSep, r) {
				if strings.TrimSpace(mc.fld.Text) != "" {
					mc.commitText()
				}
				continue
			}
			typed(&mc.fld, string(r))
		}
		mc.refilter()
		return true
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
		case mc.AllowCustom && strings.TrimSpace(mc.fld.Text) != "":
			mc.commitText()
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
			mc.blur()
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
				mc.removeIdx(mc.chosen[ch.k])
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
		if !mc.focused || a.popup != nil || len(mc.Items) == 0 && !mc.AllowCustom {
			return false
		}
		switch {
		case mc.editKey(e.Key, e.Ctrl):
		case (e.Key == scReturn || e.Key == scKPEnter) && mc.AllowCustom && strings.TrimSpace(mc.fld.Text) != "":
			mc.commitText()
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
