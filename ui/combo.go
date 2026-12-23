package ui

import "strings"

const (
	scSpace = 44
	scF4    = 61
)

// Combo is a drop-down list: a closed box showing the chosen item that opens
// a list of Items under it. Selected is -1 when nothing is chosen, which
// shows Placeholder.
//
// Call Draw from the View's Draw and Event from its Event. Clicking the box,
// or Enter, Space, F4 or Alt+Down once it has the keyboard, opens the list;
// Up, Down, Home and End change the item without opening it.
//
// With Editable the box also takes typed text. Typing replaces the shown
// text, opens the list and narrows it to the items that contain what was
// typed (ignoring case), the first of them highlighted. Enter takes the item
// the arrow keys are on, else the text as typed: an item if it matches one
// whole (ignoring case), otherwise free text. Esc, or clicking an item,
// ends the edit without committing the typed text. Leaving the box with Tab
// commits it like Enter.
//
// With Filter the box filters the same way but takes no free text: only an
// item can be committed. Enter takes the highlighted match (the first, or the
// one the arrow keys are on); Esc, or leaving the box with text that is not a
// whole item, puts the chosen item back. Editable, if also set, allows free
// text again.
//
// OnChange(i) runs when the choice changes: i is the item's index, or -1
// when the text is free text (Selected is then -1 and Text returns the
// text). Space types a space in an editable box rather than opening the
// list.
type Combo struct {
	Items       []string
	Selected    int
	Placeholder string
	Disabled    bool
	Editable    bool        // typed text, filtering the list; free text is allowed
	Filter      bool        // typed text, filtering the list; only an item can be committed
	OnChange    func(i int) // the user (or Select) chose item i; -1 for free text

	app     *App
	rect    Rect
	arrow   Rect // the arrow's own region, set by Draw
	focused bool
	kbOn    bool // had the Tab focus last frame

	free    string // Editable: the free text while Selected is -1
	editing bool
	fresh   bool // the text is untouched, so typing replaces it
	buf     string
	match   []int // the Items the open list shows
	ta      typeahead
}

// typing reports whether the box takes typed text.
func (cb *Combo) typing() bool { return cb.Editable || cb.Filter }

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
// item, else the free text of an Editable box ("" when there is none).
func (cb *Combo) Text() string {
	switch {
	case cb.editing:
		return cb.buf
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
	if cb.Selected >= 0 || !cb.Editable {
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
	if !cb.Disabled && (cb.typing() || len(cb.Items) > 0) {
		on := a.stop(cb, cb.rect, cb.open, nil)
		if on {
			cb.focused = true
		} else if cb.kbOn && a.layer >= a.top() { // a popup over it hides the stop but keeps the focus
			cb.focused = false
		}
		if a.layer >= a.top() {
			cb.kbOn = on
		}
	}
	if cb.editing && (!cb.focused || cb.Disabled) {
		cb.commit()
	}
	open := a.popup != nil && a.popup.owner == nil && cb.isOpen()
	a.note(Node{Role: RoleEdit, Name: cb.Placeholder, Value: cb.Text(), R: cb.rect, Focused: cb.kbOn && !cb.Disabled, Disabled: cb.Disabled})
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
	label, lcol := cb.Text(), tcol
	if label == "" && !cb.editing {
		label, lcol = cb.Placeholder, a.placeholder()
	}
	padL, padR := a.either(12, cellW), a.either(28, 2*cellW)
	room := w - padL - padR
	cb.arrow = Rect{x + w - padR, y, padR, h}
	lh := c.LineHeight(13, false)
	ty := y + (h-lh)/2
	pre := ""
	if cb.editing && cb.typing() && a.composing() {
		pre = a.ime.pre.text
		if cb.fresh {
			label = ""
		}
		label, lcol = label+pre, tcol
	}
	shown := c.Ellipsize(label, room, 13, false)
	c.Text(shown, x+padL, ty, 13, false, lcol)
	if cb.editing {
		tw := c.TextWidth(shown, 13, false)
		cr := Rect{x + padL + tw, ty, a.hair(), lh}
		switch {
		case pre != "" && len(shown) >= len(pre):
			pw := c.TextWidth(shown[len(shown)-len(pre):], 13, false)
			a.caret(cr, th.Text)
			cr = a.imeMark(Rect{cr.X - pw, ty, pw, lh}, tcol)
		case cb.fresh:
			c.Fill(Rect{x + padL, ty, tw, lh}, th.Selection)
		default:
			a.caret(cr, th.Text)
		}
		if cb.typing() {
			a.imeAt(cr)
		}
	}
	ac := th.Muted
	if cb.Disabled {
		ac = th.Faint
	}
	if ar := cb.arrow; !cb.Disabled && c.Hovered(ar) {
		a.round(ar.X, ar.Y+1, ar.W-1, ar.H-2, rad, th.Highlight)
	}
	if cb.typing() { // a split between the text and the arrow says the text is a field
		a.separator(Rect{x + w - padR, y + a.deco(5), a.hair(), h - 2*a.deco(5)}, true, th.Line)
	}
	c.Text("▼", x+w-a.either(22, 2*cellW), y+(h-c.LineHeight(9, false))/2, 9, false, ac)
	return w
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
	a.openPopup(cb.rect.X, cb.listY(), cb.rect.W, cb.Items, cb.Selected, func(i int) {
		cb.Select(i)
		cb.focused = true
	})
	a.dropdown(cb.rect.Y)
}

// refilter shows the list narrowed to the items containing the typed text
// (all of them when not editing or nothing is typed), or closes it when none
// do.
func (cb *Combo) refilter() {
	a := cb.app
	q := ""
	if cb.editing && !cb.fresh {
		q = strings.ToLower(cb.buf)
	}
	cb.match = cb.match[:0]
	var names []string
	cur := -1
	for i, it := range cb.Items {
		if strings.Contains(strings.ToLower(it), q) {
			if i == cb.Selected && !cb.editing || q != "" && cur < 0 {
				cur = len(cb.match)
			}
			cb.match = append(cb.match, i)
			names = append(names, it)
		}
	}
	if len(names) == 0 {
		cb.closeList()
		return
	}
	if cb.isOpenNow() {
		p := a.popup
		p.items, p.current, p.kb, p.first, p.tgt = names, cur, 0, 0, 0
		a.dirty = true
		return
	}
	a.openPopup(cb.rect.X, cb.listY(), cb.rect.W, names, cur, func(i int) {
		idx := cb.match[i]
		cb.editing = false
		cb.Select(idx)
		cb.focused = true
	})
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

func (cb *Combo) begin() {
	if !cb.editing {
		cb.editing, cb.fresh, cb.buf = true, true, cb.Text()
	}
}

// commit ends the edit, keeping the typed text.
func (cb *Combo) commit() {
	if !cb.editing {
		return
	}
	cb.editing = false
	cb.closeList()
	s := cb.buf
	if i := cb.find(s); i >= 0 {
		cb.Select(i)
		return
	}
	if !cb.Editable || cb.Selected < 0 && s == cb.free {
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
	ok := false
	for _, r := range s {
		if r < 32 || r == 127 {
			continue
		}
		cb.begin()
		if cb.fresh {
			cb.buf, cb.fresh = "", false
		}
		cb.buf += string(r)
		ok = true
	}
	if ok {
		cb.refilter()
	}
	return ok
}

// backspace deletes the last typed character, or the whole untouched text.
func (cb *Combo) backspace() {
	cb.begin()
	if cb.fresh {
		cb.buf, cb.fresh = "", false
	} else if r := []rune(cb.buf); len(r) > 0 {
		cb.buf = string(r[:len(r)-1])
	}
	cb.refilter()
}

// listKey is the open list's first look at a key.
func (cb *Combo) listKey(sc int32) bool {
	switch sc {
	case scBackspace:
		cb.backspace()
	case scEscape:
		cb.revert()
	case scReturn, scKPEnter:
		if p := cb.app.popup; p.kb > 0 {
			cb.app.choose(p, p.kb-1)
		} else if cb.editing && !cb.Editable && p.current >= 0 {
			cb.app.choose(p, p.current)
		} else if cb.editing {
			cb.commit()
		} else {
			cb.closeList()
		}
	default:
		return false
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
			return true // the text is a field: a click focuses it, only the arrow opens the list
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
		case cb.typing() && e.Key == scBackspace:
			cb.backspace()
		case cb.typing() && e.Key == scEscape && cb.editing:
			cb.revert()
		case cb.typing() && cb.editing && (e.Key == scReturn || e.Key == scKPEnter):
			cb.commit()
		case cb.typing() && cb.editing && (e.Key == scDown || e.Key == scUp):
			cb.refilter()
		case cb.typing() && cb.editing && (e.Key == scHome || e.Key == scEnd):
			return false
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
