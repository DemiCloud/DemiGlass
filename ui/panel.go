package ui

// Panel is a movable window drawn inside the app window: a title bar to drag
// it by, a close button and, with Resizable, edges to drag its size. Unlike a
// Dialog it does not block the page: the page and other panels keep working
// while it is open, and a click brings a panel to the front.
//
// A panel's Body is drawn inside it like a Dialog's, and gets key and text
// events while the panel is the active one (the last clicked). Ctrl+F6 goes
// from panel to panel and Ctrl+F4 closes the active one. Ctrl+F7 moves it and,
// with Resizable, Ctrl+F8 sizes it: the arrows step, Enter keeps the result and
// Esc puts it back.
type Panel struct {
	Title     string
	Body      View
	Size      Size  // logical pixels; 360 x 240 if zero
	Pos       Point // logical pixels from the window's top left; zero cascades from the centre
	Resizable bool
	OnClose   func() // runs once the panel has closed, however it closed

	a *App
	r Rect // device pixels, set when first drawn
}

// panelState is the open panels, back to front, and what is dragging one.
type panelState struct {
	panels []*Panel
	active *Panel
	pdrag  panelDrag
	cover  []Rect // panels above what is being drawn: they hide its hover
	pkeys  panelKeys
}

// panelKeys is a move or resize by the arrow keys.
type panelKeys struct {
	p      *Panel
	r      Rect // the panel when it began
	resize bool
}

// panelDrag is a title-bar move (edge 0) or an edge resize.
type panelDrag struct {
	p      *Panel
	edge   uint8
	x, y   int32 // the pointer when it began
	r      Rect  // the panel when it began
	resize bool
}

const (
	edgeL uint8 = 1 << iota
	edgeR
	edgeT
	edgeB
)

// Open shows the panel over the page, in front of the other panels. Call it
// from the loop (an event, a click or a Post func). A panel already open is
// raised.
func (p *Panel) Open(a *App) {
	p.a = a
	for _, q := range a.panels {
		if q == p {
			a.raisePanel(p)
			return
		}
	}
	p.r = Rect{}
	a.panels = append(a.panels, p)
	a.active = p
	a.dirty = true
}

// Close closes the panel and runs OnClose; it does nothing if it is closed.
func (p *Panel) Close() {
	a := p.a
	if a == nil {
		return
	}
	for i, q := range a.panels {
		if q == p {
			a.panels = append(a.panels[:i:i], a.panels[i+1:]...)
			if a.active == p {
				a.active = nil
			}
			if a.pdrag.p == p {
				a.pdrag = panelDrag{}
			}
			if a.pkeys.p == p {
				a.pkeys = panelKeys{}
			}
			a.dirty = true
			if p.OnClose != nil {
				p.OnClose()
			}
			return
		}
	}
}

// Raise brings the panel in front of the others and makes it the active one.
func (p *Panel) Raise() {
	if p.a != nil {
		p.a.raisePanel(p)
	}
}

func (a *App) raisePanel(p *Panel) {
	for i, q := range a.panels {
		if q == p {
			a.panels = append(append(a.panels[:i:i], a.panels[i+1:]...), p)
			a.active = p
			a.dirty = true
			return
		}
	}
}

func (a *App) panelBar() int32  { return a.uy(a.metrics().ControlH) }
func (a *App) panelEdge() int32 { return max(a.ux(a.metrics().PanelEdge), 1) }

func (r Rect) has(x, y int32) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

// panelKey is Ctrl+F4, which closes the active panel, Ctrl+F6, which brings
// the rearmost one to the front, and Ctrl+F7 and Ctrl+F8, which move and size
// the active one; false if there is no panel for it.
func (a *App) panelKey(sc int32) bool {
	if len(a.panels) == 0 || len(a.modals) > 0 {
		return false
	}
	p := a.active
	switch {
	case sc == scF6:
		a.blur()
		a.focusKey = nil
		a.raisePanel(a.panels[0])
	case p == nil:
		return false
	case sc == scF4:
		p.Close()
	case p.r.W > 0 && (sc == scF7 || sc == scF8 && p.Resizable):
		a.pkeys = panelKeys{p, p.r, sc == scF8}
		a.dirty = true
	default:
		return false
	}
	return true
}

// panelArrow is a key while a panel is moved or sized from the keyboard; the
// mode takes them all.
func (a *App) panelArrow(sc int32) {
	k := a.pkeys
	dx, dy := a.ux(a.metrics().Pad), a.uy(a.metrics().Pad)
	if a.rd.cell {
		dx, dy = cellW, cellH
	}
	switch sc {
	case scLeft:
		dx, dy = -dx, 0
	case scRight:
		dy = 0
	case scUp:
		dx, dy = 0, -dy
	case scDown:
		dx = 0
	case scEscape:
		k.p.r = k.r
		fallthrough
	case scReturn, scKPEnter:
		a.pkeys = panelKeys{}
		a.dirty = true
		return
	default:
		return
	}
	r := k.p.r
	if k.resize {
		r.W, r.H = max(r.W+dx, a.panelBar()*4), max(r.H+dy, a.panelBar()*2)
	} else {
		r.X, r.Y = r.X+dx, r.Y+dy
	}
	k.p.r = a.clampPanel(r)
	a.dirty = true
}

// panelAt is the front-most panel under the point.
func (a *App) panelAt(x, y int32) *Panel {
	for i := len(a.panels) - 1; i >= 0; i-- {
		if p := a.panels[i]; p.r.has(x, y) {
			return p
		}
	}
	return nil
}

// panelZone says where in p the point is: the resize edges, the title bar,
// the close button.
func (a *App) panelZone(p *Panel, x, y int32) (edge uint8, title, closeBtn bool) {
	r, bar, g := p.r, a.panelBar(), a.panelEdge()
	if !r.has(x, y) {
		return
	}
	if p.Resizable {
		if x < r.X+g {
			edge |= edgeL
		} else if x >= r.X+r.W-g {
			edge |= edgeR
		}
		if y < r.Y+g {
			edge |= edgeT
		} else if y >= r.Y+r.H-g {
			edge |= edgeB
		}
	}
	if y < r.Y+bar {
		title = true
		closeBtn = x >= r.X+r.W-bar
	}
	return
}

func (a *App) panelsAbove(i int) []Rect {
	var rs []Rect
	for _, q := range a.panels[i+1:] {
		rs = append(rs, q.r)
	}
	return rs
}

func (a *App) covered() bool {
	for _, r := range a.cover {
		if r.has(a.mx, a.my) {
			return true
		}
	}
	return false
}

// panelPress starts a move or resize if the press is on a panel's title bar
// or edge, and raises the panel pressed. It reports whether it used the press.
func (a *App) panelPress() bool {
	a.pkeys = panelKeys{} // the pointer takes over; what the keys did stays
	if len(a.modals) > 0 || a.popup != nil {
		return false
	}
	p := a.panelAt(a.mx, a.my)
	if p == nil {
		a.active = nil
		return false
	}
	a.raisePanel(p)
	edge, title, closeBtn := a.panelZone(p, a.mx, a.my)
	switch {
	case closeBtn:
		return false
	case edge != 0:
		a.pdrag = panelDrag{p, edge, a.mx, a.my, p.r, true}
	case title:
		a.pdrag = panelDrag{p, 0, a.mx, a.my, p.r, false}
	default:
		return false
	}
	a.held = false
	return true
}

// panelMove follows the pointer while a panel is being moved or resized.
func (a *App) panelMove() bool {
	d := a.pdrag
	if d.p == nil {
		return false
	}
	dx, dy := a.mx-d.x, a.my-d.y
	r := d.r
	if !d.resize {
		r.X, r.Y = r.X+dx, r.Y+dy
	} else {
		minW, minH := a.panelBar()*4, a.panelBar()*2
		if d.edge&edgeL != 0 {
			dx = min(dx, r.W-minW)
			r.X, r.W = r.X+dx, r.W-dx
		}
		if d.edge&edgeR != 0 {
			r.W = max(r.W+dx, minW)
		}
		if d.edge&edgeT != 0 {
			dy = min(dy, r.H-minH)
			r.Y, r.H = r.Y+dy, r.H-dy
		}
		if d.edge&edgeB != 0 {
			r.H = max(r.H+dy, minH)
		}
	}
	d.p.r = a.clampPanel(r)
	a.dirty = true
	return true
}

// clampPanel keeps the title bar reachable: on screen, below the top edge.
func (a *App) clampPanel(r Rect) Rect {
	bar := a.panelBar()
	r.W, r.H = min(r.W, a.win.w), min(r.H, a.win.h)
	r.X = max(min(r.X, a.win.w-3*bar), 3*bar-r.W)
	r.Y = max(min(r.Y, a.win.h-bar), 0)
	if a.rd.cell {
		r.X, r.Y = r.X/cellW*cellW, r.Y/cellH*cellH
		r.W, r.H = r.W/cellW*cellW, r.H/cellH*cellH
	}
	return r
}

// place gives a panel that has not been drawn yet its first rectangle.
func (a *App) placePanel(p *Panel, n int) {
	sz := p.Size
	if sz.W == 0 || sz.H == 0 {
		sz = Size{360, 240}
	}
	w, h := a.px(float64(sz.W)), a.px(float64(sz.H))
	x, y := a.px(float64(p.Pos.X)), a.px(float64(p.Pos.Y))
	if p.Pos == (Point{}) {
		step := a.panelBar() * (int32(n%6) - 2)
		x, y = (a.win.w-w)/2+step, (a.win.h-h)/2+step
	}
	p.r = a.clampPanel(Rect{x, y, w, h})
}

// drawPanels draws the panels back to front, above the page and below the
// modals.
func (a *App) drawPanels() {
	c := &Canvas{a}
	for i, p := range a.panels {
		if p.r.W == 0 {
			a.placePanel(p, i)
		}
		p.r = a.clampPanel(p.r)
	}
	for i, p := range a.panels {
		a.cover = a.panelsAbove(i)
		a.drawPanel(c, p)
	}
	a.cover = nil
}

func (a *App) drawPanel(c *Canvas, p *Panel) {
	r, bar := p.r, a.panelBar()
	m := a.metrics()
	const one = 1.0
	bd, rad := a.deco(one), a.deco(m.Pad)
	sh := a.deco(m.PadSmall)
	a.round(r.X+sh, r.Y+sh, r.W, r.H, rad, a.theme.Shadow)
	line := a.theme.Line
	if a.pkeys.p == p { // the arrows are moving or sizing it
		line = a.theme.Accent
		bd *= 2
	}
	a.round(r.X-bd, r.Y-bd, r.W+2*bd, r.H+2*bd, rad, line)
	a.round(r.X, r.Y, r.W, r.H, rad, a.theme.Popup)
	a.pushClip(r.X, r.Y, r.W, bar)
	a.round(r.X, r.Y, r.W, bar+rad, rad, a.theme.Bar)
	a.popClip()
	a.onClick(r.X, r.Y, r.W, r.H, func(bool) { a.blur() }) // under its widgets; hides the page
	col := a.theme.Muted
	if a.active == p {
		col = a.theme.Text
	}
	pad := a.ux(m.Pad)
	cb := Rect{r.X + r.W - bar, r.Y, bar, bar}
	t := a.ellipsize(p.Title, r.W-pad-bar, 13, true)
	a.text(t, r.X+pad, r.Y+(bar-a.lineHeight(13, true))/2, 13, true, col)
	if a.hovered(cb.X, cb.Y, cb.W, cb.H) {
		in := a.deco(m.PadSmall)
		a.round(cb.X+in, cb.Y+in, cb.W-2*in, cb.H-2*in, a.deco(m.PadSmall), a.theme.SurfaceHover)
	}
	a.text("×", cb.X+(cb.W-a.textWidth("×", 15, false))/2, cb.Y+(bar-a.lineHeight(15, false))/2, 15, false, col)
	a.clipHit(cb.X, cb.Y, cb.W, cb.H, func(bool) { p.Close() })
	a.note(Node{Role: RoleButton, Name: lang.Close, R: cb, Invoke: p.Close})
	if p.Body != nil {
		br := Rect{r.X + bd, r.Y + bar, r.W - 2*bd, r.H - bar - bd}
		a.pushClip(br.X, br.Y, br.W, br.H)
		p.Body.Draw(c, br)
		a.popClip()
	}
	if p.Resizable { // a grip of dots in the corner
		d, in := max(a.deco(m.PadSmall)/2, 1), a.deco(m.PadSmall)
		for i := int32(0); i < 3; i++ {
			for j := int32(0); j <= i; j++ {
				a.fill(r.X+r.W-in-i*2*d-d, r.Y+r.H-in-j*2*d-d, d, d, a.theme.Muted)
			}
		}
	}
	// The cursor shows what a drag from here would do.
	edge := uint8(0)
	if a.pdrag.p == p {
		edge = a.pdrag.edge
	} else if a.pdrag.p == nil && len(a.modals) == 0 && a.popup == nil && !a.covered() {
		edge, _, _ = a.panelZone(p, a.mx, a.my)
	}
	switch {
	case edge&(edgeT|edgeB) != 0 && edge&(edgeL|edgeR) == 0:
		a.win.cursor = CursorResizeV
	case edge != 0:
		a.win.cursor = CursorResizeH
	}
}
