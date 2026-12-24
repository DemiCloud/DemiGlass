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

// editor is what Field and TextArea share for undo: every edit goes through
// edit, typed and undoRedo, so the two behave alike.
type editor interface {
	history() *history
	snapshot() snap // the text and caret
	restore(snap)   // puts a snapshot back, as an edit the app is told of
	hasSel() bool
	insert(s string)
}

// edit runs an edit of kind on e, recording it for undo. typed is the text
// being typed, if any.
func edit(e editor, kind int, typed string, do func()) {
	h := e.history()
	before := e.snapshot()
	h.sync(before.text)
	had := e.hasSel()
	do()
	if after := e.snapshot(); after.text != before.text {
		h.record(before, after, kind, had, typed)
	}
}

// typed is text typed or dropped in by the keyboard.
func typed(e editor, s string) { edit(e, editType, s, func() { e.insert(s) }) }

// undoRedo applies Ctrl+Z or Ctrl+Y.
func undoRedo(e editor, redo bool) {
	now := e.snapshot()
	h := e.history()
	h.sync(now.text)
	if s, ok := h.step(now, redo); ok {
		e.restore(s)
	}
}

func (f *Field) history() *history { return &f.hist }
func (f *Field) snapshot() snap    { return snap{f.Text, 0, f.cur} }
func (f *Field) hasSel() bool      { lo, hi := f.span(); return lo != hi }

func (f *Field) restore(s snap) {
	f.Text, f.cur, f.on = s.text, min(s.col, len(s.text)), false
	if f.OnChange != nil {
		f.OnChange(f.Text)
	}
}

func (t *TextArea) history() *history { return &t.hist }
func (t *TextArea) snapshot() snap    { return snap{t.text(), t.row, t.col} }
func (t *TextArea) hasSel() bool      { lo, hi := t.bounds(pos{t.row, t.col}); return lo != hi }

func (t *TextArea) restore(s snap) {
	t.lines = strings.Split(s.text, "\n")
	t.row = min(s.row, len(t.lines)-1)
	t.col = min(s.col, len(t.lines[t.row]))
	t.on, t.changed = false, true
}
