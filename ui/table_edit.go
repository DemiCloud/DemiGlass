package ui

// cellEdit is the text field laid over a table cell being edited.
type cellEdit struct {
	f        Field
	row, col int    // the cell, as indexes into the app's data and Columns
	key      string // the row's Key, to find it again when the data changes
	orig     string
	r        Rect // where it was drawn, empty when the cell is out of view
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
	if e := t.endEdit(); e != nil && e.f.Text != e.orig && t.OnEdit != nil {
		t.OnEdit(e.row, e.col, e.f.Text)
	}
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
		a.drawFieldIn(&e.f, x, y, cp.w, t.rowH, false)
		return
	}
	a.focusSeen = true
}

// cellEditKey handles the keys that end a cell edit; it runs before the
// focus keys so Tab commits instead of leaving the editor.
func (a *App) cellEditKey(sc int32, ctrl, alt bool) bool {
	t := a.cellEd
	if t == nil || t.ed == nil || a.focus != &t.ed.f || a.popup != nil || ctrl || alt {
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
