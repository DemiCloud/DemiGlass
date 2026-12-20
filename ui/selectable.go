package ui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// SelectableText draws s like Text and makes it selectable: the user can
// drag over it, double-click a word, triple-click the line, and copy with
// Ctrl+C or a right-click menu.
//
// Lines that belong together share a region (any name, unique on the page)
// and are numbered from 0 by line, top to bottom: a drag runs from one
// line to another within its region, and the copied text joins the lines
// with newlines. Draw every line of a region on every frame, in any order,
// even those scrolled out of view: a line that is not drawn is empty in a
// copy. A region is forgotten at the end of each frame.
//
// Inside a ScrollView (or any PushClip) only the visible part of a line
// takes mouse input, as with OnClick. A wrapped paragraph is several lines.
// An empty s takes no mouse input but still counts as a line. It returns
// the width of s.
func (c *Canvas) SelectableText(region string, line int, s string, x, y int32, size float64, bold bool, col RGBA) int32 {
	a := c.a
	if line < 0 {
		return a.text(s, x, y, size, bold, col)
	}
	for len(a.selText[region]) <= line {
		a.selAdd(region, "", sepLine)
	}
	a.selText[region][line] = s
	if s == "" {
		return 0
	}
	k := faceKey{px: a.fpx(size), bold: bold}
	w := a.textWidth(s, size, bold) + a.px(6)
	a.selTextLine(region, line, x, y, w, a.lineHeight(size, bold)+a.px(4), s, x, k)
	return a.text(s, x, y, size, bold, col)
}

// selectState is text selection by mouse: the region selection in progress,
// the field or area a drag started in, and the selectable lines drawn this
// frame. App embeds it.
type selectState struct {
	tsel     textSel
	dragFld  *Field // the field a mouse selection is in
	dragArea *TextArea
	dragBar  *TextArea // the area whose scrollbar is being dragged
	selHits  []selHit
	selText  map[string][]string
	selSeps  map[string][]string

	areaUnderMouse *TextArea
}

// beginSelect starts a frame: lines are drawn afresh.
func (s *selectState) beginSelect() {
	s.selHits = s.selHits[:0]
	s.areaUnderMouse = nil
	clear(s.selText)
	clear(s.selSeps)
}

// regionText is a region's whole text, its lines joined by their
// separators.
func (s *selectState) regionText(id string) string {
	lines := s.selText[id]
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			b.WriteString(s.sepBefore(id, i))
		}
		b.WriteString(l)
	}
	return b.String()
}

// sepBefore is what goes before line i of region id when copied.
func (s *selectState) sepBefore(id string, i int) string {
	if seps := s.selSeps[id]; i < len(seps) {
		return seps[i]
	}
	return "\n"
}

// lineLen is line idx of a region's length in runes.
func (s *selectState) lineLen(region string, idx int) int {
	if lines := s.selText[region]; idx >= 0 && idx < len(lines) {
		return utf8.RuneCountInString(lines[idx])
	}
	return 0
}

// selAt is the selectable line under the mouse on the top layer, if any.
func (s *selectState) selAt(mx, my int32, top int) *selHit {
	for i := len(s.selHits) - 1; i >= 0; i-- {
		h := &s.selHits[i]
		if h.layer >= top && mx >= h.x && mx < h.x+h.w && my >= h.y && my < h.y+h.h {
			return h
		}
	}
	return nil
}

// selStart starts a selection at the hit under the mouse: a click places
// it, a double click takes the word, a triple click the line; a line
// selected whole is taken whole.
func (s *selectState) selStart(h *selHit, clicks uint8, colAt func(*selHit) int) {
	n := s.lineLen(h.region, h.idx)
	t := textSel{region: h.region, drag: true, active: true}
	switch {
	case h.text == "":
		t.whole = true
		t.from, t.to = selPos{h.idx, 0}, selPos{h.idx, 0}
	case clicks >= 3:
		t.from, t.to = selPos{h.idx, 0}, selPos{h.idx, n}
	case clicks == 2:
		r := []rune(s.selText[h.region][h.idx])
		c := min(colAt(h), len(r))
		i, j := c, c
		for i > 0 && !unicode.IsSpace(r[i-1]) {
			i--
		}
		for j < len(r) && !unicode.IsSpace(r[j]) {
			j++
		}
		t.from, t.to = selPos{h.idx, i}, selPos{h.idx, j}
	default:
		c := colAt(h)
		t.from, t.to = selPos{h.idx, c}, selPos{h.idx, c}
	}
	s.tsel = t
}

// selDrag extends a drag to the mouse, or past the region's first or
// last line drawn.
func (s *selectState) selDrag(mx, my int32, top int, colAt func(*selHit) int) {
	t := &s.tsel
	if !t.drag {
		return
	}
	if h := s.selAt(mx, my, top); h != nil && h.region == t.region {
		t.to = selPos{h.idx, colAt(h)}
		return
	}
	for i := range s.selHits {
		h := &s.selHits[i]
		if h.region != t.region {
			continue
		}
		if my < h.y && h.idx <= t.to.line {
			t.to = selPos{h.idx, 0}
		}
		if my >= h.y+h.h && h.idx >= t.to.line {
			t.to = selPos{h.idx, s.lineLen(h.region, h.idx)}
		}
	}
}

// selected is the selected text, or "".
func (s *selectState) selected_() string {
	t := s.tsel
	lines := s.selText[t.region]
	if !t.active || len(lines) == 0 {
		return ""
	}
	from, to := t.span()
	if from.line >= len(lines) {
		return ""
	}
	if to.line >= len(lines) {
		to = selPos{len(lines) - 1, s.lineLen(t.region, len(lines)-1)}
	}
	if t.whole {
		from.col, to.col = 0, s.lineLen(t.region, to.line)
	}
	var b strings.Builder
	for i := from.line; i <= to.line; i++ {
		r := []rune(lines[i])
		c0, c1 := 0, len(r)
		if i == from.line {
			c0 = min(from.col, len(r))
		}
		if i == to.line {
			c1 = min(to.col, len(r))
		}
		if i > from.line {
			b.WriteString(s.sepBefore(t.region, i))
		}
		if c1 > c0 {
			b.WriteString(string(r[c0:c1]))
		}
	}
	return b.String()
}

// selAt is the selectable line under the mouse on the top layer, if any.
func (a *App) selAt() *selHit { return a.selectState.selAt(a.mx, a.my, a.top()) }

// selStart starts a selection at the hit under the mouse.
func (a *App) selStart(h *selHit, clicks uint8) { a.selectState.selStart(h, clicks, a.colAt) }

// selDrag extends a drag to the mouse.
func (a *App) selDrag() { a.selectState.selDrag(a.mx, a.my, a.top(), a.colAt) }
