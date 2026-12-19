package ui

import (
	"strings"
	"unicode"
)

// Edit kinds, for coalescing a run of them into one undo step.
const (
	editOther  = iota // its own step: paste, cut, a replaced selection
	editType          // typed characters
	editDelete        // backspace or delete
)

const maxUndo = 200

// snap is a text and its caret.
type snap struct {
	text     string
	row, col int
}

// history is the undo and redo stacks of a Field or TextArea. text is the
// text as the last recorded edit left it: if the app has assigned another
// since, the stacks no longer apply and are dropped.
type history struct {
	undo, redo []snap
	text       string
	known      bool
	kind       int
	row, col   int // the caret the last edit left
}

// sync drops the stacks if cur is not what the history last saw.
func (h *history) sync(cur string) {
	if !h.known || h.text != cur {
		*h = history{text: cur, known: true}
	}
}

// record notes that an edit of kind turned before into after. A run of
// typing, or of deleting, with the caret where the last edit left it
// joins that edit's step.
func (h *history) record(before, after snap, kind int, hadSel bool, typed string) {
	join := kind != editOther && !hadSel && h.kind == kind && len(h.undo) > 0 &&
		h.row == before.row && h.col == before.col
	if join && kind == editType && typed != "" && unicode.IsSpace([]rune(typed)[0]) {
		join = false
	}
	if !join {
		h.undo = append(h.undo, before)
		if len(h.undo) > maxUndo {
			h.undo = h.undo[1:]
		}
	}
	h.redo = h.redo[:0]
	h.kind, h.row, h.col, h.text = kind, after.row, after.col, after.text
}

// step moves one step back (redo false) or forward from now, returning the
// state to show.
func (h *history) step(now snap, redo bool) (snap, bool) {
	from, to := &h.undo, &h.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 {
		return snap{}, false
	}
	s := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, now)
	h.text, h.kind, h.row, h.col = s.text, editOther, s.row, s.col
	return s, true
}

// undoKey reports whether sc with ctrl is Undo or Redo, and which.
func undoKey(sc int32, ctrl bool) (isUndo, isRedo bool) {
	switch {
	case !ctrl:
	case sc == scZ && shiftHeld, sc == scY:
		return false, true
	case sc == scZ:
		return true, false
	}
	return false, false
}

// snapshot is the field's state.
func (f *Field) snapshot() snap { return snap{f.Text, 0, f.cur} }

// edit runs an edit of kind on f, recording it for undo. typed is the text
// being typed, if any.
func (f *Field) edit(kind int, typed string, do func()) {
	f.hist.sync(f.Text)
	before := f.snapshot()
	lo, hi := f.span()
	do()
	if f.Text != before.text {
		f.hist.record(before, f.snapshot(), kind, lo != hi, typed)
	}
}

// typed is text typed or dropped in by the keyboard.
func (f *Field) typed(s string) { f.edit(editType, s, func() { f.insert(s) }) }

// undoRedo applies Ctrl+Z or Ctrl+Y.
func (f *Field) undoRedo(redo bool) {
	f.hist.sync(f.Text)
	s, ok := f.hist.step(f.snapshot(), redo)
	if !ok {
		return
	}
	f.Text, f.cur, f.on = s.text, min(s.col, len(s.text)), false
	if f.OnChange != nil {
		f.OnChange()
	}
}

func (t *TextArea) snapshot() snap { return snap{t.text(), t.row, t.col} }

// edit is Field.edit for a text area.
func (t *TextArea) edit(kind int, typed string, do func()) {
	t.hist.sync(t.text())
	before := t.snapshot()
	lo, hi := t.bounds(pos{t.row, t.col})
	do()
	if after := t.snapshot(); after.text != before.text {
		t.hist.record(before, after, kind, lo != hi, typed)
	}
}

// typed is text typed or dropped in by the keyboard.
func (t *TextArea) typed(s string) { t.edit(editType, s, func() { t.insert(s) }) }

// undoRedo applies Ctrl+Z or Ctrl+Y.
func (t *TextArea) undoRedo(redo bool) {
	t.hist.sync(t.text())
	s, ok := t.hist.step(t.snapshot(), redo)
	if !ok {
		return
	}
	t.lines = strings.Split(s.text, "\n")
	t.row = min(s.row, len(t.lines)-1)
	t.col = min(s.col, len(t.lines[t.row]))
	t.on, t.changed = false, true
}
