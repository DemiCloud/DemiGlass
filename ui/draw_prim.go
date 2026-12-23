package ui

import "image/color"

// Semantic draw primitives. Widgets say what they mean (a border, a focus
// mark, a glyph, a scrollbar) and the painter decides how it looks. A painter
// that implements shapePainter (the cell painter) draws each deliberately; any
// other painter gets the raw fills and textures below, which are exactly what
// the widgets drew before the primitives existed, so pixel output is
// unchanged.

// glyphKind is a small symbol a widget draws.
type glyphKind uint8

const (
	glyphCheck        glyphKind = iota + 1 // a check mark filling r (a square)
	glyphDot                               // a filled dot exactly r
	glyphSortUp                            // a sort arrow centred on the point r.X, r.Y
	glyphSortDown                          // the same, pointing down
	glyphChevron                           // a submenu chevron: its tip at r.X, centred on r.Y
	glyphDiscloseOpen                      // a disclosure triangle centred in r, pointing down
	glyphDiscloseShut                      // the same, pointing right
)

// shapePainter is the optional painter interface for semantic shapes. Every
// rect is in device pixels; a cell painter maps them to cells.
type shapePainter interface {
	// border fills r with inside; a cell painter draws no ring (it would
	// overwrite content) but tints for focus.
	border(r Rect, c, inside color.NRGBA, focus bool)
	// groupFrame draws a one-line box round r over inside; divider draws the line
	// down (vertical) or along the middle of r, thicker when active.
	groupFrame(r Rect, c, inside color.NRGBA)
	divider(r Rect, vertical bool, c color.NRGBA, active bool)
	// panel fills r with inside: the frame of a large container (list, tree,
	// text area). Focus is shown on a row or the caret, never the whole box.
	panel(r Rect, c, inside color.NRGBA)
	// focusMark shows keyboard focus on a control occupying r.
	focusMark(r Rect, c color.NRGBA)
	glyph(g glyphKind, r Rect, c color.NRGBA)
	// bar draws a scrollbar: its track and the thumb in it.
	bar(track Rect, vertical bool, thumb Rect, trackC, thumbC color.NRGBA)
	// rule is a separator line along r (a thin rect).
	rule(r Rect, vertical bool, c color.NRGBA)
	// underline underlines the text whose top is ty over the span of r.
	underline(r Rect, ty int32, c color.NRGBA)
	// strike strikes through the text whose top is ty over the span of r.
	strike(r Rect, ty int32, c color.NRGBA)
	// caret marks the insertion point r (a thin rect) in a text.
	caret(r Rect, c color.NRGBA)
	checkBox(r Rect, on bool, border, fill, mark color.NRGBA, focus bool)
	radioDot(r Rect, on bool, border, inside, dot color.NRGBA, focus bool)
	// slider draws a track with its thumb centred at cx.
	slider(track Rect, cx int32, trackC, fillC, border, inside color.NRGBA, focus bool)
	// progress fills frac (0..1) of r over its track.
	progress(r Rect, frac float64, track, fill color.NRGBA)
	// toggle draws an on/off switch in r: a track with its knob at one end.
	toggle(r Rect, on bool, track, knob color.NRGBA, focus bool)
	// tabMark marks the selected tab r.
	tabMark(r Rect, c color.NRGBA, focus bool)
}

func (a *App) shapes() shapePainter {
	sp, _ := a.rd.pnt.(shapePainter)
	return sp
}

func nrgba(c RGBA) color.NRGBA { return color.NRGBA(c) }

// halo is the width of the focus ring drawn round a control: none in a
// terminal, where focus tints the control itself.
func (a *App) halo() int32 {
	if a.rd.cell {
		return 0
	}
	return a.px(2)
}

// border draws the border of a field-like box over inside. focus says the box
// has the keyboard (the pixel look carries that in c).
func (a *App) border(x, y, w, h, r, t int32, c, inside RGBA, focus bool) {
	if sp := a.shapes(); sp != nil {
		sp.border(Rect{x, y, w, h}, nrgba(c), nrgba(inside), focus)
		return
	}
	a.outline(x, y, w, h, r, t, c, inside)
}

// panel draws the frame of a large container over inside; focus is shown by
// the caller on the focused row or caret (see rowFocus), so a terminal tints
// nothing here.
func (a *App) panel(x, y, w, h, r, t int32, c, inside RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.panel(Rect{x, y, w, h}, nrgba(c), nrgba(inside))
		return
	}
	a.outline(x, y, w, h, r, t, c, inside)
}

// rowFocus marks the row r of a focused list, tree or table: a terminal tints
// it with c, a window shows focus on the frame instead.
func (a *App) rowFocus(r Rect, c RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.focusMark(r, nrgba(c))
	}
}

// focusRing marks keyboard focus on a control in r: in pixels a rounded rect
// of radius rad (the caller draws the control over it); in cells a tint, so
// the caller passes it after drawing the control.
func (a *App) focusRing(r Rect, rad int32, c RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.focusMark(r, nrgba(c))
		return
	}
	a.round(r.X, r.Y, r.W, r.H, rad, c)
}

// focusFrame marks keyboard focus on a box with a thin frame round r.
func (a *App) focusFrame(r Rect, c RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.focusMark(r, nrgba(c))
		return
	}
	b := max(a.px(1), 1)
	a.fill(r.X, r.Y, r.W, b, c)
	a.fill(r.X, r.Y+r.H-b, r.W, b, c)
	a.fill(r.X, r.Y, b, r.H, c)
	a.fill(r.X+r.W-b, r.Y, b, r.H, c)
}

// glyph draws a symbol; r says where, per kind (see glyphKind).
func (a *App) glyph(g glyphKind, r Rect, c RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.glyph(g, r, nrgba(c))
		return
	}
	switch g {
	case glyphCheck:
		colorMod(a.checkMark(), c)
		a.image(a.checkMark(), r.X, r.Y, r.W)
	case glyphDot:
		a.round(r.X, r.Y, r.W, r.H, r.W/2, c)
	case glyphSortUp, glyphSortDown:
		s := a.px(4)
		for k := int32(0); k <= s; k++ {
			w := 2*k + 1
			if g == glyphSortDown {
				w = 2*(s-k) + 1
			}
			a.fill(r.X-w/2, r.Y-s/2+k, w, 1, c)
		}
	case glyphChevron:
		a.arrowRight(r.X, r.Y, c)
	case glyphDiscloseOpen, glyphDiscloseShut:
		disclose(&Canvas{a}, r, g == glyphDiscloseOpen, c)
	}
}

// toggle draws a switch's track in r (its knob at the right when on). focus
// says it has the keyboard.
func (a *App) toggle(r Rect, on bool, track, knob RGBA, focus bool) {
	if sp := a.shapes(); sp != nil {
		sp.toggle(r, on, nrgba(track), nrgba(knob), focus)
		return
	}
	if focus {
		g := a.px(2)
		a.round(r.X-g, r.Y-g, r.W+2*g, r.H+2*g, (r.H+2*g)/2, a.theme.Accent)
		a.round(r.X, r.Y, r.W, r.H, r.H/2, a.theme.Background)
	}
	a.round(r.X, r.Y, r.W, r.H, r.H/2, track)
	d := r.H - 2*a.px(3)
	kx := r.X + a.px(3)
	if on {
		kx = r.X + r.W - a.px(3) - d
	}
	a.round(kx, r.Y+a.px(3), d, d, d/2, knob)
}

// scrollbarTrack draws a scrollbar's track and thumb.
func (a *App) scrollbarTrack(track Rect, vertical bool, thumb Rect) {
	if sp := a.shapes(); sp != nil {
		sp.bar(track, vertical, thumb, nrgba(a.theme.ScrollTrack), nrgba(a.theme.ScrollThumb))
		return
	}
	w := track.W
	if !vertical {
		w = track.H
	}
	a.round(track.X, track.Y, track.W, track.H, w/2, a.theme.ScrollTrack)
	a.round(thumb.X, thumb.Y, thumb.W, thumb.H, w/2, a.theme.ScrollThumb)
}

// separator draws a line along r, a thin rect.
func (a *App) separator(r Rect, vertical bool, c RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.rule(r, vertical, nrgba(c))
		return
	}
	a.fill(r.X, r.Y, r.W, r.H, c)
}

// groupFrame draws a rounded outline round r (a group box): pixel mode rad, t.
func (a *App) groupFrame(r Rect, rad, t int32, c, inside RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.groupFrame(r, nrgba(c), nrgba(inside))
		return
	}
	a.outline(r.X, r.Y, r.W, r.H, rad, t, c, inside)
}

// divider draws a divider through the middle of r: vertical runs down it.
func (a *App) divider(r Rect, vertical bool, c RGBA, active bool) {
	if sp := a.shapes(); sp != nil {
		sp.divider(r, vertical, nrgba(c), active)
		return
	}
	t := a.px(1)
	if active {
		t = a.px(2)
	}
	if vertical {
		a.fill(r.X+(r.W-t)/2, r.Y, t, r.H, c)
	} else {
		a.fill(r.X, r.Y+(r.H-t)/2, r.W, t, c)
	}
}

// underline underlines the text whose top is ty over the span of r.
func (a *App) underline(r Rect, ty int32, c RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.underline(r, ty, nrgba(c))
		return
	}
	a.fill(r.X, r.Y, r.W, r.H, c)
}

// caret marks the insertion point at r, a thin rect.
// strike strikes through the text whose top is ty over the span of r.
func (a *App) strike(r Rect, ty int32, c RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.strike(r, ty, nrgba(c))
		return
	}
	a.fill(r.X, r.Y, r.W, r.H, c)
}

func (a *App) caret(r Rect, c RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.caret(r, nrgba(c))
		return
	}
	a.fill(r.X, r.Y, r.W, r.H, c)
}

// highlight fills a row or item in the highlight colour.
func (a *App) highlight(x, y, w, h, rad int32, c RGBA) { a.round(x, y, w, h, rad, c) }

// checkBox draws a check box in r (a square in pixels).
func (a *App) checkBox(r Rect, on bool, border, fill, mark RGBA, focus bool) {
	if sp := a.shapes(); sp != nil {
		sp.checkBox(r, on, nrgba(border), nrgba(fill), nrgba(mark), focus)
		return
	}
	if focus {
		g := a.halo()
		a.focusRing(Rect{r.X - g, r.Y - g, r.W + 2*g, r.H + 2*g}, a.px(5)+g, a.theme.Accent)
	}
	a.outline(r.X, r.Y, r.W, r.H, a.px(5), a.px(1.5), border, fill)
	if on {
		a.glyph(glyphCheck, r, mark)
	}
}

// radioDot draws a radio button in r (a square in pixels).
func (a *App) radioDot(r Rect, on bool, border, inside, dot RGBA, focus bool) {
	if sp := a.shapes(); sp != nil {
		sp.radioDot(r, on, nrgba(border), nrgba(inside), nrgba(dot), focus)
		return
	}
	s := r.W
	if focus {
		g := a.halo()
		a.focusRing(Rect{r.X - g, r.Y - g, s + 2*g, s + 2*g}, (s+2*g)/2, a.theme.Accent)
	}
	a.outline(r.X, r.Y, s, s, s/2, a.px(1.5), border, inside)
	if on {
		d := a.px(8)
		a.glyph(glyphDot, Rect{r.X + (s-d)/2, r.Y + (s-d)/2, d, d}, dot)
	}
}

// progress draws a progress bar of frac (0..1) in r.
func (a *App) progress(r Rect, frac float64, track, fill RGBA) {
	if sp := a.shapes(); sp != nil {
		sp.progress(r, frac, nrgba(track), nrgba(fill))
		return
	}
	a.outline(r.X, r.Y, r.W, r.H, r.H/2, a.px(1), a.theme.Line, track)
	if fw := int32(frac*float64(r.W) + .5); fw > 0 {
		a.pushClip(r.X, r.Y, fw, r.H)
		a.round(r.X, r.Y, r.W, r.H, r.H/2, fill)
		a.popClip()
	}
}

// tabMark marks the selected tab in r: the contrast with its neighbours does
// it, plus a bar along the bottom when it has the keyboard.
func (a *App) tabMark(r Rect, c RGBA, focus bool) {
	if sp := a.shapes(); sp != nil {
		sp.tabMark(r, nrgba(c), focus)
		return
	}
	if focus {
		a.fill(r.X, r.Y+r.H-a.px(1)-1, r.W, a.px(1), c)
	}
}

// slider draws a slider: track is the groove, thumb the knob's square.
func (a *App) slider(track, thumb Rect, trackC, fillC, border, inside RGBA, focus bool) {
	cx := thumb.X + thumb.W/2
	if sp := a.shapes(); sp != nil {
		sp.slider(track, cx, nrgba(trackC), nrgba(fillC), nrgba(border), nrgba(inside), focus)
		return
	}
	a.round(track.X, track.Y, track.W, track.H, track.H/2, trackC)
	a.round(track.X, track.Y, cx-track.X, track.H, track.H/2, fillC)
	if focus {
		g := a.halo()
		a.focusRing(Rect{thumb.X - g, thumb.Y - g, thumb.W + 2*g, thumb.H + 2*g}, (thumb.W+2*g)/2, a.theme.Accent)
	}
	a.outline(thumb.X, thumb.Y, thumb.W, thumb.H, thumb.W/2, a.px(2), border, inside)
}
