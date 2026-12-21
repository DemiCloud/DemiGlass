package ui

// DragSource makes r a place a drag can start: when the pointer is pressed in
// r and moves a few pixels, fn is asked what to carry. fn returns false to
// refuse (nothing to drag). Call it each frame, after drawing what is in r.
func (c *Canvas) DragSource(r Rect, fn func() (DragData, bool)) {
	c.a.drag.addSource(dragSrc{r, c.a.layer, fn})
}

// DropTarget makes r a place a drag can end. kinds says what it takes; while
// a drag it takes is in progress the toolkit marks r with an overlay showing
// hint (empty: none), brighter under the pointer, and calls drop on release
// over it. Files dragged in from another application arrive here too, with
// the position they were dropped at deciding the target.
func (c *Canvas) DropTarget(r Rect, kinds DropKind, hint string, drop func(DragData)) {
	c.a.drag.addTarget(dropTgt{r: r, layer: c.a.layer, kinds: kinds, hint: hint, drop: drop})
}

// DropTargetIf is DropTarget for a drag from this window that accept must
// approve first, by looking at its Value: a list that takes only its own
// rows, say. accept is not asked about drags from other applications.
func (c *Canvas) DropTargetIf(r Rect, kinds DropKind, hint string, accept func(DragData) bool, drop func(DragData)) {
	c.a.drag.addTarget(dropTgt{r: r, layer: c.a.layer, kinds: kinds, hint: hint, accept: accept, drop: drop})
}

// DropOver reports whether a drag the target at r takes is over it now, for a
// widget that draws its own highlight.
func (c *Canvas) DropOver(r Rect) bool { return c.a.drag.over(r, c.a.top()) }

// Dragging reports whether a drag is in progress, from this window or another
// application.
func (c *Canvas) Dragging() bool { return c.a.drag.active }

// dragMove and the like are the App's side of the drag: they feed the pointer
// to dragState and draw its feedback.

// drawDrag draws the drop zones and the dragged item, above the page.
func (a *App) drawDrag() {
	top := a.top()
	zones, on := a.drag.zones(top)
	if len(zones) == 0 && !a.drag.active {
		return
	}
	accent := a.theme.Accent
	m := a.metrics()
	rad, padX, padY := a.deco(m.Gap), a.ux(m.Pad), a.uy(m.PadSmall)
	wash, strong := accent, accent
	wash.A, strong.A = 36, 90
	for _, z := range zones {
		r := z.r
		isOn := on != nil && on.r == r
		fill := wash
		if isOn {
			fill = strong
		}
		if a.dropPanel(z, fill, accent, isOn) {
			continue
		}
		a.round(r.X, r.Y, r.W, r.H, rad, fill)
		a.outline(r.X, r.Y, r.W, r.H, rad, max(a.ux(m.DropBorder), 1), accent, RGBA{})
		if z.hint != "" {
			size := 13.0
			txt := a.ellipsize(z.hint, max(r.W-2*padX, 0), size, true)
			tw, th := a.textWidth(txt, size, true), a.lineHeight(size, true)
			a.text(txt, r.X+(r.W-tw)/2, r.Y+(r.H-th)/2, size, true, a.theme.Text)
		}
	}
	if g := a.drag.ghost(); g != "" {
		tw := a.textWidth(g, 12, false) + 2*padX
		th := a.lineHeight(12, false) + 2*padY
		x := max(min(a.mx+padX, a.win.w-tw), 0)
		y := max(min(a.my+padX, a.win.h-th), 0)
		a.round(x, y, tw, th, rad, a.theme.Accent)
		a.text(g, x+padX, y+padY, 12, false, a.theme.Text)
	}
}

// dropData handles data dropped on the window from another application at
// window coordinates x, y: a target there takes it, else the page sees an
// EventDropFile or EventDropText.
func (a *App) dropData(x, y int32, data DragData) {
	if data.kinds() == 0 {
		return
	}
	x, y = int32(float64(x)*a.win.ratio), int32(float64(y)*a.win.ratio)
	a.mx, a.my = x, y
	if a.drag.dropExternal(x, y, data, a.top()) {
		return
	}
	if len(data.Files) > 0 {
		a.give(Event{Kind: EventDropFile, X: x, Y: y, Files: data.Files})
	} else {
		a.give(Event{Kind: EventDropText, X: x, Y: y, Text: data.Text})
	}
}

// dragOver notes a drag carrying k from another application hovering at x, y.
func (a *App) dragOver(x, y int32, k DropKind) {
	a.mx, a.my = int32(float64(x)*a.win.ratio), int32(float64(y)*a.win.ratio)
	a.drag.enterExternal(a.mx, a.my, k)
}
