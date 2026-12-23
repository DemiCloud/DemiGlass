package ui

import "image/color"

// The cell painter's semantic shapes. Nothing here guesses from a thin
// rectangle: each shape is drawn as a terminal would, and a shape that marks
// something (focus, an underline, a caret, a rule) never overwrites the
// content runes of the cell it marks. Focus is shown as a tint of the control's
// background toward the accent colour, and a check box or radio button as
// reverse video; brackets are used only where a control already is one.

// cell attributes
const (
	attrBold uint8 = 1 << iota
	attrUnder
	attrRev
	attrDim
	attrStrike
)

// nearestCell is the cell v falls in when rounding to the nearest boundary,
// a tie going down: the same cell a fill covers by its centre, so a row at a
// half-cell offset puts its text where its background is.
func nearestCell(v, size int32) int { return int((v + size/2 - 1) / size) }

// midCell is the cell whose centre is nearest the point v, a tie going down
// (as nearestCell does for text), so a glyph centred on a row lands on its text.
func midCell(v, size int32) int { return max(int((v-1)/size), 0) }

// span is r in whole cells: [c0,c1) x [r0,r1), at least one cell each way.
func (p *cellPainter) span(r Rect) (c0, r0, c1, r1 int) {
	c0, r0 = nearestCell(r.X, cellW), nearestCell(r.Y, cellH)
	c1, r1 = nearestCell(r.X+r.W, cellW), nearestCell(r.Y+r.H, cellH)
	if c1 <= c0 {
		c1 = c0 + 1
	}
	if r1 <= r0 {
		r1 = r0 + 1
	}
	return
}

func (p *cellPainter) at(cx, cy int) *cell {
	if cx < 0 || cy < 0 || cx >= p.cols || cy >= p.rows || !p.centreIn(p.clip, cx, cy) {
		return nil
	}
	return &p.cells[cy*p.cols+cx]
}

// eachSpan calls fn for each cell of r, snapped out to whole cells.
func (p *cellPainter) eachSpan(r Rect, fn func(k *cell)) {
	c0, r0, c1, r1 := p.span(r)
	for y := r0; y < r1; y++ {
		for x := c0; x < c1; x++ {
			if k := p.at(x, y); k != nil {
				fn(k)
			}
		}
	}
}

// tint mixes the background of the cells of r toward c by pct percent.
func (p *cellPainter) tint(r Rect, c color.NRGBA, pct uint8) {
	p.eachSpan(r, func(k *cell) {
		k.bg = blend(k.bg, c, uint8(uint32(pct)*255/100))
		if k.r != 0 {
			k.fg = blend(k.fg, c, uint8(uint32(pct)*255/100/2))
		}
	})
}

func (p *cellPainter) put(cx, cy int, r rune, fg color.NRGBA) {
	if k := p.at(cx, cy); k != nil {
		k.r, k.fg = r, blend(k.bg, fg, fg.A)
	}
}

func (p *cellPainter) border(r Rect, c, inside color.NRGBA, focus bool) {
	p.eachSpan(r, func(k *cell) { k.bg, k.r, k.attr = inside, 0, 0 })
	if focus {
		p.tint(r, c, 40)
	}
}

func (p *cellPainter) panel(r Rect, c, inside color.NRGBA) {
	p.eachSpan(r, func(k *cell) { k.bg, k.r, k.attr = inside, 0, 0 })
}

func (p *cellPainter) focusMark(r Rect, c color.NRGBA) { p.tint(r, c, 40) }

func (p *cellPainter) glyph(g glyphKind, r Rect, c color.NRGBA) {
	cx, cy := midCell(r.X+r.W/2, cellW), midCell(r.Y+r.H/2, cellH)
	run := map[glyphKind]rune{glyphCheck: '✓', glyphDot: '•', glyphSortUp: '▲', glyphSortDown: '▼',
		glyphChevron: '▸', glyphDiscloseOpen: '▾', glyphDiscloseShut: '▸'}[g]
	if g == glyphChevron { // r.X is the tip: the cell it ends
		cx = int(r.X-1) / cellW
	}
	p.put(cx, cy, run, c)
}

func (p *cellPainter) bar(track Rect, vertical bool, thumb Rect, trackC, thumbC color.NRGBA) {
	fat := func(r Rect) Rect { // a bar is one whole cell thick
		c0, r0, c1, r1 := p.span(r)
		if vertical {
			c1 = c0 + 1
		} else {
			r1 = r0 + 1
		}
		return Rect{int32(c0 * cellW), int32(r0 * cellH), int32((c1 - c0) * cellW), int32((r1 - r0) * cellH)}
	}
	t := fat(track)
	p.fillRect(t, trackC)
	th := fat(thumb)
	if vertical {
		th.X, th.W = t.X, t.W
	} else {
		th.Y, th.H = t.Y, t.H
	}
	p.fillRect(th, thumbC)
}

func (p *cellPainter) rule(r Rect, vertical bool, c color.NRGBA) {
	line := '─'
	if vertical {
		line = '│'
	}
	p.eachSpan(r, func(k *cell) { // spans of a thin rect are one cell thick
		if k.r == 0 {
			k.r, k.fg = line, blend(k.bg, c, c.A)
		}
	})
}

func (p *cellPainter) underline(r Rect, ty int32, c color.NRGBA) {
	row := nearestCell(ty, cellH)
	c0, _, c1, _ := p.span(r)
	for x := c0; x < c1; x++ {
		if k := p.at(x, row); k != nil {
			k.attr |= attrUnder
		}
	}
}

func (p *cellPainter) strike(r Rect, ty int32, c color.NRGBA) {
	row := nearestCell(ty, cellH)
	c0, _, c1, _ := p.span(r)
	for x := c0; x < c1; x++ {
		if k := p.at(x, row); k != nil {
			k.attr |= attrStrike
		}
	}
}

func (p *cellPainter) caret(r Rect, c color.NRGBA) {
	cx, cy := nearestCell(r.X, cellW), midCell(r.Y+r.H/2, cellH)
	if k := p.at(cx, cy); k != nil {
		k.attr |= attrRev
	}
}

// box draws "(" or "[" mid ")" or "]" over three cells at r.
func (p *cellPainter) box(r Rect, l, mid, rt rune, fg color.NRGBA, focus bool) {
	cx, cy := nearestCell(r.X, cellW), midCell(r.Y+r.H/2, cellH)
	for i, run := range []rune{l, mid, rt} {
		p.put(cx+i, cy, run, fg)
		if k := p.at(cx+i, cy); k != nil && focus {
			k.attr |= attrRev
		}
	}
}

func (p *cellPainter) checkBox(r Rect, on bool, border, fill, mark color.NRGBA, focus bool) {
	m := ' '
	if on {
		m = 'x'
		if p.ext {
			m = extCheck
		}
	}
	p.box(r, '[', m, ']', border, focus)
	if on {
		p.put(nearestCell(r.X, cellW)+1, midCell(r.Y+r.H/2, cellH), m, mark)
	}
}

func (p *cellPainter) radioDot(r Rect, on bool, border, inside, dot color.NRGBA, focus bool) {
	m := ' '
	if on {
		m = '•'
	}
	if p.ext && on {
		m = extCircle
	}
	p.box(r, '(', m, ')', border, focus)
	if on {
		p.put(nearestCell(r.X, cellW)+1, midCell(r.Y+r.H/2, cellH), m, dot)
	}
}

func (p *cellPainter) slider(track Rect, cx int32, trackC, fillC, border, inside color.NRGBA, focus bool) {
	row := midCell(track.Y+track.H/2, cellH)
	c0, c1 := nearestCell(track.X, cellW), nearestCell(track.X+track.W, cellW)
	tc := min(int(cx)/cellW, max(c1, c0+1)-1) // at 100% the knob stays on the last cell
	for x := c0; x < max(c1, c0+1); x++ {
		switch {
		case x == tc:
			knob := '•' // sits nearer the line's height than ●
			if p.ext {
				knob = extCircle
			}
			p.put(x, row, knob, border)
			if k := p.at(x, row); k != nil && focus {
				k.attr |= attrRev
			}
		case x < tc:
			p.put(x, row, '━', fillC)
		default:
			p.put(x, row, '─', trackC)
		}
	}
}

func (p *cellPainter) progress(r Rect, frac float64, track, fill color.NRGBA) {
	c0, row, c1, _ := p.span(r)
	var edgeL, edgeR color.NRGBA // what lies under the rounded ends
	if k := p.at(c0, row); k != nil {
		edgeL = k.bg
	}
	if k := p.at(c1-1, row); k != nil {
		edgeR = k.bg
	}
	p.fillRect(r, track)
	fw := int32(frac*float64(r.W) + .5)
	if fw > 0 {
		p.fillRect(Rect{r.X, r.Y, fw, r.H}, fill)
	}
	if !p.ext || c1-c0 < 3 {
		return
	}
	capL, capR := track, track // half circles in the track or fill colour
	if fw > 0 {
		capL = fill
	}
	if frac >= 1 {
		capR = fill
	}
	if k := p.at(c0, row); k != nil {
		k.r, k.fg, k.bg, k.attr = extCapL, capL, edgeL, 0
	}
	if k := p.at(c1-1, row); k != nil {
		k.r, k.fg, k.bg, k.attr = extCapR, capR, edgeR, 0
	}
}

func (p *cellPainter) tabMark(r Rect, c color.NRGBA, focus bool) {
	p.eachSpan(Rect{r.X, r.Y, r.W, r.H}, func(k *cell) {
		k.attr |= attrBold | attrUnder
		if focus {
			k.attr |= attrRev
		}
	})
}

// toggle is a switch: [ ●] on, [● ] off, the track coloured, reverse video
// when it has the keyboard.
func (p *cellPainter) toggle(r Rect, on bool, track, knob color.NRGBA, focus bool) {
	c0, c1 := nearestCell(r.X, cellW), max(nearestCell(r.X+r.W, cellW), nearestCell(r.X, cellW)+3)
	row := midCell(r.Y+r.H/2, cellH)
	var edgeL, edgeR color.NRGBA // what lies under the rounded ends
	if k := p.at(c0, row); k != nil {
		edgeL = k.bg
	}
	if k := p.at(c1-1, row); k != nil {
		edgeR = k.bg
	}
	for x := c0; x < c1; x++ {
		run := ' '
		switch {
		case x == c0:
			run = '['
		case x == c1-1:
			run = ']'
		case on && x == c1-2, !on && x == c0+1:
			run = '•'
		}
		if k := p.at(x, row); k != nil {
			k.bg, k.attr = track, 0
			if focus {
				k.attr = attrRev
			}
		}
		p.put(x, row, run, knob)
		if p.ext {
			p.extToggleCell(x, row, c0, c1, on, track, knob, edgeL, edgeR)
		}
	}
}

const extCheck = '\uf00c' // a check mark

// Extended glyphs, beyond plain Unicode (private-use code points that Nerd
// Fonts provide): a filled circle and half circles for rounded ends.
const (
	extCircle = ''
	extCapL   = ''
	extCapR   = ''
)

// extToggleCell redraws one cell of a switch with rounded ends and a round
// knob; the caps draw the track colour over what lay under the switch.
func (p *cellPainter) extToggleCell(x, row, c0, c1 int, on bool, track, knob, edgeL, edgeR color.NRGBA) {
	k := p.at(x, row)
	if k == nil {
		return
	}
	switch {
	case x == c0:
		k.r, k.fg, k.bg, k.attr = extCapL, track, edgeL, 0
	case x == c1-1:
		k.r, k.fg, k.bg, k.attr = extCapR, track, edgeR, 0
	case (on && x == c1-2) || (!on && x == c0+1):
		k.r, k.fg = extCircle, knob
	}
}

// groupFrame is a one-line box round r, the inside filled.
func (p *cellPainter) groupFrame(r Rect, c, inside color.NRGBA) {
	c0, r0, c1, r1 := p.span(r)
	r0 = midCell(r.Y+1, cellH) // the top edge runs through its row
	for y := r0; y < r1; y++ {
		for x := c0; x < c1; x++ {
			run := rune(0)
			top, bot, l, rt := y == r0, y == r1-1, x == c0, x == c1-1
			switch {
			case top && l:
				run = '┌'
			case top && rt:
				run = '┐'
			case bot && l:
				run = '└'
			case bot && rt:
				run = '┘'
			case top || bot:
				run = '─'
			case l || rt:
				run = '│'
			}
			if k := p.at(x, y); k != nil {
				k.bg, k.r, k.attr = inside, 0, 0
				if run != 0 {
					p.put(x, y, run, c)
				}
			}
		}
	}
}

// divider is a divider line through the middle of r, heavy when active.
func (p *cellPainter) divider(r Rect, vertical bool, c color.NRGBA, active bool) {
	run := map[[2]bool]rune{{true, false}: '│', {true, true}: '┃', {false, false}: '─', {false, true}: '━'}[[2]bool{vertical, active}]
	if vertical {
		cx := midCell(r.X+r.W/2, cellW)
		_, r0, _, r1 := p.span(r)
		for y := r0; y < r1; y++ {
			p.put(cx, y, run, c)
		}
		return
	}
	cy := midCell(r.Y+r.H/2, cellH)
	c0, _, c1, _ := p.span(r)
	for x := c0; x < c1; x++ {
		p.put(x, cy, run, c)
	}
}
