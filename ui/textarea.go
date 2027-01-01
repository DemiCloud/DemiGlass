package ui

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// TextArea is an editable multi-line text in the monospaced face: a
// manifest, a batch file.
// clickRun counts presses in quick succession at one spot.
type clickRun struct {
	at   time.Time
	x, y int32
	n    int
}

// hit records a press at the mouse and returns how many in a row it is.
func (c *clickRun) hit(a *App) int {
	now := a.now()
	near := absW(a.mx-c.x) <= a.px(4) && absW(a.my-c.y) <= a.px(4)
	if c.n > 0 && near && now.Sub(c.at) <= 400*time.Millisecond {
		c.n++
	} else {
		c.n = 1
	}
	c.at, c.x, c.y = now, a.mx, a.my
	return c.n
}

type TextArea struct {
	clicks        clickRun
	grows         int32     // lines visible, as last drawn
	scrolled      time.Time // when a drag last scrolled the view
	lines         []string
	row, col      int // the caret: a line, and a byte offset in it
	top           int // the first line shown
	left          int // the first column shown (runes)
	changed       bool
	NoLineNumbers bool // hide the line-number gutter
	ReadOnly      bool // can be selected, copied and scrolled, not typed in
	Disabled      bool // greyed out: no focus, no input
	selection
	hist history // undo and redo

	// Where the text was last drawn, to place the mouse.
	gx, gy, glh, gcw, gtx int32

	bar    barDrag
	by, bh int32   // where the scrollbar was last drawn
	hbar   barDrag // the horizontal bar's drag
	hx, hw int32   // where the horizontal bar was last drawn
	hbarY  int32
	gcols  int       // columns visible, as last drawn
	maxw   int       // the longest line, in runes, as last drawn
	seen   pos       // the caret when the view last followed it
	hl     [][]Token // syntax colours per line, when the text has any

	recolor Highlighter // recomputes hl when the lines differ from hlSrc
	hlSrc   []string    // the lines hl was computed from
}

// NewTextArea returns a multi-line editor holding s.
func NewTextArea(s string) *TextArea {
	t := &TextArea{}
	t.set(s)
	return t
}

// Changed reports whether the text was edited since it was last set, whether
// by the user or by a call that replaced it.
func (t *TextArea) Changed() bool { return t.changed }

func (t *TextArea) set(s string) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	t.lines = strings.Split(strings.ReplaceAll(s, "\t", "    "), "\n")
	t.row, t.col, t.top, t.left, t.changed, t.on = 0, 0, 0, 0, false, false
}

// ready gives a zero TextArea its one empty line.
func (t *TextArea) ready() {
	if len(t.lines) == 0 {
		t.lines = []string{""}
	}
}

func (t *TextArea) text() string { return strings.Join(t.lines, "\n") }

// SetHighlighter colours the text with h; nil draws it plain.
func (t *TextArea) SetHighlighter(h Highlighter) {
	t.recolor, t.hlSrc = h, nil
}

// colorEdits colours the text again if it changed since it was last coloured.
// Checking at draw time catches every way of editing.
func (t *TextArea) colorEdits() {
	if t.recolor == nil {
		t.hl = nil
		return
	}
	if t.hlSrc != nil && slices.Equal(t.hlSrc, t.lines) {
		return
	}
	t.hlSrc = slices.Clone(t.lines)
	t.hl = highlight(t.recolor, t.hlSrc)
}

// insert types s at the caret; newlines split the line.
func (t *TextArea) insert(s string) {
	t.ready()
	t.deleteSel()
	s = strings.ReplaceAll(cleanPaste(s), "\t", "    ")
	parts := strings.Split(s, "\n")
	line := t.lines[t.row]
	head, tail := line[:t.col], line[t.col:]
	if len(parts) == 1 {
		t.lines[t.row] = head + s + tail
		t.col += len(s)
	} else {
		ins := make([]string, len(parts))
		ins[0] = head + parts[0]
		copy(ins[1:], parts[1:])
		ins[len(ins)-1] += tail
		t.lines = append(t.lines[:t.row], append(ins, t.lines[t.row+1:]...)...)
		t.row += len(parts) - 1
		t.col = len(parts[len(parts)-1])
	}
	t.changed = true
}

// selected is the selected text.
func (t *TextArea) selected() string {
	lo, hi := t.bounds(pos{t.row, t.col})
	if lo == hi {
		return ""
	}
	if lo.row == hi.row {
		return t.lines[lo.row][lo.col:hi.col]
	}
	out := []string{t.lines[lo.row][lo.col:]}
	out = append(out, t.lines[lo.row+1:hi.row]...)
	return strings.Join(append(out, t.lines[hi.row][:hi.col]), "\n")
}

// deleteSel removes the selection, reporting whether there was one.
func (t *TextArea) deleteSel() bool {
	lo, hi := t.bounds(pos{t.row, t.col})
	t.on = false
	if lo == hi || hi.row >= len(t.lines) {
		return false
	}
	t.lines[lo.row] = t.lines[lo.row][:lo.col] + t.lines[hi.row][hi.col:]
	t.lines = append(t.lines[:lo.row+1], t.lines[hi.row+1:]...)
	t.row, t.col, t.changed = lo.row, lo.col, true
	return true
}

// key handles an editing or moving key; page is the lines shown.
func (t *TextArea) key(sc int32, ctrl bool, page int) bool {
	sc, ctrl = clipKey(sc, ctrl)
	if t.Disabled {
		return false
	}
	if !t.ReadOnly {
		if u, r := undoKey(sc, ctrl); u || r {
			undoRedo(t, r)
			return true
		}
		kind := -1
		switch {
		case sc == scBackspace || sc == scDelete:
			kind = editDelete
		case sc == scReturn || sc == scKPEnter || sc == scTab || ctrl && (sc == scX || sc == scV):
			kind = editOther
		}
		if kind >= 0 {
			ok := false
			edit(t, kind, "", func() { ok = t.keyRaw(sc, ctrl, page) })
			return ok
		}
	}
	return t.keyRaw(sc, ctrl, page)
}

func (t *TextArea) keyRaw(sc int32, ctrl bool, page int) bool {
	if t.ReadOnly {
		switch sc {
		case scReturn, scKPEnter, scTab, scBackspace, scDelete:
			return false
		case scV:
			if ctrl {
				return false
			}
		}
	}
	line := t.lines[t.row]
	clampCol := func() { t.col = min(t.col, len(t.lines[t.row])) }
	switch sc {
	case scLeft, scRight, scUp, scDown, scPageUp, scPageDown, scHome, scEnd:
		if lo, hi := t.bounds(pos{t.row, t.col}); lo != hi && !shiftHeld && (sc == scLeft || sc == scRight) {
			t.on = false
			if sc == scLeft {
				t.row, t.col = lo.row, lo.col
			} else {
				t.row, t.col = hi.row, hi.col
			}
			return true
		}
		t.begin(pos{t.row, t.col})
	}
	switch sc {
	case scA:
		if !ctrl {
			return false
		}
		last := len(t.lines) - 1
		t.anchor, t.on = pos{}, true
		t.row, t.col = last, len(t.lines[last])
	case scC, scX:
		if !ctrl {
			return false
		}
		clipboard(t.selected())
		if sc == scX && !t.ReadOnly {
			t.deleteSel()
			t.changed = true
		}
	case scLeft:
		switch {
		case t.col > 0:
			if ctrl {
				t.col = prevWord(line, t.col)
			} else {
				t.col = prevStop(line, t.col)
			}
		case t.row > 0:
			t.row--
			t.col = len(t.lines[t.row])
		}
	case scRight:
		switch {
		case t.col < len(line):
			if ctrl {
				t.col = nextWord(line, t.col)
			} else {
				t.col = nextStop(line, t.col)
			}
		case t.row < len(t.lines)-1:
			t.row, t.col = t.row+1, 0
		}
	case scUp:
		if t.row > 0 {
			t.row--
			clampCol()
		}
	case scDown:
		if t.row < len(t.lines)-1 {
			t.row++
			clampCol()
		}
	case scPageUp:
		t.row = max(0, t.row-page)
		clampCol()
	case scPageDown:
		t.row = min(len(t.lines)-1, t.row+page)
		clampCol()
	case scHome:
		if ctrl {
			t.row = 0
		}
		t.col = 0
	case scEnd:
		if ctrl {
			t.row = len(t.lines) - 1
		}
		t.col = len(t.lines[t.row])
	case scReturn, scKPEnter:
		t.deleteSel()
		line = t.lines[t.row]
		// Keep the line's indentation.
		indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
		t.insert("\n" + indent[:min(len(indent), t.col)])
	case scTab:
		t.insert("    ")
	case scBackspace:
		switch {
		case t.deleteSel():
		case t.col > 0:
			to := prevStop(line, t.col)
			if ctrl {
				to = prevWord(line, t.col)
			}
			t.lines[t.row] = line[:to] + line[t.col:]
			t.col = to
		case t.row > 0:
			prev := t.lines[t.row-1]
			t.lines[t.row-1] = prev + line
			t.lines = append(t.lines[:t.row], t.lines[t.row+1:]...)
			t.row--
			t.col = len(prev)
		}
		t.changed = true
	case scDelete:
		switch {
		case t.deleteSel():
		case t.col < len(line):
			to := nextStop(line, t.col)
			if ctrl {
				to = nextWord(line, t.col)
			}
			t.lines[t.row] = line[:t.col] + line[to:]
		case t.row < len(t.lines)-1:
			t.lines[t.row] = line + t.lines[t.row+1]
			t.lines = append(t.lines[:t.row+1], t.lines[t.row+2:]...)
		}
		t.changed = true
	case scV:
		if !ctrl {
			return false
		}
		t.insert(getClipboard())
	default:
		return false
	}
	return true
}

// axNode is the area as a screen reader sees it: its whole text, with the
// caret and selection as offsets in it.
func (t *TextArea) axNode(r Rect, focused bool) Node {
	at := func(p pos) int {
		n := 0
		for _, l := range t.lines[:p.row] {
			n += utf8.RuneCountInString(l) + 1
		}
		return n + utf8.RuneCountInString(t.lines[p.row][:p.col])
	}
	n := Node{Role: RoleEdit, Value: t.text(), R: r, Focused: focused, Disabled: t.Disabled, text: true, multiline: true}
	cur := pos{t.row, t.col}
	lo, hi := t.bounds(cur)
	n.caret, n.from, n.to = at(cur), at(lo), at(hi)
	if lo == hi {
		n.from, n.to = n.caret, n.caret
	}
	if !t.Disabled {
		n.sel = func(from, to int) {
			t.ready()
			a, b := t.posAt(from), t.posAt(to)
			t.anchor, t.row, t.col, t.on = a, b.row, b.col, from != to
		}
	}
	return n
}

// posAt is the position of rune offset i in the whole text.
func (t *TextArea) posAt(i int) pos {
	i = max(i, 0)
	for row, l := range t.lines {
		n := utf8.RuneCountInString(l)
		if i <= n {
			return pos{row, len(string([]rune(l)[:i]))}
		}
		i -= n + 1
	}
	last := len(t.lines) - 1
	return pos{last, len(t.lines[last])}
}

// drawTextArea draws t in a box, keeping the caret in view, and places
// the caret where a click lands.
func (a *App) drawTextArea(t *TextArea, x, y, w, h int32, focused bool) {
	t.ready()
	if a.focusArea == t && a.behindModal() {
		a.focusArea, focused = nil, false
	}
	if a.focusArea == t {
		a.focusSeen = true
	}
	if !t.Disabled && a.layer >= a.top() {
		a.stop(t, Rect{x, y, w, h}, nil, nil)
		a.stops[len(a.stops)-1].area = t
	}
	tcol := a.theme.Text
	if t.Disabled {
		focused, tcol = false, a.theme.Faint
	}
	a.round(x, y, w, h, a.deco(6), a.theme.Background)
	if focused {
		a.panel(x, y, w, h, a.deco(6), a.hair(), a.theme.Accent, a.theme.Background)
	}
	pad := a.either(10, 0) // a terminal has no room for padding
	lh := a.lineHeight(12, false) + a.deco(3)
	cw := a.monoWidth()
	rows := max(1, int((h-2*pad)/lh))
	gutter := a.either(36, 4*cellW) // line numbers
	if t.NoLineNumbers {
		gutter = 0
	}
	cols := max(10, int((w-2*pad-gutter)/cw))
	t.grows = int32(rows)
	if a.ax.on { // joining the lines is only worth it for a screen reader
		defer func() { a.note(t.axNode(Rect{x, y, w, h}, focused)) }()
	}
	if a.dragArea == t {
		// A drag held above or below the box keeps scrolling and selecting.
		below, above := a.my > y+h-pad, a.my < y+pad
		if now := a.now(); (below || above) && now.Sub(t.scrolled) >= 40*time.Millisecond {
			if below && t.top+rows < len(t.lines) {
				t.top++
				t.row, t.col = t.at(a.mx, t.gy+int32(rows-1)*lh)
			} else if above && t.top > 0 {
				t.top--
				t.row, t.col = t.at(a.mx, t.gy)
			}
			t.on = pos{t.row, t.col} != t.anchor
			t.scrolled = now
		}
		a.dirty = a.dirty || below || above
	}
	// Follow the caret, but only when it has moved: the wheel and the
	// scrollbar may have taken the view away from it.
	ccol := utf8.RuneCountInString(t.lines[t.row][:t.col])
	if cp := (pos{t.row, t.col}); cp != t.seen {
		t.seen = cp
		if t.row < t.top {
			t.top = t.row
		}
		if t.row >= t.top+rows {
			t.top = t.row - rows + 1
		}
		if ccol < t.left {
			t.left = ccol
		}
		if ccol >= t.left+cols {
			t.left = ccol - cols + 1
		}
	}
	t.top = max(0, min(t.top, len(t.lines)-1))
	t.maxw = 0
	for _, l := range t.lines {
		t.maxw = max(t.maxw, utf8.RuneCountInString(l))
	}
	t.gcols = cols
	t.left = max(0, min(t.left, t.maxw-cols))
	tx := x + pad + gutter
	t.gx, t.gy, t.glh, t.gcw, t.gtx = x, y+pad, lh, cw, tx
	a.pushClip(x, y, w, h)
	ly := y + pad
	t.colorEdits()
	for i := t.top; i < len(t.lines) && i < t.top+rows; i++ {
		if !t.NoLineNumbers {
			n := itoa(i + 1)
			a.monoText(n, tx-a.either(10, cellW)-cw*int32(len(n)), ly, a.theme.Faint)
		}
		r := []rune(t.lines[i])
		if lo, hi := t.bounds(pos{t.row, t.col}); focused && lo != hi && i >= lo.row && i <= hi.row {
			c0, c1 := 0, len(r)+1 // the line break is selected too
			if i == lo.row {
				c0 = utf8.RuneCountInString(t.lines[i][:lo.col])
			}
			if i == hi.row {
				c1 = utf8.RuneCountInString(t.lines[i][:hi.col])
			}
			a.fill(tx+cw*int32(max(c0, t.left)-t.left), ly, cw*int32(max(0, c1-max(c0, t.left))), lh, a.theme.Selection)
		}
		// Pending IME text sits in the caret's line and is underlined.
		pn := 0
		if focused && i == t.row && !t.ReadOnly && a.composing() {
			pr := []rune(a.ime.pre.text)
			pn = len(pr)
			r = append(r[:ccol:ccol], append(pr, r[ccol:]...)...)
		}
		if t.left < len(r) {
			if pn == 0 && len(t.hl) == len(t.lines) {
				a.drawSpans(r, t.hl[i], t.left, tx, ly, cw, tcol)
			} else {
				a.monoText(string(r[t.left:]), tx, ly, tcol)
			}
		}
		if focused && i == t.row && !t.ReadOnly {
			ci, ch := ccol, lh-a.deco(2)
			if pn > 0 {
				ci += utf8.RuneCountInString(a.ime.pre.text[:a.ime.pre.cur])
			}
			cr := Rect{tx + cw*int32(ci-t.left), ly, a.hair(), ch}
			a.caret(cr, a.theme.Accent)
			if pn > 0 {
				cr = a.imeMark(Rect{tx + cw*int32(ccol-t.left), ly, cw * int32(pn), ch}, tcol)
			}
			a.imeAt(cr)
		}
		ly += lh
	}
	a.popClip()
	t.by, t.bh = y+a.deco(4), h-a.deco(8)
	a.scrollbar(x+w-a.either(8, cellW), t.by, t.bh, t.top, rows, len(t.lines))
	t.hx, t.hw = tx, w-pad-gutter-a.scrollW()
	if t.maxw > cols && t.hw > 0 {
		sw := a.scrollW()
		th := max(a.thumbMinV(), t.hw*int32(cols)/int32(t.maxw))
		thx := t.hx + (t.hw-th)*int32(t.left)/int32(max(1, t.maxw-cols))
		by := y + h - sw - pad/5
		t.hbarY = by
		a.scrollbarTrack(Rect{t.hx, by, t.hw, sw}, false, Rect{thx, by, th, sw})
	}
	if t.Disabled {
		return
	}
	a.clipHit(x, y, w, h, func(double bool) {
		if a.rightClicking {
			t.rightClickAt(a)
			return
		}
		a.focusArea, a.focus = t, nil
		t.begin(pos{t.row, t.col})
		t.row, t.col = t.at(a.mx, a.my)
		if !shiftHeld {
			t.anchor = pos{t.row, t.col}
		}
		switch n := t.clicks.hit(a); {
		case n >= 3:
			t.anchor, t.col, t.on = pos{t.row, 0}, len(t.lines[t.row]), t.lines[t.row] != ""
		case double || n == 2:
			lo, hi := wordAt(t.lines[t.row], t.col)
			t.anchor, t.col, t.on = pos{t.row, lo}, hi, lo != hi
		}
		a.dragArea = t
	})
	a.pasteRegion(x, y, w-a.barStrip(), h, func(s string) { t.pasteAt(a, s) })
	if len(t.lines) > rows { // the strip along the right edge is the bar's
		a.clipHit(x+w-a.barStrip(), y, a.barStrip(), h, func(bool) {
			a.focusArea, a.focus = t, nil
			t.top = t.bar.press(a, t.by, t.bh, t.top, rows, len(t.lines), a.my)
			t.hbar.on = false
			a.dragBar = t
		})
	}
	if t.maxw > cols && t.hw > 0 { // the strip along the bottom edge is the horizontal bar's
		a.clipHit(t.hx, y+h-a.barStrip(), t.hw, a.barStrip(), func(bool) {
			a.focusArea, a.focus = t, nil
			t.left = t.hbar.press(a, t.hx, t.hw, t.left, cols, t.maxw, a.mx)
			a.dragBar = t
		})
	}
	if a.hovered(x, y, w, h) {
		a.areaUnderMouse = t
	}
}

// at is the line and byte offset nearest the pixel x, y, as last drawn.
func (t *TextArea) at(x, y int32) (row, col int) {
	row = t.top + int((y-t.gy)/max(1, t.glh))
	if y < t.gy {
		row = t.top - 1
	}
	row = max(0, min(row, len(t.lines)-1))
	c := t.left + int((x-t.gtx+t.gcw/2)/max(1, t.gcw))
	if x < t.gtx-t.gcw/2 {
		c = 0
	}
	r := []rune(t.lines[row])
	c = max(0, min(c, len(r)))
	return row, len(string(r[:c]))
}
