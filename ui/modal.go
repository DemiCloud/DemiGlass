package ui

// modalEntry is a modal View and the focus to give back when it closes.
type modalEntry struct {
	view  View
	focus focusSave
}

// overlayState is what sits over the page: the open popup (menu, combo list,
// calendar), the modal stack, and the context menu a right-click asked for.
type overlayState struct {
	popup  *popup
	modals []modalEntry
	menuAt func()
	// contexts are the ContextMenu areas of the frame, for the Menu key.
	contexts []contextArea
	// bareAreas counts those of this frame that became tab stops.
	bareAreas int
	// menuMore follows the items of a Canvas.ContextMenu as it opens: Copy,
	// for a right click over selected text.
	menuMore []MenuItem
	onTop    []func(*Canvas) // Canvas.OnTop work, drawn after the modals
	panelState
}

// PushModal shows v over the window, full size, on a dimmed backdrop. Only
// the top modal takes input; Esc closes it unless it handles Esc itself. If
// v has a Closed() method, it is called when the modal closes. Call it from
// the loop (an event, a click or a Post func).
func (a *App) PushModal(v View) {
	a.modals = append(a.modals, modalEntry{v, a.saveFocus()})
	a.modalGen++
	a.popup = nil
	a.dirty = true
}

// ModalOpen reports whether a modal (a Dialog among them) is open.
func (a *App) ModalOpen() bool { return len(a.modals) > 0 }

// behindModal reports that what is being drawn lies under an open modal:
// its inputs take neither focus nor keys until the modal closes.
func (a *App) behindModal() bool { return len(a.modals) > 0 && a.layer < layerModal }

// PopModal closes the top modal and gives the focus back.
func (a *App) PopModal() {
	n := len(a.modals)
	if n == 0 {
		return
	}
	m := a.modals[n-1]
	a.modals = a.modals[:n-1]
	a.modalGen++
	a.restoreFocus(m.focus)
	a.popup = nil
	if c, ok := m.view.(interface{ Closed() }); ok {
		c.Closed()
	}
	a.dirty = true
}

// DialogButton is a button of a Dialog.
type DialogButton struct {
	Label   string
	Do      func() // may be nil
	Default bool   // Enter presses it; drawn in the accent colour
	Danger  bool   // a destructive action: drawn in the danger colour, over Default
	Cancel  bool   // Esc presses it
	Keep    bool   // the dialog stays open after Do
}

// Dialog is a modal View: a title, a body and a row of buttons, those in
// Left at the left edge and those in Right at the right.
type Dialog struct {
	Title       string
	Body        View // may be nil
	BodySize    Size // logical pixels; 360 x 120 if zero
	Left, Right []DialogButton
	Center      bool   // the title is centred, not at the left
	OnClose     func() // runs once the dialog has closed, however it closed

	a    *App
	text string // everything drawn last frame, for Ctrl+C
}

// Open shows the dialog as a modal.
func (d *Dialog) Open(a *App) {
	d.a = a
	a.PushModal(d)
}

// Close closes the dialog, if it is the top modal.
func (d *Dialog) Close() {
	if d.a != nil && len(d.a.modals) > 0 && d.a.modals[len(d.a.modals)-1].view == View(d) {
		d.a.PopModal()
	}
}

// Closed implements the modal's close hook: it runs OnClose.
func (d *Dialog) Closed() {
	if d.OnClose != nil {
		d.OnClose()
	}
}

// press closes the dialog first (unless Keep), so a Do may open another one.
func (d *Dialog) press(b DialogButton) {
	if !b.Keep {
		d.Close()
	}
	if b.Do != nil {
		b.Do()
	}
}

func (d *Dialog) find(f func(DialogButton) bool) (DialogButton, bool) {
	for _, g := range [][]DialogButton{d.Right, d.Left} {
		for _, b := range g {
			if f(b) {
				return b, true
			}
		}
	}
	return DialogButton{}, false
}

// Draw implements View; r is the whole window.
func (d *Dialog) Draw(c *Canvas, r Rect) {
	a := c.a
	prev, got := a.capture, []capText(nil)
	a.capture = &got
	defer func() { a.capture, d.text = prev, capString(got) }()
	bs := d.BodySize
	if bs.W == 0 || bs.H == 0 {
		bs = Size{360, 120}
	}
	// In a terminal the title gets a blank row above and below it.
	pad, gap := a.either(16, 2*cellW), a.either(8, cellW)
	padY := a.either(16, cellH)
	bh := a.uy(a.metrics().ControlH)
	title := a.either(40, 3*cellH)
	bodyW, bodyH := a.px(float64(bs.W)), a.px(float64(bs.H))
	if a.rd.cell { // whole cells
		bodyW, bodyH = (bodyW+cellW-1)/cellW*cellW, (bodyH+cellH-1)/cellH*cellH
	}
	bw := func(g []DialogButton) (w int32) {
		for _, b := range g {
			w += a.buttonW(b.Label) + gap
		}
		return
	}
	w := max(bodyW+2*pad, bw(d.Left)+bw(d.Right)+2*pad)
	w = min(w, r.W-2*gap)
	h := title + bodyH + padY + bh + padY
	h = min(h, r.H-2*gap)
	if a.rd.cell { // on the cell grid
		w, h = w/cellW*cellW, h/cellH*cellH
	}
	p := Rect{r.X + (r.W-w)/2, r.Y + (r.H-h)/2, w, h}
	if a.rd.cell {
		p.X, p.Y = p.X/cellW*cellW, p.Y/cellH*cellH
	}
	bd, rad := a.hair(), a.deco(10) // none in a terminal: the fill alone sets the panel apart
	a.round(p.X-bd, p.Y-bd, p.W+2*bd, p.H+2*bd, rad, a.theme.Line)
	a.round(p.X, p.Y, p.W, p.H, rad, a.theme.Popup)
	a.clipHit(p.X, p.Y, p.W, p.H, func(bool) { a.blur() }) // a click on the panel is not on the backdrop, and ends text focus unless a field takes it
	ty := p.Y + (title-a.lineHeight(14, true))/2 + a.px(2)
	if a.rd.cell {
		ty = p.Y + cellH
	}
	tt := a.ellipsize(d.Title, p.W-2*pad, 14, true)
	tx := p.X + pad
	if d.Center {
		tx = p.X + (p.W-a.textWidth(tt, 14, true))/2
	}
	a.text(tt, tx, ty, 14, true, a.theme.Text)
	if d.Body != nil {
		br := Rect{p.X + pad, p.Y + title, p.W - 2*pad, p.H - title - bh - 2*padY}
		c.PushClip(br)
		d.Body.Draw(c, br)
		c.PopClip()
	}
	y := p.Y + p.H - padY - bh
	x := p.X + pad
	// A row wider than the panel (long translated labels, a small screen)
	// gives every button an equal share, ellipsizing the labels.
	var cap int32
	if n := int32(len(d.Left) + len(d.Right)); n > 0 && bw(d.Left)+bw(d.Right) > p.W-2*pad+gap {
		cap = max((p.W-2*pad+gap)/n-gap, 0)
	}
	for _, b := range d.Left {
		x += a.buttonMax(b.Label, x, y, b.style(), func() { d.press(b) }, cap) + gap
	}
	rw := bw(d.Right)
	if cap > 0 {
		rw = 0
		for _, b := range d.Right {
			w := a.buttonW(b.Label)
			if w > cap {
				w = max(cap, a.ux(a.metrics().ButtonMinW))
			}
			rw += w + gap
		}
	}
	x = p.X + p.W - pad - rw + gap
	for _, b := range d.Right {
		x += a.buttonMax(b.Label, x, y, b.style(), func() { d.press(b) }, cap) + gap
	}
}

func (b DialogButton) style() ButtonStyle {
	switch {
	case b.Danger:
		return ButtonDanger
	case b.Default:
		return ButtonAccent
	}
	return ButtonNormal
}

// Event implements View: the body first, then Enter for the default button
// and Esc for the cancel button (or just closing).
func (d *Dialog) Event(e Event) bool {
	if d.Body != nil && d.Body.Event(e) {
		return true
	}
	if e.Kind != EventKey {
		return false
	}
	if e.Ctrl && !e.Shift && !e.Alt && e.Key == scC && d.a != nil && d.a.focus == nil && d.a.focusArea == nil && d.text != "" {
		d.a.copyText(d.text) // nothing selected: copy the whole dialog
		return true
	}
	switch e.Key {
	case KeyReturn, scKPEnter:
		if b, ok := d.find(func(b DialogButton) bool { return b.Default }); ok {
			d.press(b)
			return true
		}
	case KeyEscape:
		b, ok := d.find(func(b DialogButton) bool { return b.Cancel })
		if !ok {
			b = DialogButton{}
		}
		d.press(b)
		return true
	}
	return false
}
