package ui

// ChipStyle styles a chip: a small rounded tag, as for a tag, a status or an
// item chosen in a MultiCombo.
type ChipStyle struct {
	Closable bool    // shows a "×" at the end; ChipClose is where to hit-test it
	Fill     RGBA    // the background; the zero value is the theme's button colour
	Text     RGBA    // the label's colour; the zero value is the theme's text colour
	MaxWidth float64 // when > 0, no chip is wider than this (logical px): longer labels are cut with an ellipsis
}

func (c *Canvas) chipParts(label string, maxW int32, st ChipStyle) (w, h, lw, xw int32) {
	a := c.a
	m := a.metrics()
	pad := a.ux(m.Pad)
	h = c.LineHeight(13, false) + a.uy(m.PadSmall)
	if st.Closable {
		xw = c.TextWidth("×", 13, false)
	}
	if st.MaxWidth > 0 {
		maxW = min(maxW, a.ux(st.MaxWidth))
	}
	room := max(0, maxW-2*pad-xw)
	if st.Closable {
		room = max(0, room-a.ux(m.Gap))
	}
	lw = min(c.TextWidth(label, 13, false), room)
	w = 2*pad + lw + xw
	if st.Closable {
		w += a.ux(m.Gap)
	}
	return w, h, lw, xw
}

// ChipSize is the size of a chip with label, at most maxW wide (0 for no
// limit): a long label is cut short with an ellipsis.
func (c *Canvas) ChipSize(label string, maxW int32, st ChipStyle) (w, h int32) {
	if maxW <= 0 {
		maxW = 1 << 30
	}
	w, h, _, _ = c.chipParts(label, maxW, st)
	return w, h
}

// ChipClose is the "×" hit area of a closable chip drawn in r.
func (c *Canvas) ChipClose(r Rect) Rect {
	a := c.a
	pad := a.ux(a.metrics().Pad)
	xw := c.TextWidth("×", 13, false)
	return Rect{r.X + r.W - pad - xw, r.Y, pad + xw, r.H}
}

// Chip draws a chip with its top left at x, y and returns its rect. The "×" of
// a closable chip is the rect ChipClose gives; it lights up under the pointer.
func (c *Canvas) Chip(x, y, maxW int32, label string, st ChipStyle) Rect {
	a := c.a
	th := a.theme
	m := a.metrics()
	if maxW <= 0 {
		maxW = 1 << 30
	}
	w, h, lw, _ := c.chipParts(label, maxW, st)
	r := Rect{x, y, w, h}
	fill, text := st.Fill, st.Text
	if fill == (RGBA{}) {
		fill = th.Button
	}
	if text == (RGBA{}) {
		text = th.Text
	}
	a.round(x, y, w, h, a.deco(m.PadSmall), fill)
	lh := c.LineHeight(13, false)
	ty := y + (h-lh)/2
	pad := a.ux(m.Pad)
	c.Text(c.Ellipsize(label, lw, 13, false), x+pad, ty, 13, false, text)
	if st.Closable {
		xr := c.ChipClose(r)
		col := th.Muted
		if c.Hovered(xr) {
			col = th.Text
		}
		c.Text("×", xr.X, ty, 13, false, col)
	}
	return r
}

// Chips draws labels as chips that flow left to right from x, y and wrap at w;
// it returns the height used. For a row of read-only tags.
func (c *Canvas) Chips(x, y, w int32, labels []string, st ChipStyle) int32 {
	return c.flowChips(x, y, w, labels, st, true)
}

// flowChips lays Chips out, and draws them if draw is set.
func (c *Canvas) flowChips(x, y, w int32, labels []string, st ChipStyle, draw bool) int32 {
	a := c.a
	m := a.metrics()
	gx, gy := a.ux(m.Gap), a.uy(m.PadSmall)
	px, py, rowH := x, y, int32(0)
	for _, l := range labels {
		cw, h := c.ChipSize(l, w, st)
		if px > x && px+cw > x+w {
			px, py = x, py+rowH+gy
		}
		if draw {
			c.Chip(px, py, w, l, st)
		}
		px += cw + gx
		rowH = h
	}
	if rowH == 0 {
		return 0
	}
	return py + rowH - y
}
