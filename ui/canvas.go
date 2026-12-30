package ui

// Rect is a rectangle in pixels.
type Rect struct{ X, Y, W, H int32 }

// Size is a size in logical pixels.
type Size struct{ W, H int32 }

// Point is a position in pixels.
type Point struct{ X, Y int32 }

// ButtonStyle is how Canvas.Button looks.
type ButtonStyle int

const (
	ButtonNormal ButtonStyle = iota
	ButtonOn                 // a selected tab or toggle
	ButtonAccent             // the main action
	ButtonGhost              // no background until hovered
	ButtonDanger             // a destructive action: delete, discard
)

// View is a page's content.
type View interface {
	// Draw draws the page in r and registers its widgets for this frame.
	Draw(c *Canvas, r Rect)
	// Event sees keys, text and wheel input before the toolkit; true if handled.
	Event(e Event) bool
}

// Canvas is the drawing handle passed to View.Draw. Draw only inside
// Draw; Say and Theme may be used later, on the UI goroutine.
type Canvas struct{ a *App }

// Theme is the app's theme.
func (c *Canvas) Theme() *Theme { return &c.a.theme }

// Px is n logical pixels in device pixels.
func (c *Canvas) Px(n float64) int32 { return c.a.px(n) }

// Cells reports whether the canvas is a character grid (a terminal): sizes
// are then whole cells and pixel decorations such as hairlines do not fit.
func (c *Canvas) Cells() bool { return c.a.rd.cell }

// Cols is a horizontal size: px logical pixels in a window, cols character
// cells in a terminal. Use it (and Rows) for layout that should sit on the
// cell grid; Px stays for sizes that only make sense in pixels.
func (c *Canvas) Cols(px float64, cols int) int32 { return c.a.either(px, int32(cols)*cellW) }

// Rows is a vertical size: px logical pixels in a window, rows character
// cells in a terminal.
func (c *Canvas) Rows(px float64, rows int) int32 { return c.a.either(px, int32(rows)*cellH) }

// Mouse is the pointer position in pixels.
func (c *Canvas) Mouse() (x, y int32) { return c.a.mx, c.a.my }

// Fill fills r.
func (c *Canvas) Fill(r Rect, col RGBA) { c.a.fill(r.X, r.Y, r.W, r.H, col) }

// Round fills r with corners of radius rad pixels.
func (c *Canvas) Round(r Rect, rad int32, col RGBA) { c.a.round(r.X, r.Y, r.W, r.H, rad, col) }

// Outline draws r's border, thickness t, over inside.
func (c *Canvas) Outline(r Rect, rad, t int32, col, inside RGBA) {
	c.a.outline(r.X, r.Y, r.W, r.H, rad, t, col, inside)
}

// Text draws s with its top left at x, y, size logical pixels high, and
// returns its width.
func (c *Canvas) Text(s string, x, y int32, size float64, bold bool, col RGBA) int32 {
	return c.a.text(s, x, y, size, bold, col)
}

// StrikeText draws s like Text with a line through it, and returns its width.
func (c *Canvas) StrikeText(s string, x, y int32, size float64, bold bool, col RGBA) int32 {
	w := c.a.text(s, x, y, size, bold, col)
	lh := c.a.lineHeight(size, bold)
	c.a.strike(Rect{x, y + lh/2, w, max(lh/14, 1)}, y, col)
	return w
}

// MonoText draws s in the monospaced face and returns its width.
func (c *Canvas) MonoText(s string, x, y int32, col RGBA) int32 { return c.a.monoText(s, x, y, col) }

// TextWidth measures s in pixels.
func (c *Canvas) TextWidth(s string, size float64, bold bool) int32 {
	return c.a.textWidth(s, size, bold)
}

// RowHeight is the height of one control row: ControlH in a window, one cell
// in a terminal. Stack rows of text at this pitch to keep them even.
func (c *Canvas) RowHeight() int32 { return c.a.uy(c.a.metrics().ControlH) }

// LineHeight is a face's height in pixels.
func (c *Canvas) LineHeight(size float64, bold bool) int32 { return c.a.lineHeight(size, bold) }

// Wrap breaks s into lines of at most width pixels, at spaces.
func (c *Canvas) Wrap(s string, width int32, size float64) []string {
	return c.a.wrap(s, width, size)
}

// Ellipsize shortens s with "…" to fit width pixels.
func (c *Canvas) Ellipsize(s string, width int32, size float64, bold bool) string {
	return c.a.ellipsize(s, width, size, bold)
}

// Button draws a button (a label ending in " ▼" is a dropdown), runs fn
// when clicked (nil greys it) and returns its width.
func (c *Canvas) Button(label string, x, y int32, style ButtonStyle, fn func()) int32 {
	return c.a.button(label, x, y, style, fn)
}

// Checkbox draws a checkbox with an optional label and returns its width.
func (c *Canvas) Checkbox(x, y int32, on bool, label string, fn func()) int32 {
	return c.a.checkbox(x, y, on, label, fn)
}

// ID names the next widget drawn, for tests (Sim.FindID) and assistive
// technology (UIA AutomationId). Optional: widgets work without one.
func (c *Canvas) ID(id string) { c.a.ax.id = id }

// OnTop runs fn so that what it draws stays above modals and their dimming,
// and takes clicks while one is open: a custom title bar's caption buttons.
// With no modal open it runs fn at once.
func (c *Canvas) OnTop(fn func(*Canvas)) {
	if len(c.a.modals) == 0 {
		fn(c)
		return
	}
	c.a.onTop = append(c.a.onTop, fn)
}

// Focusable is a widget App.Focus can give the keyboard to.
type Focusable interface{ takeKeys(a *App) }

func (t *TextArea) takeKeys(a *App) { a.focusArea, a.focus, a.focusKey = t, nil, nil }
func (f *Field) takeKeys(a *App)    { a.focus, a.focusArea, a.focusKey = f, nil, nil }
func (cb *Combo) takeKeys(a *App) {
	a.focus, a.focusArea, a.focusKey = nil, nil, cb
	cb.focused = !cb.Disabled
}
func (mc *MultiCombo) takeKeys(a *App) {
	a.focus, a.focusArea, a.focusKey = nil, nil, mc
	mc.focused = !mc.Disabled
}
func (w *BarChart) takeKeys(a *App)    { a.grabStop(w, &w.focused, w.OnClick != nil) }
func (w *DatePicker) takeKeys(a *App)  { a.grabStop(w, &w.focused, !w.Disabled) }
func (w *Expander) takeKeys(a *App)    { a.grabStop(w, &w.focused, true) }
func (w *Graph) takeKeys(a *App)       { a.grabStop(w, &w.focused, true) }
func (w *Link) takeKeys(a *App)        { a.grabStop(w, &w.focused, !w.Disabled) }
func (w *List) takeKeys(a *App)        { a.grabStop(w, &w.focused, true) }
func (w *Radio) takeKeys(a *App)       { a.grabStop(w, &w.focused, !w.Disabled) }
func (w *ScrollView) takeKeys(a *App)  { a.grabStop(w, &w.focused, true) }
func (w *Slider) takeKeys(a *App)      { a.grabStop(w, &w.focused, !w.Disabled) }
func (w *Spin) takeKeys(a *App)        { a.grabStop(w, &w.focused, !w.Disabled) }
func (w *Splitter) takeKeys(a *App)    { a.grabStop(w, &w.focused, true) }
func (w *Switch) takeKeys(a *App)      { a.grabStop(w, &w.focused, !w.Disabled) }
func (w *Table) takeKeys(a *App)       { a.grabStop(w, &w.focused, true) }
func (w *Tabs) takeKeys(a *App)        { a.grabStop(w, &w.focused, true) }
func (w *Timeline) takeKeys(a *App)    { a.grabStop(w, &w.focused, true) }
func (w *Tree) takeKeys(a *App)        { a.grabStop(w, &w.focused, true) }
func (w *VirtualGrid) takeKeys(a *App) { a.grabStop(w, &w.focused, true) }
func (w *VirtualList) takeKeys(a *App) { a.grabStop(w, &w.focused, true) }

// Focused reports whether t has the keyboard focus.
func (c *Canvas) Focused(t Focusable) bool {
	switch v := t.(type) {
	case *TextArea:
		return c.a.focusArea == v
	case *CodeBlock:
		return c.a.focusArea == &v.TextArea
	case *Field:
		return c.a.focus == v
	case *Combo:
		return v.focused && c.a.focusKey == any(v)
	case *MultiCombo:
		return v.focused && c.a.focusKey == any(v)
	case *DatePicker:
		return v.focused && c.a.ownsKeys(v)
	case *Expander:
		return v.focused && c.a.ownsKeys(v)
	case *Graph:
		return v.focused && c.a.ownsKeys(v)
	case *Link:
		return v.focused && c.a.ownsKeys(v)
	case *List:
		return v.focused && c.a.ownsKeys(v)
	case *Radio:
		return v.focused && c.a.ownsKeys(v)
	case *ScrollView:
		return v.focused && c.a.ownsKeys(v)
	case *Slider:
		return v.focused && c.a.ownsKeys(v)
	case *Spin:
		return v.focused && c.a.ownsKeys(v)
	case *Splitter:
		return v.focused && c.a.ownsKeys(v)
	case *Switch:
		return v.focused && c.a.ownsKeys(v)
	case *Table:
		return v.focused && c.a.ownsKeys(v)
	case *Tabs:
		return v.focused && c.a.ownsKeys(v)
	case *Timeline:
		return v.focused && c.a.ownsKeys(v)
	case *Tree:
		return v.focused && c.a.ownsKeys(v)
	case *VirtualGrid:
		return v.focused && c.a.ownsKeys(v)
	case *VirtualList:
		return v.focused && c.a.ownsKeys(v)
	}
	return false
}

// Focus gives the keyboard to t, any widget with keys of its own (a *Field,
// *TextArea, *Table, *List, *VirtualGrid and so on); nil takes it away.
// Call it on the UI goroutine: from an event handler or callback, or from
// inside App.Post. The next frame shows the caret.
func (a *App) Focus(t Focusable) {
	a.assertUI("Focus")
	if t == nil {
		a.focus, a.focusArea, a.focusKey = nil, nil, nil
		a.moved = true
	} else {
		a.moved = true
		t.takeKeys(a)
	}
	a.dirty = true
}

// App is the window's App, for opening modals.
func (c *Canvas) App() *App { return c.a }

// Status shows s in the status bar for this frame only (Say's message
// wins while it lasts). Call it from Draw, every frame.
func (c *Canvas) Status(s string) { c.a.status = s }

// OpenMenuItems opens a context menu of items at x, y.
func (c *Canvas) OpenMenuItems(x, y int32, items []MenuItem) { c.a.openItems(x, y, items, nil) }

// Scrollbar draws a bar for lines first..first+visible of total.
func (c *Canvas) Scrollbar(x, y, h int32, first, visible, total int) {
	c.a.scrollbar(x, y, h, first, visible, total)
}

// OpenPopup opens a dropdown list under a button at x, y, w wide.
func (c *Canvas) OpenPopup(x, y, w int32, items []string, current int, pick func(i int)) {
	m := c.a.metrics()
	c.a.openPopup(x, y+c.a.uy(m.ControlH+m.DropGap), w, items, current, pick) // y is a control's top: the list goes under it
	c.a.dropdown(y)
}

// Say shows msg in the status bar; an error stays until replaced.
func (c *Canvas) Say(msg string, isErr bool) { c.a.say(msg, isErr) }

// CaptionButtons draws a borderless window's minimize, maximize (or
// restore) and close buttons at the right of r, the title bar, and returns
// the x where they start: HitTest should not answer HitDrag from there on.
func (c *Canvas) CaptionButtons(r Rect) int32 {
	a, t := c.a, &c.a.theme
	if a.rd.cell { // the terminal has its own title bar and controls
		return r.X + r.W
	}
	bw, g, s := a.px(46), a.px(10), max(a.px(1), 1)
	x0 := r.X + r.W - 3*bw
	for i := range 3 {
		b := Rect{x0 + int32(i)*bw, r.Y, bw, r.H}
		if c.Hovered(b) {
			if i == 2 {
				c.Fill(b, t.ButtonDanger)
			} else {
				c.Fill(b, t.SurfaceHover)
			}
		}
		gx, gy := b.X+(bw-g)/2, b.Y+(r.H-g)/2
		switch i {
		case 0:
			c.Fill(Rect{gx, gy + g/2, g, s}, t.Text)
			c.OnClick(b, func(bool) { a.Minimize() })
		case 1:
			box := func(x, y, w int32) { // a square outline
				c.Fill(Rect{x, y, w, s}, t.Text)
				c.Fill(Rect{x, y + w - s, w, s}, t.Text)
				c.Fill(Rect{x, y, s, w}, t.Text)
				c.Fill(Rect{x + w - s, y, s, w}, t.Text)
			}
			if a.Maximized() { // restore: a square in front of another
				d := a.px(2)
				box(gx, gy+d, g-d)
				c.Fill(Rect{gx + d, gy, g - d, s}, t.Text)
				c.Fill(Rect{gx + g - s, gy, s, g - d}, t.Text)
				c.OnClick(b, func(bool) { a.Restore() })
			} else {
				box(gx, gy, g)
				c.OnClick(b, func(bool) { a.Maximize() })
			}
		case 2:
			xc := t.Text
			if c.Hovered(b) {
				xc = a.onAccent()
			}
			for k := int32(0); k < g; k++ { // an X, one step a pixel
				c.Fill(Rect{gx + k, gy + k, s, s}, xc)
				c.Fill(Rect{gx + g - 1 - k, gy + k, s, s}, xc)
			}
			c.OnClick(b, func(bool) { a.Quit() })
		}
	}
	return x0
}

// OnClick registers fn for clicks in r.
func (c *Canvas) OnClick(r Rect, fn func(double bool)) { c.a.clipHit(r.X, r.Y, r.W, r.H, fn) }

// Hovered reports whether the pointer is over r.
func (c *Canvas) Hovered(r Rect) bool { return c.a.hovered(r.X, r.Y, r.W, r.H) }

// HandCursor shows the pointing hand while the pointer is over r: it marks an
// area made clickable with OnClick. A terminal has no pointer to change.
func (c *Canvas) HandCursor(r Rect) {
	if c.Hovered(r) {
		c.a.win.cursor = CursorHand
	}
}

// PushClip clips drawing to r, within the current clip.
func (c *Canvas) PushClip(r Rect) { c.a.pushClip(r.X, r.Y, r.W, r.H) }

// PopClip undoes PushClip.
func (c *Canvas) PopClip() { c.a.popClip() }

// SelText draws a line of selectable text in region id (drag to select,
// right click to copy) and returns its width. sep joins the region's
// lines when copied.
func (c *Canvas) SelText(id, sep, s string, x, y int32, size float64, bold bool, col RGBA) int32 {
	return c.a.stext(id, sep, s, x, y, size, bold, col)
}

// Set replaces the text.
func (t *TextArea) Set(s string) { t.set(s) }

// Text returns the text.
func (t *TextArea) Text() string { return t.text() }

// Insert types s at the caret.
func (t *TextArea) Insert(s string) { t.insert(s) }

// Set replaces the text, caret at the end.
func (f *Field) Set(s string) { f.set(s) }

// Label sets the accessible name of the next widget drawn, for when the
// visible text alone is ambiguous, such as a "Delete" button on each row
// ("Delete Alice"). Sim.FindNode finds the widget by this name.
func (c *Canvas) Label(name string) { c.a.ax.label = name }
