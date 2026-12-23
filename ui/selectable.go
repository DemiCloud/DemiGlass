package ui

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

// SelectableMono is SelectableText in the monospaced face (as MonoText).
func (c *Canvas) SelectableMono(region string, line int, s string, x, y int32, col RGBA) int32 {
	a := c.a
	if line < 0 {
		return a.monoText(s, x, y, col)
	}
	for len(a.selText[region]) <= line {
		a.selAdd(region, "", sepLine)
	}
	a.selText[region][line] = s
	if s == "" {
		return 0
	}
	return a.smonoAt(region, line, s, x, y, col)
}

// SelectableLine adds line of region without drawing it: a line of a long
// list that is not on screen, so a drag or copy over the visible lines still
// takes the whole text. It takes no mouse input.
func (c *Canvas) SelectableLine(region string, line int, s string) {
	if line < 0 {
		return
	}
	a := c.a
	for len(a.selText[region]) <= line {
		a.selAdd(region, "", sepLine)
	}
	a.selText[region][line] = s
}
