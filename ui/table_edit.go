package ui

import (
	"strings"
	"time"
)

// cellEdit is the text field laid over a table cell being edited.
type cellEdit struct {
	f        Field
	row, col int    // the cell, as indexes into the app's data and Columns
	key      string // the row's Key, to find it again when the data changes
	orig     string
	r        Rect // where it was drawn, empty when the cell is out of view

	items  []string // the drop-down's choices, none for a plain text field
	free   bool     // typed text is allowed besides the choices
	typed  bool     // the text was changed, so the list is narrowed to it
	match  []int    // the items the open list shows
	openIt bool     // the list is still to be opened, at the next draw
	pop    *popup   // the open list
	arrow  Rect     // the arrow that opens it, set by drawChoiceEdit

	dp *DatePicker // a date cell: owns the calendar and parses the text; never drawn
}

// editable reports whether the cell at row, col can be edited now.
func (t *Table) editable(row, col int) bool {
	return t.Editable != nil && row >= 0 && row < t.n && row < len(t.pos) && t.pos[row] >= 0 &&
		col >= 0 && col < len(t.Columns) && !t.Columns[col].Hidden && t.Editable(row, col)
}

// Edit starts editing a cell in place, as F2, Enter and a double click do on
// an editable cell: a text field over the cell holds its text, selected. It
// commits any edit in progress first. It reports false, and does nothing,
// when the cell is not editable or not shown. Enter, Tab and a click
// elsewhere commit to OnEdit (only if the text changed); Esc cancels.
func (t *Table) Edit(row, col int) bool {
	t.init()
	a := t.app
	if a == nil || t.rowH == 0 {
		return false
	}
	t.commitEdit()
	if !t.editable(row, col) {
		return false
	}
	e := &cellEdit{row: row, col: col, orig: t.Cell(row, col)}
	if t.Key != nil {
		e.key = t.Key(row)
	}
	if t.Choices != nil {
		e.items, e.free = t.Choices(row, col)
		e.openIt = len(e.items) > 0 && !e.free
	}
	if t.DateFormat != nil && len(e.items) == 0 {
		if l := t.DateFormat(row, col); l != "" {
			e.dp = &DatePicker{Format: l, app: a, always: true}
			e.dp.OnChange = func(d time.Time) {
				if t.ed == e {
					e.f.Text = ""
					if !d.IsZero() {
						e.f.Text = d.Format(l)
					}
					t.commitEdit()
				}
			}
			e.f.OnChange = func(string) {
				if t.ed == e && e.dp.isOpen() {
					if d, ok := e.dp.parse(e.f.Text); ok && !d.IsZero() {
						cal := a.popup.cal
						cal.cur, cal.mode = d, calDays
					}
				}
				a.dirty = true
			}
		}
	}
	if len(e.items) > 0 {
		e.f.OnChange = func(string) {
			e.typed = true
			if t.ed == e && e.r.W > 0 {
				t.openChoices(e.r.X, e.r.Y, e.r.W)
			}
		}
	}
	e.f.Text = e.orig
	e.f.anchor, e.f.cur, e.f.on = pos{0, 0}, len(e.f.Text), true
	t.ed = e
	a.focus, a.focusArea, a.focusKey = &e.f, nil, nil
	a.cellEd = t
	t.focused = true
	t.sel = map[int]bool{row: true}
	t.cur, t.anc, t.curCol = row, row, col
	t.reveal(t.pos[row])
	for _, cp := range t.cols {
		if cp.idx != col {
			continue
		}
		if cp.x < t.scrollX {
			t.scrollX = cp.x
		} else if cp.x+cp.w > t.scrollX+t.rect.W {
			t.scrollX = max(0, cp.x+cp.w-t.rect.W)
		}
	}
	t.changed()
	return true
}

// Editing reports the cell being edited, if any.
func (t *Table) Editing() (row, col int, ok bool) {
	if t.ed == nil {
		return -1, -1, false
	}
	return t.ed.row, t.ed.col, true
}

func (t *Table) endEdit() *cellEdit {
	e := t.ed
	if e == nil {
		return nil
	}
	t.ed = nil
	if a := t.app; a != nil {
		if a.focus == &e.f {
			a.focus = nil
		}
		if a.cellEd == t {
			a.cellEd = nil
		}
		a.dirty = true
	}
	return e
}

// commitEdit ends the edit, reporting the text to OnEdit if it changed.
func (t *Table) commitEdit() {
	if e := t.endEdit(); e != nil && e.dp != nil {
		t.commitDate(e)
	} else if e != nil && e.f.Text != e.orig && t.OnEdit != nil {
		txt, listed := e.f.Text, false
		for _, it := range e.items { // a typed item takes the item's own spelling
			if strings.EqualFold(it, txt) {
				txt, listed = it, true
			}
		}
		if len(e.items) > 0 && !e.free && !listed {
			return // only a listed item can be committed
		}
		if txt != e.orig {
			t.OnEdit(e.row, e.col, txt)
		}
	}
}

// commitDate reports a date cell's edit: the text read in the cell's layout
// and written back in it, so "2/3/2026" in an ISO column is "2026-03-02".
// Text that is no date is dropped.
func (t *Table) commitDate(e *cellEdit) {
	if t.OnEdit == nil {
		return
	}
	d, ok := e.dp.parse(e.f.Text)
	if !ok {
		return
	}
	txt := ""
	if !d.IsZero() {
		txt = d.Format(e.dp.layout())
	}
	was := strings.TrimSpace(e.orig)
	if od, ok := e.dp.parse(was); ok && !od.IsZero() {
		was = od.Format(e.dp.layout())
	}
	if txt != was {
		t.OnEdit(e.row, e.col, txt)
	}
}

// openCalendar opens the calendar of the edited date cell under the cell at
// x, y, w wide, on the day the text holds, else the cell's own, else today.
func (t *Table) openCalendar(x, y, w int32) {
	e := t.ed
	if e == nil || e.dp == nil || e.dp.isOpen() {
		return
	}
	dp := e.dp
	dp.rect = Rect{x, y, w, t.rowH}
	dp.Value = time.Time{}
	if d, ok := dp.parse(e.f.Text); ok {
		dp.Value = d
	}
	dp.open()
	t.app.dirty = true
}

// openChoices opens the drop-down of the edited cell's choices under the
// cell at x, y, w wide; picking one commits it.
func (t *Table) openChoices(x, y, w int32) {
	e, a := t.ed, t.app
	q := ""
	if e.typed {
		q = strings.ToLower(e.f.Text)
	}
	e.match = e.match[:0]
	var names []string
	cur := -1
	for i, it := range e.items {
		if !strings.Contains(strings.ToLower(it), q) {
			continue
		}
		if cur < 0 && (q != "" || strings.EqualFold(it, e.f.Text)) {
			cur = len(names)
		}
		e.match = append(e.match, i)
		names = append(names, it)
	}
	a.dirty = true
	if len(names) == 0 { // nothing matches: no list, and the edit goes on
		if e.pop != nil && a.popup == e.pop {
			a.popup = nil
		}
		e.pop = nil
		return
	}
	if e.pop != nil && a.popup == e.pop {
		e.pop.items, e.pop.current, e.pop.kb, e.pop.first, e.pop.tgt = names, cur, 0, 0, 0
		return
	}
	a.openPopup(x, y+t.rowH+a.uy(a.metrics().DropGap), w, names, cur, func(i int) {
		if t.ed == e {
			e.f.Text = e.items[e.match[i]]
			t.commitEdit()
		}
	})
	a.dropdown(y)
	e.pop = a.popup
	e.pop.onKey = func(sc int32) bool { return t.choiceKey(e, sc) }
}

// choiceKey is the open list's first look at a key: the keys that edit the
// text go to the field, and Enter takes the highlighted match unless the
// editor allows free text and the arrow keys are on nothing.
func (t *Table) choiceKey(e *cellEdit, sc int32) bool {
	if t.ed != e {
		return false
	}
	switch sc {
	case scBackspace, scDelete, scLeft, scRight, scHome, scEnd:
		e.f.key(sc, ctrlHeld)
	case scReturn, scKPEnter:
		p := t.app.popup
		switch {
		case p.kb > 0:
			t.app.choose(p, p.kb-1)
		case !e.free && p.current >= 0:
			t.app.choose(p, p.current)
		case e.free:
			t.app.popup, e.pop = nil, nil
			t.commitEdit()
		default:
			return false
		}
	default:
		return false
	}
	return true
}

// cancelEdit ends the edit and drops what was typed.
func (t *Table) cancelEdit() { t.endEdit() }

// resolveEdit follows the edited row through a data change: by Key when the
// table has one, else by index. The edit is dropped if the row is gone,
// filtered out, or its column hidden.
func (t *Table) resolveEdit(n int) {
	e := t.ed
	if e == nil {
		return
	}
	if t.Key != nil {
		e.row = t.rowOfKey(e.key, n)
	}
	if e.row < 0 || e.row >= n || e.row >= len(t.pos) || t.pos[e.row] < 0 ||
		e.col >= len(t.Columns) || t.Columns[e.col].Hidden {
		t.cancelEdit()
	}
}

// rowOfKey is the row whose Key is k among the first n, or -1.
func (t *Table) rowOfKey(k string, n int) int {
	for r := 0; r < n; r++ {
		if t.Key(r) == k {
			return r
		}
	}
	return -1
}

// drawEdit draws the editor over its cell. An editor whose focus went
// elsewhere (a click on another control) commits.
func (t *Table) drawEdit(c *Canvas, r, body Rect) {
	e := t.ed
	if e == nil {
		return
	}
	a := c.a
	if a.focus != &e.f {
		t.commitEdit()
		return
	}
	if e.pop != nil && a.popup != e.pop { // the list closed without a pick
		e.pop = nil
		if !e.free {
			t.cancelEdit()
			return
		}
	}
	e.r = Rect{}
	di := t.pos[e.row]
	y := body.Y + int32(di-t.top)*t.rowH
	if di < t.top || y >= body.Y+body.H {
		a.focusSeen = true // scrolled out of view: it keeps the keys
		return
	}
	for _, cp := range t.cols {
		if cp.idx != e.col {
			continue
		}
		x := r.X + cp.x - t.scrollX
		e.r = Rect{x, y, cp.w, t.rowH}
		if len(e.items) == 0 {
			a.drawFieldIn(&e.f, x, y, cp.w, t.rowH, false)
		} else {
			t.drawChoiceEdit(c, e, x, y, cp.w)
		}
		return
	}
	a.focusSeen = true
}

// drawChoiceEdit draws a drop-down editor over a cell: a text field with an
// arrow when typing is allowed, else the cell's text in a box with an arrow.
func (t *Table) drawChoiceEdit(c *Canvas, e *cellEdit, x, y, w int32) {
	a := c.a
	th := a.theme
	m := a.metrics()
	aw := a.ux(m.DropW)
	e.arrow = Rect{x + w - aw, y, aw, t.rowH}
	a.drawFieldIn(&e.f, x, y, w-aw, t.rowH, false)
	c.Text("▼", x+w-aw+a.ux(m.PadSmall), y+(t.rowH-c.LineHeight(9, false))/2, 9, false, th.Muted)
	a.onClick(e.arrow.X, e.arrow.Y, e.arrow.W, e.arrow.H, func(bool) {
		switch {
		case t.ed != e:
		case e.dp != nil:
			t.openCalendar(x, y, w)
		case e.pop == nil:
			t.openChoices(x, y, w)
		}
	})
	if e.openIt {
		e.openIt = false
		t.openChoices(x, y, w)
	}
}

// cellEditKey handles the keys that end a cell edit; it runs before the
// focus keys so Tab commits instead of leaving the editor.
func (a *App) cellEditKey(sc int32, ctrl, alt bool) bool {
	t := a.cellEd
	if t == nil || t.ed == nil || a.focus != &t.ed.f || a.popup != nil || ctrl {
		return false
	}
	if e := t.ed; (len(e.items) > 0 || e.dp != nil) && (sc == scF4 || alt && sc == scDown) {
		if r := e.r; r.W > 0 {
			if e.dp != nil {
				t.openCalendar(r.X, r.Y, r.W)
			} else {
				t.openChoices(r.X, r.Y, r.W)
			}
		}
		return true
	}
	if alt {
		return false
	}
	switch sc {
	case scReturn, scKPEnter:
		t.commitEdit()
	case scEscape:
		t.cancelEdit()
	case scTab:
		t.editStep(shiftHeld)
	default:
		return false
	}
	return true
}

// editStep commits and moves the edit to the next (or previous) editable
// cell in reading order; at the last one it just commits.
func (t *Table) editStep(back bool) {
	e := t.ed
	row, col, ok := t.nextEditable(e.row, e.col, back)
	key := ""
	if ok && t.Key != nil {
		key = t.Key(row)
	}
	t.commitEdit()
	if !ok {
		return
	}
	if t.Key != nil {
		if row = t.rowOfKey(key, t.Len()); row < 0 {
			return
		}
	}
	t.Edit(row, col)
}

func (t *Table) nextEditable(row, col int, back bool) (int, int, bool) {
	k := -1
	for i, cp := range t.cols {
		if cp.idx == col {
			k = i
		}
	}
	if k < 0 || row >= len(t.pos) || t.pos[row] < 0 {
		return 0, 0, false
	}
	di := t.pos[row]
	for {
		if back {
			if k--; k < 0 {
				di, k = di-1, len(t.cols)-1
			}
		} else if k++; k >= len(t.cols) {
			di, k = di+1, 0
		}
		if di < 0 || di >= len(t.order) {
			return 0, 0, false
		}
		if r, c := t.order[di], t.cols[k].idx; t.editable(r, c) {
			return r, c, true
		}
	}
}
