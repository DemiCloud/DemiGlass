package ui

import "strings"

// ComboMode is how a Combo takes typed text.
type ComboMode uint8

const (
	ComboPick   ComboMode = iota // no typing: pick from the list
	ComboFilter                  // typed text filters the list; only an item can be committed
	ComboEdit                    // typed text filters the list; free text is allowed
)

// Combo is a drop-down list: a closed box showing the chosen item that opens
// a list of Items under it. Selected is -1 when nothing is chosen, which
// shows Placeholder.
//
// Call Draw from the View's Draw and Event from its Event. Clicking the box,
// or Enter, Space, F4 or Alt+Down once it has the keyboard, opens the list;
// Up, Down, Home and End change the item without opening it.
//
// With Mode ComboEdit the box also takes typed text, and is edited like a Field:
// a caret that shows even when empty, click to place it, drag or double click
// to select, Shift and arrow keys, Home, End, Delete, and the clipboard and
// undo keys. A focused box shows its text selected, so typing replaces it.
// Typing opens the list and narrows it to the items that contain what was
// typed (ignoring case), the first of them highlighted. Enter takes the item
// the arrow keys are on, else the text as typed: an item if it matches one
// whole (ignoring case), otherwise free text. Esc, or clicking an item,
// ends the edit without committing the typed text. Leaving the box with Tab
// commits it like Enter.
//
// With Mode ComboFilter the box filters the same way but takes no free text: only an
// item can be committed. Enter takes the highlighted match (the first, or the
// one the arrow keys are on); Esc, or leaving the box with text that is not a
// whole item, puts the chosen item back.//
// OnChange(i) runs when the choice changes: i is the item's index, or -1
// when the text is free text (Selected is then -1 and Text returns the
// text). Space types a space in an editable box rather than opening the
// list.
type Combo struct {
	Items       []string
	Selected    int // the chosen item; -1 for none (the zero value is item 0)
	Placeholder string
	Disabled    bool
	Mode        ComboMode      // ComboPick (zero), ComboFilter or ComboEdit
	Groups      map[int]string // Groups[i] heads a group of items starting at i, shown as a non-selectable row; "" is just a divider
	// Hints is hover text for Items, by index: on each item in the open list,
	// and on the closed box for the chosen one.
	Hints    []string
	OnChange func(i int) // the user (or Select) chose item i; -1 for free text

	app     *App
	rect    Rect
	arrow   Rect // the arrow's own region, set by Draw
	focused bool
	kbOn    bool // had the Tab focus last frame

	free    string // ComboEdit: the free text while Selected is -1
	editing bool
	fresh   bool  // nothing typed yet, so the list shows every item
	fld     Field // the text while editing: caret, selection, clipboard, undo
	tx      int32 // where the text starts as drawn, scrolled
	match   []int // the Items the open list shows
	ta      typeahead
}

// typing reports whether the box takes typed text.
func (cb *Combo) typing() bool { return cb.Mode != ComboPick }

// Select chooses item i; -1 clears the choice.
func (cb *Combo) Select(i int) {
	if i < -1 || i >= len(cb.Items) || i == cb.Selected {
		return
	}
	cb.Selected, cb.free = i, ""
	if cb.OnChange != nil {
		cb.OnChange(i)
	}
	if cb.app != nil {
		cb.app.dirty = true
	}
}

// Text is what the box shows: the typed text while editing, else the chosen
// item, else the free text of a ComboEdit box ("" when there is none).
func (cb *Combo) Text() string {
	switch {
	case cb.editing:
		return cb.fld.Text
	case cb.Selected >= 0 && cb.Selected < len(cb.Items):
		return cb.Items[cb.Selected]
	}
	return cb.free
}

// SetText sets the text without calling OnChange: the item it matches whole
// (ignoring case), else free text.
func (cb *Combo) SetText(s string) {
	cb.editing = false
	cb.Selected, cb.free = cb.find(s), s
	if cb.Selected >= 0 || cb.Mode != ComboEdit {
		cb.free = ""
	}
}

// find is the index of the item equal to s, ignoring case, or -1.
func (cb *Combo) find(s string) int {
	for i, it := range cb.Items {
		if strings.EqualFold(it, s) {
			return i
		}
	}
	return -1
}

// Draw draws the box at x, y, w wide (ControlH tall) and returns its width.
func (cb *Combo) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	cb.app = a
	th := a.theme
	h := a.uy(a.metrics().ControlH)
	cb.rect = Rect{x, y, w, h}
	if i := cb.Selected; i >= 0 && i < len(cb.Hints) && i < len(cb.Items) && a.popup == nil {
		(&Canvas{a}).Tooltip(cb.rect, cb.Hints[i])
	}
	if !cb.Disabled && (cb.typing() || len(cb.Items) > 0) {
		a.kbStop(cb, cb.rect, cb.open, &cb.focused, &cb.kbOn)
	}
	if cb.editing && (!cb.focused || cb.Disabled) {
		cb.commit()
	}
	open := a.popup != nil && a.popup.owner == nil && cb.isOpen()
	node := Node{Role: RoleEdit, Name: cb.Placeholder, Value: cb.Text(), R: cb.rect, Focused: cb.kbOn && !cb.Disabled, Disabled: cb.Disabled}
	if cb.editing {
		node = cb.fld.axText(node)
	}
	a.note(node)
	border, tcol := a.controlLine(), th.Text
	switch {
	case cb.Disabled:
		border, tcol = th.Disabled, th.Faint
	case open || cb.focused:
		border = th.Accent
	case c.Hovered(cb.rect):
		border = th.Muted
	}
	rad := a.deco(6)
	a.border(x, y, w, h, rad, a.hair(), border, th.Field, !cb.Disabled && (open || cb.focused))
	padL, padR := a.either(12, cellW), a.either(28, 2*cellW)
	room := w - padL - padR
	cb.arrow = Rect{x + w - padR, y, padR, h}
	cb.tx = x + padL
	if cb.typing() && !cb.Disabled {
		a.pasteRegion(x+padL, y, room, h, cb.pasteAt)
	}
	if cb.typing() && cb.focused && !cb.Disabled {
		cb.drawEdit(c, Rect{x + padL, y, room, h}, tcol)
	} else {
		label, lcol := cb.Text(), tcol
		if label == "" {
			label, lcol = cb.Placeholder, a.placeholder()
		}
		lh := c.LineHeight(13, false)
		c.Text(c.Ellipsize(label, room, 13, false), x+padL, y+(h-lh)/2, 13, false, lcol)
	}
	ac := th.Muted
	if cb.Disabled {
		ac = th.Faint
	}
	if ar := cb.arrow; !cb.Disabled {
		switch {
		case c.Hovered(ar):
			a.round(ar.X, ar.Y+1, ar.W-1, ar.H-2, rad, th.Highlight)
		case cb.typing(): // a button beside the text says the text is a field
			a.round(ar.X, ar.Y+1, ar.W-1, ar.H-2, rad, th.Button)
		}
	}
	if cb.typing() {
		a.separator(Rect{x + w - padR, y + a.deco(5), a.hair(), h - 2*a.deco(5)}, true, th.Line)
	}
	c.Text("▼", x+w-a.either(22, 2*cellW), y+(h-c.LineHeight(9, false))/2, 9, false, ac)
	return w
}

// drawEdit draws the text of a focused typing box in box: scrolled to keep
// the caret in view, with the selection and a caret that shows even when the
// box is empty. Text not yet touched reads as selected, as typing replaces it.
func (cb *Combo) drawEdit(c *Canvas, box Rect, tcol RGBA) {
	a := cb.app
	th := a.theme
	lh := c.LineHeight(13, false)
	ty := box.Y + (box.H-lh)/2
	hr := a.hair()
	txt := cb.Text()
	cur, lo, hi := len(txt), 0, len(txt)
	if cb.editing {
		cur = min(cb.fld.cur, len(txt))
		lo, hi = cb.fld.span()
	}
	ps, pe := cur, cur
	pre := a.composing()
	if pre {
		p := a.ime.pre
		if lo != hi {
			txt, cur, lo, hi = txt[:lo]+txt[hi:], lo, 0, 0
		}
		ps, pe = cur, cur+len(p.text)
		txt = txt[:cur] + p.text + txt[cur:]
		cur += p.cur
	}
	if txt == "" {
		c.Text(c.Ellipsize(cb.Placeholder, box.W, 13, false), box.X, ty, 13, false, a.placeholder())
		r := Rect{box.X, ty, hr, lh}
		a.caret(r, th.Accent)
		a.imeAt(r)
		return
	}
	cx := c.TextWidth(txt[:cur], 13, false)
	tx := box.X - max(0, cx-box.W+2*hr)
	cb.tx = tx
	a.pushClip(box.X, box.Y, box.W, box.H)
	if lo != hi {
		x0 := c.TextWidth(txt[:lo], 13, false)
		c.Fill(Rect{tx + x0, ty, c.TextWidth(txt[:hi], 13, false) - x0, lh}, th.Selection)
	}
	c.Text(txt, tx, ty, 13, false, tcol)
	r := Rect{tx + cx, ty, hr, lh}
	a.caret(r, th.Accent)
	if pre {
		x0 := c.TextWidth(txt[:ps], 13, false)
		r = a.imeMark(Rect{tx + x0, ty, c.TextWidth(txt[:pe], 13, false) - x0, lh}, tcol)
	}
	a.popClip()
	a.imeAt(r)
}

// isOpen reports whether the open popup is this box's list.
func (cb *Combo) isOpen() bool {
	p := cb.app.popup
	return p != nil && p.x == cb.rect.X && p.w == cb.rect.W && p.y == cb.listY()
}

func (cb *Combo) listY() int32 { return cb.rect.Y + cb.rect.H + cb.app.deco(2) }

func (cb *Combo) open() {
	if cb.typing() {
		cb.refilter()
		return
	}
	a := cb.app
	vis := make([]int, len(cb.Items))
	for i := range vis {
		vis[i] = i
	}
	rows, idx, off, head := groupRows(cb.Items, cb.Groups, vis)
	a.openPopup(cb.rect.X, cb.listY(), cb.rect.W, rows, rowOf(idx, cb.Selected), func(r int) {
		if idx[r] >= 0 {
			cb.Select(idx[r])
			cb.focused = true
		}
	})
	a.popup.off, a.popup.head, a.popup.hints = off, head, cb.rowHints(idx)
	a.dropdown(cb.rect.Y)
}

// rowHints is Hints by row of the drop-down, idx mapping rows to items.
func (cb *Combo) rowHints(idx []int) []string {
	if len(cb.Hints) == 0 {
		return nil
	}
	h := make([]string, len(idx))
	for r, i := range idx {
		if i >= 0 && i < len(cb.Hints) {
			h[r] = cb.Hints[i]
		}
	}
	return h
}

// refilter shows the list narrowed to the items containing the typed text
// (all of them when not editing or nothing is typed), or closes it when none
// do.
func (cb *Combo) refilter() {
	a := cb.app
	q := ""
	if cb.editing && !cb.fresh {
		q = strings.ToLower(cb.fld.Text)
	}
	var vis []int
	cur := -1
	for i, it := range cb.Items {
		if strings.Contains(strings.ToLower(it), q) {
			if i == cb.Selected && !cb.editing || q != "" && cur < 0 {
				cur = i
			}
			vis = append(vis, i)
		}
	}
	if len(vis) == 0 {
		cb.closeList()
		return
	}
	names, idx, off, head := groupRows(cb.Items, cb.Groups, vis)
	cb.match = idx
	cur = rowOf(idx, cur)
	if cb.isOpenNow() {
		p := a.popup
		p.items, p.current, p.kb, p.first, p.tgt, p.off, p.head = names, cur, 0, 0, 0, off, head
		p.hints = cb.rowHints(idx)
		a.dirty = true
		return
	}
	a.openPopup(cb.rect.X, cb.listY(), cb.rect.W, names, cur, func(i int) {
		if i >= len(cb.match) || cb.match[i] < 0 {
			return
		}
		cb.editing = false
		cb.Select(cb.match[i])
		cb.focused = true
	})
	a.popup.off, a.popup.head, a.popup.hints = off, head, cb.rowHints(idx)
	a.dropdown(cb.rect.Y)
	a.popup.onKey = cb.listKey
}

func (cb *Combo) isOpenNow() bool { return cb.app.popup != nil && cb.isOpen() }

func (cb *Combo) closeList() {
	if cb.isOpenNow() {
		cb.app.popup = nil
	}
	cb.app.dirty = true
}

// begin starts an edit of the shown text, with all of it selected when all
// is set (so typing replaces it), else the caret at its end.
func (cb *Combo) begin(all bool) {
	if cb.editing {
		return
	}
	f := &cb.fld
	f.Text = cb.Text() // before editing is set, which makes Text read f.Text
	cb.editing, cb.fresh = true, true
	f.cur, f.on = len(f.Text), false
	f.anchor = pos{0, f.cur}
	if all && f.Text != "" {
		f.anchor, f.on = pos{}, true
	}
}

// pressText puts the caret where the mouse went down in the text, or selects
// the word or all of it on a double or triple click; a drag selects.
func (cb *Combo) pressText(x int32) {
	a, f := cb.app, &cb.fld
	cb.begin(false)
	f.tx = cb.tx
	f.begin(pos{0, f.cur})
	f.cur = f.colAt(a, x)
	if !shiftHeld {
		f.anchor = pos{0, f.cur}
	}
	switch n := f.clicks.hit(a); {
	case n >= 3 && f.Text != "":
		f.anchor, f.cur, f.on = pos{}, len(f.Text), true
	case n == 2 && f.Text != "":
		lo, hi := wordAt(f.Text, f.cur)
		f.anchor, f.cur, f.on = pos{0, lo}, hi, lo != hi
	}
	a.dragFld = f
	a.dirty = true
}

// pasteAt puts s in at the point a middle click went, ending any selection.
func (cb *Combo) pasteAt(s string) {
	if s == "" || cb.Disabled || !cb.typing() {
		return
	}
	a, f := cb.app, &cb.fld
	cb.focused = true
	cb.begin(false)
	f.tx = cb.tx
	f.begin(pos{0, f.cur})
	f.cur = f.colAt(a, a.mx)
	f.anchor, f.on = pos{0, f.cur}, false
	f.insert(s)
	cb.fresh = false
	cb.refilter()
}

// editKey runs a caret, selection, delete, clipboard or undo key on the text,
// refiltering the list when the text changed; it reports whether sc was one.
func (cb *Combo) editKey(sc int32, ctrl bool) bool {
	switch sc {
	case scLeft, scRight, scHome, scEnd, scDelete, scBackspace:
	case scA, scC, scX, scV, scZ, scY:
		if !ctrl {
			return false
		}
	default:
		return false
	}
	before := cb.Text()
	cb.begin(true)
	cb.fld.key(sc, ctrl)
	if cb.fld.Text != before || cb.fresh && sc == scBackspace {
		cb.fresh = false
		cb.refilter()
	}
	cb.app.dirty = true
	return true
}

// commit ends the edit, keeping the typed text.
func (cb *Combo) commit() {
	if !cb.editing {
		return
	}
	cb.editing = false
	cb.closeList()
	s := cb.fld.Text
	if i := cb.find(s); i >= 0 {
		cb.Select(i)
		return
	}
	if cb.Mode != ComboEdit || cb.Selected < 0 && s == cb.free {
		return
	}
	cb.Selected, cb.free = -1, s
	if cb.OnChange != nil {
		cb.OnChange(-1)
	}
}

// revert ends the edit, dropping the typed text.
func (cb *Combo) revert() {
	cb.editing = false
	cb.closeList()
}

// typed adds typed text to the box.
func (cb *Combo) typed(s string) bool {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	if s == "" {
		return false
	}
	cb.begin(true)
	typed(&cb.fld, s)
	cb.fresh = false
	cb.refilter()
	return true
}

// listKey is the open list's first look at a key.
func (cb *Combo) listKey(sc int32) bool {
	switch sc {
	case scEscape:
		cb.revert()
	case scReturn, scKPEnter:
		if p := cb.app.popup; p.kb > 0 {
			cb.app.choose(p, p.kb-1)
		} else if cb.editing && cb.Mode != ComboEdit && p.current >= 0 {
			cb.app.choose(p, p.current)
		} else if cb.editing {
			cb.commit()
		} else {
			cb.closeList()
		}
	default:
		return cb.editKey(sc, ctrlHeld)
	}
	return true
}

// Event handles a click on the box and the keys; it reports whether it used
// the event.
func (cb *Combo) Event(e Event) bool {
	a := cb.app
	if a == nil || cb.Disabled {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := e.X >= cb.rect.X && e.X < cb.rect.X+cb.rect.W && e.Y >= cb.rect.Y && e.Y < cb.rect.Y+cb.rect.H
		cb.focused = in
		if in {
			cb.kbOn = false // the click ends the Tab focus; the mouse focus is this one
		}
		if !in {
			cb.commit()
		}
		if in && cb.typing() && e.Button == 1 && e.X < cb.arrow.X {
			cb.pressText(e.X) // the text is a field: a click places the caret, only the arrow opens the list
			return true
		}
		if in && e.Button == 1 && (len(cb.Items) > 0) {
			cb.open()
			return true
		}
		return in && cb.typing()
	case EventText:
		if !cb.typing() && cb.focused && a.popup == nil && !cb.Disabled {
			i := cb.ta.find(a.now(), e.Text, cb.Selected, len(cb.Items), func(i int) string { return cb.Items[i] })
			if i < 0 {
				return false
			}
			cb.Select(i)
			return true
		}
		if !cb.typing() || !cb.focused || a.popup != nil && !cb.isOpen() {
			return false
		}
		return cb.typed(e.Text)
	case EventKey:
		if !cb.focused || a.popup != nil || len(cb.Items) == 0 && !cb.typing() {
			return false
		}
		n := len(cb.Items)
		switch {
		case cb.typing() && cb.editKey(e.Key, e.Ctrl):
		case cb.typing() && e.Key == scEscape && cb.editing:
			cb.revert()
		case cb.typing() && cb.editing && (e.Key == scReturn || e.Key == scKPEnter):
			cb.commit()
		case cb.typing() && cb.editing && (e.Key == scDown || e.Key == scUp):
			cb.refilter()
		case cb.typing() && e.Key == scSpace:
			return false
		case e.Key == scReturn, e.Key == scKPEnter, e.Key == scSpace, e.Key == scF4, e.Alt && e.Key == scDown:
			cb.open()
		case e.Key == scDown:
			cb.Select(min(cb.Selected+1, n-1))
		case e.Key == scUp:
			cb.Select(max(cb.Selected-1, 0))
		case e.Key == scHome:
			cb.Select(0)
		case e.Key == scEnd:
			cb.Select(n - 1)
		default:
			return false
		}
		return true
	}
	return false
}
