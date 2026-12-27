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
	// Accept, if set, decides whether the zone takes a drag by what it
	// carries: only ".png" files, say, or only this window's own rows (Value).
	// For a drag from another application it is asked while the drag hovers
	// only where the backend can read the files that early (Win32); elsewhere
	// the zone is offered on its Kinds alone and Accept judges at the drop.
	Accept func(DragData) bool
	// Reject, if set, is shown over the zone, muted, when a drag of its Kinds
	// is over it but Accept refuses it, the source gets a no-drop cursor, and
	// dropping does nothing. If empty a refused drag passes through to the
	// zones beneath, and to the page's EventDropFile or EventDropText.
	Reject string
	// Effect is what taking a drop means to the source: DropCopy (the default)
	// or DropMove, which lets the file manager remove what you took. It shapes
	// the source's cursor; use DropMove only if the application really takes
	// the files over.
	Effect DropEffect
	// Paint, if set, draws the zone's overlay instead of the toolkit's: a red
	// cross and a message of its own, say, or nothing at all. It is called each
	// frame while a drag is over the window, for a zone that takes the drag
	// and, if Reject is set, for one that refuses it (DropPaint.Refused).
	Paint func(*Canvas, DropPaint)
	Drop  func(DragData)
}

// DropPaint is what a DropZone's Paint is told about the overlay to draw.
type DropPaint struct {
	Rect    Rect       // the zone
	Text    string     // Hint, or Reject when Refused
	Over    bool       // the pointer is over the zone
	Refused bool       // the drag is one Accept turns away
	Effect  DropEffect // what the source was told a drop does
}

// DropZone registers z for this frame; call it each frame, like DragSource.
// Of zones that overlap, the one registered last is on top and decides, so
// register a page-wide zone first and the smaller ones inside it after.
func (c *Canvas) DropZone(z DropZone) {
	c.a.drag.addTarget(dropTgt{r: z.Rect, layer: c.a.layer, kinds: z.Kinds, hint: z.Hint,
		style: z.Style, reject: z.Reject, effect: z.Effect, accept: z.Accept, paint: z.Paint, drop: z.Drop})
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

// dragImageSize is the side, in logical pixels, of the picture drawn beside the
// pointer for a drag that carries an Image.
const dragImageSize = 48

// drawDrag draws the drop zones and the dragged item, above the page.
func (a *App) drawDrag() {
	top := a.top()
	zones, on := a.drag.zones(top)
	if len(zones) == 0 && !a.drag.active {
		return
	}
	if a.drag.ext {
		a.win.dropEffect(a.drag.effect(top))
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
		if z.paint != nil {
			z.paint(&Canvas{a}, DropPaint{Rect: r, Text: z.hint, Over: isOn, Effect: z.effect})
			continue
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
	if z := a.drag.refusing(top); z != nil {
		ref := *z
		ref.hint = ref.reject
		muted := a.theme.Muted
		wash := muted
		wash.A = 60
		if z.paint != nil {
			z.paint(&Canvas{a}, DropPaint{Rect: z.r, Text: z.reject, Over: true, Refused: true, Effect: z.effect})
		} else if !a.dropPanel(ref, wash, muted, true) {
			a.round(ref.r.X, ref.r.Y, ref.r.W, ref.r.H, rad, wash)
			a.outline(ref.r.X, ref.r.Y, ref.r.W, ref.r.H, rad, max(a.ux(m.DropBorder), 1), muted, RGBA{})
			size := 13.0
			txt := a.ellipsize(ref.hint, max(ref.r.W-2*padX, 0), size, true)
			a.text(txt, ref.r.X+(ref.r.W-a.textWidth(txt, size, true))/2, ref.r.Y+(ref.r.H-a.lineHeight(size, true))/2, size, true, muted)
		}
	}
	if img := a.drag.data.Image; img != nil && a.drag.active && !a.drag.ext {
		size := a.ux(dragImageSize)
		x := max(min(a.mx+padX, a.win.w-size), 0)
		y := max(min(a.my+padX, a.win.h-size), 0)
		a.round(x-padY, y-padY, size+2*padY, size+2*padY, rad, a.theme.Accent)
		(&Canvas{a}).Image(img, x, y, size, RGBA{})
	} else if g := a.drag.ghost(); g != "" {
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
		a.give(Event{Kind: EventDropFile, X: x, Y: y, Files: data.Files, Text: data.Text})
	} else {
		a.give(Event{Kind: EventDropText, X: x, Y: y, Text: data.Text})
	}
}

// dragOver notes a drag carrying k from another application hovering at x, y.
func (a *App) dragOver(x, y int32, k DropKind, have DragData) {
	a.mx, a.my = int32(float64(x)*a.win.ratio), int32(float64(y)*a.win.ratio)
	a.drag.enterExternal(a.mx, a.my, k, have)
}

// dragLeaves hands a drag from this window to the OS once the pointer is
// outside it, if it carries files or text. The OS then owns the drag.
func (a *App) dragLeaves() {
	d := &a.drag
	if !d.active || d.ext || (a.mx >= 0 && a.my >= 0 && a.mx < a.win.w && a.my < a.win.h) {
		return
	}
	if d.data.kinds()&(DropFiles|DropText) == 0 {
		return
	}
	if a.win.dragOut(d.data) {
		d.cancel()
		a.held = false
	}
}
