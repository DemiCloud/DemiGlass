package ui

// DragSource makes r a place a drag can start: when the pointer is pressed in
// r and moves a few pixels, fn is asked what to carry. fn returns false to
// refuse (nothing to drag). Call it each frame, after drawing what is in r.
func (c *Canvas) DragSource(r Rect, fn func() (DragData, bool)) {
	c.a.drag.addSource(dragSrc{r, c.a.layer, fn})
}

// DropStyle is how a DropZone looks while a drag it takes is in progress.
type DropStyle int

const (
	// DropAuto draws a panel when the zone is big enough to hold the icon and
	// a plain highlight otherwise.
	DropAuto DropStyle = iota
	// DropHighlight always draws the plain highlight with the hint centred.
	DropHighlight
	// DropPanel draws a panel (wash, dashed border, download icon, hint),
	// falling back to the highlight only if the zone is too small for it.
	DropPanel
)

// DropZone is a place a drag can end. While a drag it takes is in progress
// the toolkit marks the zone with an overlay, brighter under the pointer, and
// calls Drop on release over it. Files dragged in from another application
// arrive here too, the position they were dropped at deciding the zone.
type DropZone struct {
	Rect  Rect     // where it takes drops (ignored by DropWindow)
	Kinds DropKind // what it takes: DropFiles, DropText or both
	Hint  string   // shown in the overlay; empty for none
	Style DropStyle
	// Accept, if set, approves a drag from this window by its Value before the
	// zone takes it: a list that takes only its own rows, say. It is not asked
	// about drags from other applications.
	Accept func(DragData) bool
	Drop   func(DragData)
}

// DropZone registers z for this frame; call it each frame, like DragSource.
// Of zones that overlap, the one registered last is on top and decides, so
// register a page-wide zone first and the smaller ones inside it after.
func (c *Canvas) DropZone(z DropZone) {
	c.a.drag.addTarget(dropTgt{r: z.Rect, layer: c.a.layer, kinds: z.Kinds, hint: z.Hint,
		style: z.Style, accept: z.Accept, drop: z.Drop})
}

// DropWindow registers z over the whole window, for an application that takes
// files anywhere, such as a build tool that starts a job for each file
// dropped. Its Style defaults to DropPanel, covering the window. Zones
// registered after it, and dialogs above it, still take their own drops.
func (c *Canvas) DropWindow(z DropZone) {
	z.Rect = Rect{0, 0, c.a.win.w, c.a.win.h}
	if z.Style == DropAuto {
		z.Style = DropPanel
	}
	c.DropZone(z)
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
