package ui

// Edit menu actions.
const (
	menuUndo = iota
	menuRedo
	menuCut
	menuCopy
	menuPaste
	menuDelete
	menuAll
)

// editItems is the standard edit menu. have is whether anything is
// selected, empty whether there is no text; canUndo and canRedo say whether
// those stacks have a step; ro greys the edits.
func editItems(have, empty, canUndo, canRedo, ro bool, do func(act int)) []MenuItem {
	noPaste := ro || sys == nil || getClipboard() == ""
	it := func(label, key string, off bool, act int) MenuItem {
		return MenuItem{Label: label, Shortcut: key, Disabled: off, Do: func() { do(act) }}
	}
	return []MenuItem{
		it(lang.Undo, "Ctrl+Z", ro || !canUndo, menuUndo),
		it(lang.Redo, "Ctrl+Y", ro || !canRedo, menuRedo),
		{Separator: true},
		it(lang.Cut, "Ctrl+X", ro || !have, menuCut),
		it(lang.Copy, "Ctrl+C", !have, menuCopy),
		it(lang.Paste, "Ctrl+V", noPaste, menuPaste),
		it(lang.Delete, "Del", ro || !have, menuDelete),
		{Separator: true},
		it(lang.SelectAll, "Ctrl+A", empty, menuAll),
	}
}

// rightClickAt focuses f, moves the caret to the pointer unless that is
// inside the selection, and queues the edit menu.
func (f *Field) rightClickAt(a *App) {
	a.focus, a.focusArea = f, nil
	f.hist.sync(f.Text)
	lo, hi := f.span()
	if c := f.colAt(a, a.mx); lo == hi || c < lo || c > hi {
		f.cur, f.anchor, f.on = c, pos{0, c}, false
		lo, hi = c, c
	}
	items := editItems(lo != hi && !f.Password, f.Text == "", len(f.hist.undo) > 0, len(f.hist.redo) > 0, f.ReadOnly, func(act int) {
		switch act {
		case menuUndo, menuRedo:
			undoRedo(f, act == menuRedo)
		case menuCut:
			f.key(scX, true)
		case menuCopy:
			f.keyRaw(scC, true)
		case menuPaste:
			f.key(scV, true)
		case menuDelete:
			edit(f, editOther, "", func() {
				if f.deleteSel() && f.OnChange != nil {
					f.OnChange(f.Text)
				}
			})
		case menuAll:
			f.keyRaw(scA, true)
		}
	})
	a.menuAt = func() { a.openItems(a.mx, a.my, items, nil); a.dirty = true }
}

// rightClickAt is Field.rightClickAt for a text area.
func (t *TextArea) rightClickAt(a *App) {
	a.focusArea, a.focus = t, nil
	t.hist.sync(t.text())
	lo, hi := t.bounds(pos{t.row, t.col})
	r, c := t.at(a.mx, a.my)
	if p := (pos{r, c}); lo == hi || p.before(lo) || hi.before(p) {
		t.row, t.col, t.anchor, t.on = r, c, p, false
		lo, hi = p, p
	}
	items := editItems(lo != hi, t.text() == "", len(t.hist.undo) > 0, len(t.hist.redo) > 0, t.ReadOnly, func(act int) {
		switch act {
		case menuUndo, menuRedo:
			undoRedo(t, act == menuRedo)
		case menuCut:
			t.key(scX, true, 10)
		case menuCopy:
			t.keyRaw(scC, true, 10)
		case menuPaste:
			t.key(scV, true, 10)
		case menuDelete:
			edit(t, editOther, "", func() { t.deleteSel() })
		case menuAll:
			t.keyRaw(scA, true, 10)
		}
	})
	a.menuAt = func() { a.openItems(a.mx, a.my, items, nil); a.dirty = true }
}
