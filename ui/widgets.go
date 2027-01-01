package ui

import (
	"strings"
	"sync"

	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"golang.org/x/image/font"
)

// Layers, drawn in order: a click goes to the topmost. A popup can open
// over a dialog (a picker).
const (
	layerPage = iota
	layerModal
	layerPopup
	layerWindow // the window's own buttons (titlebar.go): above everything, a dialog open or not
)

// hit is a clickable area drawn this frame.
type hit struct {
	x, y, w, h int32
	layer      int
	fn         func(double bool)
}

// onClick registers fn for a click in the rectangle, on the layer being
// drawn.
func (a *App) onClick(x, y, w, h int32, fn func(double bool)) {
	a.hits = append(a.hits, hit{x, y, w, h, a.layer, fn})
}

// top is the topmost layer open: clicks and hover below it are blocked.
func (a *App) top() int {
	switch {
	case a.popup != nil:
		return layerPopup
	case len(a.modals) > 0:
		return layerModal
	}
	return layerPage
}

// hovered reports whether the mouse is over the rectangle, on a layer
// that can be hovered.
func (a *App) hovered(x, y, w, h int32) bool {
	return a.layer >= a.top() && !a.covered() && a.mx >= x && a.mx < x+w && a.my >= y && a.my < y+h && a.inClip(a.mx, a.my)
}

// btnKey and chkKey identify a button or checkbox stop by its label.
type (
	btnKey string
	chkKey string
	dupKey struct {
		key any
		n   int
	}
)

// stop registers a keyboard stop for r on the layer being drawn and reports
// whether it has the keyboard focus. key says which control it is, the same
// every frame (the widget's pointer, or its label for a button); a key used
// again in a frame is told apart by its order.
func (a *App) stop(key any, r Rect, fn func(), f *Field) bool {
	if a.layer < a.top() {
		return false
	}
	if a.stopN == nil {
		a.stopN = map[any]int{}
	}
	n := a.stopN[key]
	a.stopN[key]++
	if n > 0 {
		key = dupKey{key, n}
	}
	a.stops = append(a.stops, tabStop{r: r, fn: fn, fld: f, key: key})
	return key == a.focusKey
}

// keyButton makes r, drawn by the caller, a button to the keyboard and to
// screen readers: a Tab stop that Enter and Space press, framed while it has
// the focus.
func (a *App) keyButton(key any, r Rect, n Node, fn func()) {
	if a.layer >= a.top() && a.stop(key, r, fn, nil) {
		n.Focused = true
		a.focusFrame(r, a.theme.Accent)
	}
	n.Role, n.R, n.Invoke = RoleButton, r, fn
	a.note(n)
}

// kbStop registers a widget as a tab stop and keeps its flags: focused is
// whether it takes keys, kbOn whether it had the keyboard focus last frame. A
// widget focused by a click loses it when the keyboard goes to another stop or
// App.Focus moves it. A popup or modal over the widget changes neither.
func (a *App) kbStop(key any, r Rect, fn func(), focused, kbOn *bool) {
	if a.layer < a.top() {
		return
	}
	on := a.stop(key, r, fn, nil)
	if on {
		*focused = true
	} else if *kbOn || a.focusKey != nil || a.dropping {
		*focused = false
	}
	*kbOn = on
}

func (a *App) click(double bool) {
	a.pressOn = false
	top := a.top()
	// The keyboard stays where it is for a click on the control that has it,
	// or on a menu or drop-down; any other click takes it away.
	held := a.focusKey
	if top != layerPopup && a.stopAt(a.mx, a.my) != held {
		a.focusKey = nil
	}
	field, area := a.focus, a.focusArea
	for i := len(a.hits) - 1; i >= 0; i-- {
		h := a.hits[i]
		if h.layer < top {
			break
		}
		if a.passing && h.layer == layerPopup {
			continue
		}
		if a.mx >= h.x && a.mx < h.x+h.w && a.my >= h.y && a.my < h.y+h.h {
			h.fn(double)
			// A click that put the caret elsewhere moved the keyboard too.
			if a.focusKey == held && (a.focus != field || a.focusArea != area) {
				a.focusKey = nil
			}
			return
		}
	}
	// A click outside every field ends editing, on the page or in a modal.
	if top != layerPopup {
		a.blur()
	}
}

// Clipping: rectangles intersect as they nest.
func (a *App) pushClip(x, y, w, h int32) {
	r := Rect{X: x, Y: y, W: w, H: h}
	if n := len(a.clips); n > 0 {
		c := a.clips[n-1]
		x0, y0 := max(r.X, c.X), max(r.Y, c.Y)
		x1, y1 := min(r.X+r.W, c.X+c.W), min(r.Y+r.H, c.Y+c.H)
		r = Rect{X: x0, Y: y0, W: max(0, x1-x0), H: max(0, y1-y0)}
	}
	a.clips = append(a.clips, r)
	a.rd.pnt.setClip(r)
}

func (a *App) popClip() {
	a.clips = a.clips[:len(a.clips)-1]
	if n := len(a.clips); n > 0 {
		a.rd.pnt.setClip(a.clips[n-1])
	} else {
		a.rd.pnt.noClip()
	}
}

func (a *App) inClip(x, y int32) bool {
	if len(a.clips) == 0 {
		return true
	}
	c := a.clips[len(a.clips)-1]
	return x >= c.X && x < c.X+c.W && y >= c.Y && y < c.Y+c.H
}

// clipHit registers fn for the part of the rectangle inside the clip.
func (a *App) clipHit(x, y, w, h int32, fn func(bool)) {
	if n := len(a.clips); n > 0 {
		c := a.clips[n-1]
		x0, y0 := max(x, c.X), max(y, c.Y)
		x1, y1 := min(x+w, c.X+c.W), min(y+h, c.Y+c.H)
		if x1 <= x0 || y1 <= y0 {
			return
		}
		x, y, w, h = x0, y0, x1-x0, y1-y0
	}
	a.onClick(x, y, w, h, fn)
}

// darken mixes c toward black by f.
func darken(c RGBA, f float64) RGBA {
	m := func(v uint8) uint8 { return uint8(float64(v) * (1 - f)) }
	return RGBA{m(c.R), m(c.G), m(c.B), c.A}
}

// lighten mixes c toward white by f.
func lighten(c RGBA, f float64) RGBA {
	m := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*f) }
	return RGBA{m(c.R), m(c.G), m(c.B), c.A}
}

// buttonW is a button's width for label.
func (a *App) buttonW(label string) int32 {
	label, arrow := strings.CutSuffix(label, " ▼")
	return max(a.textWidth(label, 13, false)+a.buttonPad(arrow), a.ux(a.metrics().ButtonMinW))
}

// buttonPad is the width of a button beyond its label.
func (a *App) buttonPad(arrow bool) int32 {
	w := a.px(24)
	if arrow {
		w += a.px(16)
	}
	return w
}

// button draws a button whose label may end in " ▼" (a dropdown), runs fn
// when clicked, and returns its width.
func (a *App) button(label string, x, y int32, style ButtonStyle, fn func()) int32 {
	return a.buttonMax(label, x, y, style, fn, 0)
}

// buttonMax is button, no wider than maxW (0: no limit); a label that does
// not fit is ellipsized.
func (a *App) buttonMax(label string, x, y int32, style ButtonStyle, fn func(), maxW int32) int32 {
	w, h := a.buttonW(label), a.uy(a.metrics().ControlH)
	label, arrow := strings.CutSuffix(label, " ▼")
	if maxW > 0 && w > maxW {
		w = max(maxW, a.ux(a.metrics().ButtonMinW))
		label = a.ellipsize(label, max(w-a.buttonPad(arrow), 0), 13, false)
	}
	col, tc := a.theme.Button, a.theme.Text
	switch style {
	case ButtonOn:
		col = a.theme.ButtonOn
	case ButtonAccent:
		col = a.theme.ButtonAccent
	case ButtonGhost:
		col = RGBA{}
	case ButtonDanger:
		col = a.theme.ButtonDanger
	}
	if a.rd.cell && style == ButtonNormal && fn != nil { // a cell has no border: set the face apart from the surface
		if luminance(a.theme.Surface) < 0.5 {
			col = lighten(col, 0.16)
		} else {
			col = darken(col, 0.1)
		}
	}
	if fn == nil {
		tc = a.theme.Faint
		if style == ButtonAccent || style == ButtonDanger {
			col = a.theme.Button
		}
	} else if a.hovered(x, y, w, h) {
		col = a.theme.Highlight
		switch style {
		case ButtonAccent:
			col = a.theme.Accent
		case ButtonDanger:
			col = lighten(a.theme.ButtonDanger, 0.18)
		}
		if a.pressOn && a.press == (Rect{X: x, Y: y, W: w, H: h}) { // pressed here, and still over it: a shade down from hovered
			col = darken(col, 0.15)
		}
	}
	if style == ButtonDanger && fn != nil {
		tc = a.onAccent()
	}
	rad := a.deco(6) // the same corner as a field's
	foc := fn != nil && a.stop(btnKey(label), Rect{X: x, Y: y, W: w, H: h}, fn, nil)
	if foc && a.flashLive() { // Enter or Space just pressed it: show the press for a moment
		if col.A == 0 {
			col = a.theme.Highlight
		}
		col = darken(col, 0.15)
	}
	a.note(Node{Role: RoleButton, Name: label, R: Rect{X: x, Y: y, W: w, H: h}, Focused: foc, Disabled: fn == nil, Selected: style == ButtonOn, Invoke: a.settling(fn)})
	if foc {
		g := a.px(2)
		a.round(x-g, y-g, w+2*g, h+2*g, rad+g, a.theme.Accent)
		a.round(x, y, w, h, rad, a.theme.Background)
	}
	if col.A != 0 {
		a.round(x, y, w, h, rad, col)
	}
	lh := a.lineHeight(13, false)
	// A button wider than its label (ButtonMinW) centres label and arrow.
	pad := max((w-a.textWidth(label, 13, false)-a.buttonPad(arrow))/2, 0)
	tw := a.text(label, x+pad+a.px(12), y+(h-lh)/2, 13, false, tc)
	if arrow {
		al := a.lineHeight(8, false)
		a.text("▼", x+pad+a.px(18)+tw, y+(h-al)/2, 8, false, a.theme.Muted)
	}
	if fn != nil {
		// A button acts when the mouse is released over it, so a press shows
		// and can be taken back by moving away.
		a.clipHit(x, y, w, h, func(bool) { a.press, a.pressFn, a.pressOn = Rect{X: x, Y: y, W: w, H: h}, fn, true })
	}
	return w
}

// field is an editable line of text.
type Field struct {
	Text        string
	clicks      clickRun
	cur         int // caret, a byte offset
	Placeholder string
	OnEnter     func()
	OnChange    func(text string) // the user changed Text (Set does not call it)
	Nav         bool              // Up, Down, Left, Right, Home and End move a list, not the caret (the search field)
	ReadOnly    bool              // can be selected and copied, not typed in
	Password    bool              // a bullet per character; cannot be copied or cut; hidden from screen readers
	Disabled    bool              // greyed out: no focus, no input
	selection
	hist history // undo and redo
	tx   int32   // where the text starts, as last drawn
}

// pos is a caret position: a line and a byte offset in it. A field has
// one line.
type pos struct{ row, col int }

func (p pos) before(q pos) bool { return p.row < q.row || p.row == q.row && p.col < q.col }

// selection is the selected range of any text control: the fixed end,
// and whether there is a range. Fields and text areas share it, so a
// selection behaves the same in both.
type selection struct {
	anchor pos
	on     bool
}

// shiftHeld is whether Shift was down for the key being handled.
var shiftHeld bool

// ctrlHeld is the same for Ctrl; mouse events carry no modifiers, so the
// Table reads it.
var ctrlHeld bool

// begin is called before the caret at cur moves: Shift keeps or starts
// a selection there, anything else drops it.
func (s *selection) begin(cur pos) {
	if !shiftHeld {
		s.on = false
	} else if !s.on {
		s.anchor, s.on = cur, true
	}
}

// bounds orders the selection's ends; with no selection both are cur.
func (s *selection) bounds(cur pos) (lo, hi pos) {
	if !s.on {
		return cur, cur
	}
	if cur.before(s.anchor) {
		return cur, s.anchor
	}
	return s.anchor, cur
}

// clipKey maps the older clipboard chords to the common ones: Ctrl+Insert is
// copy, Shift+Insert paste and Shift+Delete cut.
func clipKey(sc int32, ctrl bool) (int32, bool) {
	switch {
	case sc == scInsert && ctrl:
		return scC, true
	case sc == scInsert && shiftHeld:
		return scV, true
	case sc == scDelete && shiftHeld && !ctrl:
		return scX, true
	}
	return sc, ctrl
}

// sys is the running app's driver, for the clipboard helpers, which have no
// App at hand; Run sets it.
var sys driver

// memClip is the clipboard when no window is running (under Sim).
var memClip struct {
	sync.Mutex
	text string
}

// getClipboard is the clipboard's text.
func getClipboard() string {
	if sys == nil {
		memClip.Lock()
		defer memClip.Unlock()
		return memClip.text
	}
	return sys.clipboard()
}

// clipboard puts text on the clipboard; empty text leaves it alone, so
// copying an empty selection does not wipe what was there.
func clipboard(text string) {
	if text != "" {
		putClipboard(text)
	}
}

// putClipboard sets the clipboard to text, empty included.
func putClipboard(text string) {
	if sys == nil {
		memClip.Lock()
		memClip.text = text
		memClip.Unlock()
		return
	}
	sys.setClipboard(text)
}

// shown is the text as drawn: s itself, or a bullet per grapheme in
// password mode. Widths and caret positions are measured on it.
func (f *Field) shown(s string) string {
	if !f.Password || s == "" {
		return s
	}
	return strings.Repeat("\u2022", uniseg.GraphemeClusterCount(s))
}

// prevWord and nextWord are the word stops from the caret; a password is one
// word, so its stops are the ends.
func (f *Field) prevWord() int {
	if f.Password {
		return 0
	}
	return prevWord(f.Text, f.cur)
}

func (f *Field) nextWord() int {
	if f.Password {
		return len(f.Text)
	}
	return nextWord(f.Text, f.cur)
}

func (f *Field) set(s string) { f.Text, f.cur, f.on = s, len(s), false }

// span is the selected byte range.
func (f *Field) span() (int, int) {
	lo, hi := f.bounds(pos{0, f.cur})
	return min(lo.col, len(f.Text)), min(hi.col, len(f.Text))
}

// deleteSel removes the selection, reporting whether there was one.
func (f *Field) deleteSel() bool {
	lo, hi := f.span()
	f.on = false
	if lo == hi {
		return false
	}
	f.Text, f.cur = f.Text[:lo]+f.Text[hi:], lo
	return true
}

// axText adds the caret and selection to the field's node, counted in what
// the node shows (a password's bullets).
func (f *Field) axText(n Node) Node {
	f.clamp()
	at := func(i int) int { return utf8.RuneCountInString(f.shown(f.Text[:i])) }
	lo, hi := f.span()
	n.text, n.caret, n.from, n.to = true, at(f.cur), at(lo), at(hi)
	if lo == hi {
		n.from, n.to = n.caret, n.caret
	}
	if !f.Disabled {
		n.sel = func(from, to int) {
			f.clamp()
			f.anchor, f.cur, f.on = pos{0, f.byteAt(from)}, f.byteAt(to), from != to
		}
	}
	return n
}

// byteAt is the offset in Text of rune i of what the field shows.
func (f *Field) byteAt(i int) int {
	s, at := f.Text, 0
	for ; i > 0 && at < len(s); i-- {
		if f.Password {
			c, _, _, _ := uniseg.FirstGraphemeClusterInString(s[at:], -1)
			at += len(c)
		} else {
			_, n := utf8.DecodeRuneInString(s[at:])
			at += n
		}
	}
	return at
}

// move sets the caret, extending the selection while Shift is held.
func (f *Field) move(to int) {
	f.begin(pos{0, f.cur})
	f.cur = to
}

// clamp pulls the caret and anchor back inside Text, which the app may have
// assigned directly.
func (f *Field) clamp() {
	f.cur = max(0, min(f.cur, len(f.Text)))
	f.anchor.col = max(0, min(f.anchor.col, len(f.Text)))
}

func (f *Field) insert(s string) {
	f.clamp()
	f.deleteSel()
	s = cleanLine(s)
	f.Text = f.Text[:f.cur] + s + f.Text[f.cur:]
	f.cur += len(s)
	if f.OnChange != nil {
		f.OnChange(f.Text)
	}
}

// key handles an editing key, reporting whether it was one.
func (f *Field) key(sc int32, ctrl bool) bool {
	sc, ctrl = clipKey(sc, ctrl)
	if f.Disabled {
		return false
	}
	if f.ReadOnly {
		return f.keyRaw(sc, ctrl)
	}
	if u, r := undoKey(sc, ctrl); u || r {
		undoRedo(f, r)
		return true
	}
	kind := -1
	switch {
	case sc == scBackspace || sc == scDelete:
		kind = editDelete
	case ctrl && (sc == scX || sc == scV):
		kind = editOther
	}
	if kind < 0 {
		return f.keyRaw(sc, ctrl)
	}
	ok := false
	edit(f, kind, "", func() { ok = f.keyRaw(sc, ctrl) })
	return ok
}

func (f *Field) keyRaw(sc int32, ctrl bool) bool {
	f.clamp()
	if f.ReadOnly && (sc == scBackspace || sc == scDelete || sc == scV && ctrl) {
		return false
	}
	changed := false
	switch sc {
	case scA:
		if !ctrl {
			return false
		}
		f.anchor, f.cur, f.on = pos{}, len(f.Text), true
		return true
	case scC, scX:
		if !ctrl {
			return false
		}
		if f.Password {
			return true
		}
		if lo, hi := f.span(); lo != hi {
			clipboard(f.Text[lo:hi])
			if sc == scX && !f.ReadOnly {
				f.deleteSel()
				changed = true
			}
		}
	case scBackspace:
		if f.deleteSel() {
			changed = true
		} else if f.cur > 0 {
			to := prevStop(f.Text, f.cur)
			if ctrl {
				to = f.prevWord()
			}
			f.Text, f.cur = f.Text[:to]+f.Text[f.cur:], to
			changed = true
		}
	case scDelete:
		if f.deleteSel() {
			changed = true
		} else if f.cur < len(f.Text) {
			to := nextStop(f.Text, f.cur)
			if ctrl {
				to = f.nextWord()
			}
			f.Text = f.Text[:f.cur] + f.Text[to:]
			changed = true
		}
	case scLeft:
		if f.Nav {
			return false
		}
		if lo, hi := f.span(); lo != hi && !shiftHeld {
			f.move(lo)
		} else if f.cur > 0 {
			if ctrl {
				f.move(f.prevWord())
			} else {
				f.move(prevStop(f.Text, f.cur))
			}
		}
	case scRight:
		if f.Nav {
			return false
		}
		if lo, hi := f.span(); lo != hi && !shiftHeld {
			f.move(hi)
		} else if f.cur < len(f.Text) {
			if ctrl {
				f.move(f.nextWord())
			} else {
				f.move(nextStop(f.Text, f.cur))
			}
		}
	case scHome:
		if f.Nav {
			return false
		}
		f.move(0)
	case scEnd:
		if f.Nav {
			return false
		}
		f.move(len(f.Text))
	case scV:
		if !ctrl {
			return false
		}
		f.insert(getClipboard())
		return true
	case scReturn, scKPEnter:
		if f.OnEnter == nil || f.ReadOnly {
			return false
		}
		f.OnEnter()
	default:
		return false
	}
	if changed && f.OnChange != nil {
		f.OnChange(f.Text)
	}
	return true
}

// drawField draws f in a box and makes a click focus it.
func (a *App) drawField(f *Field, x, y, w int32) {
	a.drawFieldIn(f, x, y, w, a.uy(a.metrics().ControlH), true)
}

// drawFieldIn is drawField in a box h high; stop says whether Tab visits it.
func (a *App) drawFieldIn(f *Field, x, y, w, h int32, stop bool) {
	if a.focus == f && a.behindModal() {
		a.focus = nil
	}
	if a.focus == f {
		a.focusSeen = true
	}
	focused := a.focus == f && !f.Disabled
	border, tcol := a.controlLine(), a.theme.Text
	if focused {
		border = a.theme.Accent
	}
	if f.Disabled {
		border, tcol = a.theme.Disabled, a.theme.Faint
	}
	a.border(x, y, w, h, a.deco(6), a.hair(), border, a.theme.Field, focused)
	a.note(f.axText(Node{Role: RoleEdit, Name: f.Placeholder, Value: f.shown(f.Text), R: Rect{X: x, Y: y, W: w, H: h}, Focused: focused, Disabled: f.Disabled}))
	lh := a.lineHeight(13, false)
	ty := y + (h-lh)/2
	fp := a.padX() + a.ux(a.metrics().PadSmall)
	inner := w - 2*fp
	a.pushClip(x+a.padX(), y, w-2*a.padX(), h)
	defer a.popClip()
	f.tx = x + fp
	pre := focused && !f.ReadOnly && a.composing()
	if f.Text == "" && !pre {
		a.text(a.ellipsize(f.Placeholder, inner, 13, false), x+fp, ty, 13, false, a.placeholder())
		if focused {
			r := Rect{x + fp, ty, a.hair(), lh}
			a.caret(r, a.theme.Accent)
			if !f.ReadOnly {
				a.imeAt(r)
			}
		}
	} else {
		// With pending IME text, it is shown at the caret and the caret
		// goes where the IME's cursor is.
		txt, cur, ps, pe := f.Text, f.cur, f.cur, f.cur
		if pre {
			txt = f.Text[:f.cur] + a.ime.pre.text + f.Text[f.cur:]
			cur, pe = f.cur+a.ime.pre.cur, f.cur+len(a.ime.pre.text)
		}
		// Scrolled so the caret stays in view.
		cx := a.textWidth(f.shown(txt[:cur]), 13, false)
		shift := int32(0)
		if focused {
			shift = max(0, cx-inner)
		}
		tx := x + fp - shift
		f.tx = tx
		if lo, hi := f.span(); focused && lo != hi && !pre {
			x0 := a.textWidth(f.shown(f.Text[:lo]), 13, false)
			a.fill(tx+x0, ty, a.textWidth(f.shown(f.Text[:hi]), 13, false)-x0, lh, a.theme.Selection)
		}
		a.text(f.shown(txt), tx, ty, 13, false, tcol)
		if focused && !f.ReadOnly {
			r := Rect{tx + cx, ty, a.hair(), lh}
			a.caret(r, a.theme.Accent)
			if pre {
				x0 := a.textWidth(f.shown(txt[:ps]), 13, false)
				r = a.imeMark(Rect{tx + x0, ty, a.textWidth(f.shown(txt[:pe]), 13, false) - x0, lh}, tcol)
			}
			a.imeAt(r)
		}
	}
	if f.Disabled {
		return
	}
	if stop {
		a.stop(f, Rect{X: x, Y: y, W: w, H: h}, nil, f)
	}
	a.clipHit(x, y, w, h, func(double bool) {
		if a.rightClicking {
			f.rightClickAt(a)
			return
		}
		a.focus, a.focusArea = f, nil
		// The caret goes where the click was; dragging selects, a double
		// click takes the word.
		f.begin(pos{0, f.cur})
		f.cur = f.colAt(a, a.mx)
		if !shiftHeld {
			f.anchor = pos{0, f.cur}
		}
		switch n := f.clicks.hit(a); {
		case n >= 3 && f.Text != "":
			f.anchor, f.cur, f.on = pos{0, 0}, len(f.Text), true
		case (double || n == 2) && f.Text != "":
			lo, hi := wordAt(f.Text, f.cur)
			if f.Password {
				lo, hi = 0, len(f.Text)
			}
			f.anchor, f.cur, f.on = pos{0, lo}, hi, lo != hi
		}
		a.dragFld = f
	})
	a.pasteRegion(x+a.padX(), y, w-2*a.padX(), h, func(s string) { f.pasteAt(a, s) })
}

// colAt is the byte offset of the character boundary nearest x.
func (f *Field) colAt(a *App, x int32) int {
	rel := x - f.tx
	best, bestD := len(f.Text), absW(a.textWidth(f.shown(f.Text), 13, false)-rel)
	for i := range f.Text {
		if d := absW(a.textWidth(f.shown(f.Text[:i]), 13, false) - rel); d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func absW(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// wordAt is the byte range of the run of non-space characters around byte
// offset i of s.
func wordAt(s string, i int) (lo, hi int) {
	lo, hi = i, i
	for lo > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:lo])
		if unicode.IsSpace(r) {
			break
		}
		lo -= n
	}
	for hi < len(s) {
		r, n := utf8.DecodeRuneInString(s[hi:])
		if unicode.IsSpace(r) {
			break
		}
		hi += n
	}
	return lo, hi
}

// dragSel extends a mouse selection in progress to the mouse.
func (a *App) dragSel() {
	if f := a.dragFld; f != nil {
		f.cur = f.colAt(a, a.mx)
		f.on = f.cur != f.anchor.col
	}
	if t := a.dragArea; t != nil {
		t.row, t.col = t.at(a.mx, min(max(a.my, t.gy), t.gy+t.grows*t.glh-1))
		t.on = pos{t.row, t.col} != t.anchor
	}
}

func (a *App) blur() {
	if a.focus != nil && true {
		a.focus = nil
	}
	if false {
		a.focus = nil
	}
}

// popup is an open dropdown list or menu. An item can open a submenu
// beside it (sub), on hover or click, keeping this one open.
type popup struct {
	x, y, w int32
	items   []string
	current int
	pick    func(i int)
	sub     func(i int) *popup // the submenu item i opens, or nil
	child   *popup             // the submenu open
	childOf int
	parentX int32               // a submenu's parent's left edge: it opens on that side when the right has no room
	bar     int                 // a menu bar menu's index + 1; 0 for any other popup
	off     map[int]bool        // items greyed out
	head    map[int]bool        // off rows that are group headings: small, muted, not greyed
	checked map[int]bool        // items with a check mark
	checkFn map[int]func() bool // live check state, over checked
	radio   map[int]bool        // checked items that show a dot instead
	dot     map[int]RGBA        // items with a coloured status dot
	keep    map[int]bool        // items that leave the menu open when chosen
	mark    string              // lower-case text to pick out in each row, or empty
	hints   []string            // hover text by row
	owner   *MenuBar            // the menu bar it belongs to, if any
	tab     Rect                // a menu bar menu's label, drawn joined to the popup
	drop    bool                // a drop-down under a control: capped in height, scrolls, may open above
	ctl     int32               // a drop-down's control's top edge, where it flips above
	first   int                 // a scrolling list's first shown item
	tgt     int                 // the item last made visible, + 2; 0 for none yet
	kb      int                 // the item the keyboard is on + 1; 0 for none
	lastM   [2]int32            // the mouse where it last chose an item
	wantSub bool                // the keyboard asks to open the submenu of item kb
	drawR   Rect                // where it was last drawn
	origin  [2]int32            // where the current pointer movement began: the last place it rested
	last    [2]int32            // the pointer when last seen
	moved   time.Time           // when the pointer last moved
	holdAt  time.Time           // when a row switch was first put off for a heading pointer
	mn      bool                // labels have "&" hotkey markers
	onKey   func(sc int32) bool // sees each key first; true when it used it
	pass    Rect                // a click here closes it, and the page gets the press too
	dismiss func()              // runs when a click outside closes it
	through bool                // that click goes on to what is under it
	leave   func()              // ends the typing a button press must not lose
	cal     *calendar           // a DatePicker's calendar, drawn and keyed in place of the list
}

// openPopup opens a dropdown list with its top left at x, y.
func (a *App) openPopup(x, y, w int32, items []string, current int, pick func(int)) {
	a.popup = &popup{x: x, y: y, w: w, items: items, current: current, pick: pick, childOf: -1}
}

// maxDropRows is the most rows a drop-down shows before it scrolls.
const maxDropRows = 10

// dropdown marks the open popup as a drop-down under a control whose top
// edge is ctl: it stays short, scrolls, and opens above when that has more room.
func (a *App) dropdown(ctl int32) {
	if p := a.popup; p != nil {
		p.drop, p.ctl = true, ctl
	}
}

// dropFit sizes drop-down p whose full height is h: at most maxDropRows,
// below the control or above it, whichever has more room. visible is the rows
// shown when the list scrolls, 0 when all fit.
func (a *App) dropFit(p *popup, h, ih, pad, edge int32) (nh, y int32, visible int) {
	gap := a.deco(2)
	below, above := a.win.h-edge-p.y, p.ctl-gap-edge
	need := min(h, ih*maxDropRows+2*pad)
	up := false
	if need > below && above > below {
		below, up = above, true
	}
	need = min(need, max(ih+2*pad, below))
	if need < h {
		visible = max(1, int((need-2*pad)/ih))
		need = ih*int32(visible) + 2*pad
	}
	y = p.y
	if up {
		y = p.ctl - gap - need
	}
	return need, y, visible
}

// follow keeps the keyboard's (or current) item in view when it changes and
// returns the first row to show; the wheel moves p.first without a change.
func (p *popup) follow(visible int) int {
	tgt := -1
	if p.kb > 0 {
		tgt = p.kb - 1
	} else if p.current >= 0 {
		tgt = p.current
	}
	if tgt+2 != p.tgt {
		p.tgt = tgt + 2
		if tgt >= 0 {
			if tgt < p.first {
				p.first = tgt
			} else if tgt >= p.first+visible {
				p.first = tgt - visible + 1
			}
		}
	}
	p.first = max(0, min(p.first, len(p.items)-visible))
	return p.first
}

// openMenu opens a context menu at x, y: items with no current one.
func (a *App) openMenu(x, y int32, items []string, pick func(int)) {
	a.popup = &popup{x: x, y: y, w: a.ux(a.metrics().PopupW), items: items, current: -1, pick: pick, childOf: -1}
}

// rightClick selects what's under the mouse, then opens its menu.
func (a *App) rightClick() {
	a.popup = nil
	a.menuAt = nil
	a.rightClicking = true
	a.click(false)
	a.rightClicking = false
	if a.menuAt != nil {
		a.menuAt()
	}
}

func (a *App) drawPopup() {
	if a.popup == nil {
		return
	}
	a.layer = layerPopup
	a.onClick(0, 0, a.win.w, a.win.h, func(double bool) { // outside closes
		p := a.popup
		a.popup = nil
		if p != nil && p.dismiss != nil {
			p.dismiss()
		}
		if p != nil && p.through {
			a.passing = true
			a.click(double)
			a.passing = false
		}
	})
	if a.popup.cal != nil {
		a.popup.cal.draw(a)
	} else {
		a.drawPopupLevel(a.popup)
	}
	a.layer = layerPage
}

// isChecked is whether item i shows a check or dot.
func (p *popup) isChecked(i int) bool {
	if f := p.checkFn[i]; f != nil {
		return f()
	}
	return p.checked[i]
}

// Aiming at a submenu, as in macOS and jQuery menu-aim: while the pointer is
// moving toward the open submenu (its path, carried on, meets the near edge), rows it crosses on the way don't take over. Stopping, or any other
// direction, switches at once; so does waiting past aimMax.
const (
	aimStop = 120 * time.Millisecond // not moving this long: it has chosen
	aimMax  = 800 * time.Millisecond // longest a row switch is put off
)

// aim reports whether the pointer is on its way to p's open submenu.
func (p *popup) aim(now time.Time) bool {
	c := p.child.drawR
	o, cur := p.origin, p.last
	if c.W == 0 || o == [2]int32{} || o == cur || now.Sub(p.moved) > aimStop {
		return false
	}
	// The near edge is the parent's own edge: the two overlap a little.
	ex, dir := p.drawR.X+p.drawR.W, int32(1)
	if c.X < p.drawR.X { // opened leftward
		ex, dir = p.drawR.X, -1
	}
	step := (cur[0] - o[0]) * dir
	if step <= 0 {
		return false // not closing in
	}
	if d := cur[1] - o[1]; step < 12 && d < 12 && -d < 12 {
		return true // only just started: too short to tell, and a stop switches soon
	}
	if (ex-cur[0])*dir <= 0 {
		return true // in the overlap, still going
	}
	// Where the path from its start, carried on, meets the near edge. A long
	// baseline keeps the pixel jitter of a real mouse from being multiplied.
	y := float64(cur[1]) + float64(cur[1]-o[1])*float64((ex-cur[0])*dir)/float64(step)
	slack := float64(c.H) / 6
	return y >= float64(c.Y)-slack && y <= float64(c.Y+c.H)+slack
}

// itemText draws a popup item's label, with its hotkey underlined in a menu.
func (a *App) itemText(p *popup, label string, x, y int32, c RGBA) {
	room := p.drawR.X + p.drawR.W - a.ux(a.metrics().MenuTail) - x
	fit := func(s string) string {
		if room > 0 {
			return a.ellipsize(s, room, 13, false)
		}
		return s
	}
	if !p.mn {
		a.markedText(fit(label), p.mark, x, y, c)
		return
	}
	text, at := fitMnemonic(label, fit)
	a.mnText(text, at, true, x, y, c)
}

// markedText draws s, with the first case-insensitive match of mark in the
// accent colour.
func (a *App) markedText(s, mark string, x, y int32, c RGBA) {
	lo := strings.ToLower(s)
	i := -1
	if mark != "" && len(lo) == len(s) { // folding that changes byte lengths would misplace the match
		i = strings.Index(lo, mark)
	}
	if i < 0 {
		a.text(s, x, y, 13, false, c)
		return
	}
	j := i + len(mark)
	a.text(s[:i], x, y, 13, false, c)
	x += a.textWidth(s[:i], 13, false)
	a.text(s[i:j], x, y, 13, false, a.theme.Accent)
	x += a.textWidth(s[i:j], 13, false)
	a.text(s[j:], x, y, 13, false, c)
}

// mnText draws text, underlining the byte at at (if >= 0) when under.
func (a *App) mnText(text string, at int, under bool, x, y int32, c RGBA) {
	a.text(text, x, y, 13, false, c)
	if under && at >= 0 {
		_, n := utf8.DecodeRuneInString(text[at:])
		ux := x + a.textWidth(text[:at], 13, false)
		a.underline(Rect{ux, y + a.lineHeight(13, false) - a.px(1), a.textWidth(text[at:at+n], 13, false), max(a.px(1), 1)}, y, c)
	}
}

// drawPopupLevel draws one popup, then its open submenu over it.
// noteMenuItem tells a screen reader about one row of a popup menu.
func (a *App) noteMenuItem(p *popup, label string, r Rect, focused, off bool, invoke func(), checked ...bool) {
	if p.mn {
		label, _, _ = mnemonic(label)
	}
	a.note(Node{Role: RoleMenuItem, Name: label, R: r, Focused: focused, Disabled: off, Checked: len(checked) > 0 && checked[0], Invoke: invoke})
}

func (a *App) drawPopupLevel(p *popup) {
	sep := 0
	for _, it := range p.items {
		if it == "-" {
			sep++
		}
	}
	mt := a.metrics()
	ih, sepH, pad := a.uy(mt.ItemH), a.uy(mt.SepH), a.uy(mt.PopupPad)
	w := p.w
	for _, it := range p.items {
		label, keys, _ := strings.Cut(it, "\t")
		if p.mn {
			label, _, _ = mnemonic(label)
		}
		w = max(w, a.textWidth(label, 13, false)+a.textWidth(keys, 12, false)+a.ux(mt.MenuExtra))
	}
	h := ih*int32(len(p.items)-sep) + int32(sep)*sepH + a.uy(2*mt.PopupPad)
	edge := a.either(8, 0)
	w = min(w, a.win.w-2*edge) // never wider than the window
	x, y := min(p.x, a.win.w-w-edge), p.y
	if p.parentX > 0 && p.x+w > a.win.w-edge {
		x = max(edge, p.parentX-w+a.deco(4)) // left of its parent, not over it
	}
	visible, first := 0, 0
	if p.drop {
		h, y, visible = a.dropFit(p, h, ih, pad, edge)
	} else if y+h > a.win.h {
		y = max(edge, a.win.h-h-edge)
	}
	scroll := visible > 0
	if scroll {
		first = p.follow(visible)
	}
	rad, b := a.deco(4), a.hair()
	a.dropShadow(x, y, w, h, rad)
	p.drawR = Rect{x, y, w, h}
	tabbed := p.tab.W > 0 && x == p.x
	a.round(x-b, y-b, w+2*b, h+2*b, rad, a.theme.Line)
	if tabbed { // the corner under the tab is square
		a.fill(x-b, y-b, rad, rad, a.theme.Line)
	}
	a.round(x, y, w, h, rad, a.theme.Popup)
	if tabbed { // open into the tab: no border between them
		a.fill(x, y, rad, rad, a.theme.Popup)
		a.fill(p.tab.X+b, y-b, p.tab.W-2*b, b, a.theme.Popup)
	}
	// The whole popup takes clicks, so one between items doesn't close it.
	a.onClick(x, y, w, h, func(bool) {})
	lh := a.lineHeight(13, false)
	iy := y + pad
	indent, tail := a.ux(mt.MenuIndent), a.ux(mt.MenuTail)
	for i := first; i < len(p.items); i++ {
		it := p.items[i]
		if scroll && iy+ih > y+h-pad {
			break
		}
		if it == "-" {
			a.separator(Rect{x + a.deco(10), iy + a.deco(4), w - a.deco(20), a.px(1)}, false, a.theme.Line)
			iy += sepH
			continue
		}
		if p.head[i] {
			a.text(a.ellipsize(it, w-2*indent, 12, false), x+indent, iy+(ih-a.lineHeight(12, false))/2, 12, false, a.theme.Muted)
			a.onClick(x, iy, w, ih, func(bool) {})
			iy += ih
			continue
		}
		if p.off[i] {
			label, keys, _ := strings.Cut(it, "\t")
			a.noteMenuItem(p, label, Rect{x, iy, w, ih}, false, true, nil)
			a.itemText(p, label, x+indent, iy+(ih-lh)/2, a.theme.Faint)
			if keys != "" {
				a.textRight(keys, x+w-tail, iy+(ih-lh)/2, 12, false, a.theme.Faint)
			}
			a.onClick(x, iy, w, ih, func(bool) {})
			iy += ih
			continue
		}
		hasSub := p.sub != nil && p.sub(i) != nil
		open := func() {
			if p.childOf != i {
				c := p.sub(i)
				c.x, c.y, c.childOf, c.parentX = x+w-a.deco(2), iy-pad, -1, x
				p.child, p.childOf = c, i
			}
		}
		if p.wantSub && p.kb == i+1 && hasSub {
			p.wantSub = false
			open()
			p.child.kb = p.child.step(0, 1)
		}
		hover := a.mx >= x && a.mx < x+w && a.my >= iy && a.my < iy+ih
		now := a.now()
		if cur := [2]int32{a.mx, a.my}; cur != p.last {
			if now.Sub(p.moved) > aimStop { // a fresh move starts from where it rested
				p.origin, p.holdAt = p.last, time.Time{}
			}
			p.last, p.moved = cur, now
		}
		if hover && p.child != nil {
			if p.childOf != i && a.cfg.Log != nil {
				a.logf("aim", "row=%d cur=%v origin=%v rest=%dms aim=%v held=%v", i, p.last, p.origin, now.Sub(p.moved).Milliseconds(), p.aim(now), !p.holdAt.IsZero())
			}
			c := p.child.drawR
			if a.mx >= c.X && a.mx < c.X+c.W && a.my >= c.Y && a.my < c.Y+c.H {
				hover = false // over the submenu, where it overlaps this one
			} else if p.childOf != i && p.aim(now) && (p.holdAt.IsZero() || now.Sub(p.holdAt) < aimMax) {
				if p.holdAt.IsZero() {
					p.holdAt = now
				}
				hover = false // on its way to the submenu: not choosing this row
			} else if p.childOf != i && !p.holdAt.IsZero() && now.Sub(p.moved) > aimStop {
				p.holdAt = time.Time{}
			}
		}
		if i < len(p.hints) && p.hints[i] != "" {
			r := Rect{x, iy, w, ih}
			if a.ax.on {
				a.ax.tips = append(a.ax.tips, a11yRegion{r, p.hints[i]})
			}
			if hover {
				a.tipNext = tipKey{r: r, s: p.hints[i], wait: tipDelay, popup: true}
			}
		}
		if hover && p.lastM != [2]int32{a.mx, a.my} {
			p.lastM, p.kb = [2]int32{a.mx, a.my}, i+1 // the mouse moved: it picks the item
		}
		{
			label, _, _ := strings.Cut(it, "\t")
			i := i
			var inv func()
			if hasSub {
				inv = open
			} else {
				inv = func() { a.choose(p, i) }
			}
			a.noteMenuItem(p, label, Rect{x, iy, w, ih}, p.kb == i+1, false, inv, p.isChecked(i))
		}
		if hover || p.kb == i+1 || (hasSub && p.childOf == i) {
			a.menuRow(x, iy, w, ih)
			if hasSub && p.childOf == i { // open: run the highlight into the submenu
				a.fill(x+w-a.deco(8), iy, a.deco(8)-b, ih, a.theme.Highlight)
			}
		}
		// Hovering an item opens its submenu, or closes another's.
		if hover {
			switch {
			case hasSub:
				open()
			case p.child != nil:
				p.child, p.childOf = nil, -1
			}
		}
		if i == p.current {
			a.text("•", x+a.either(10, 8), iy+(ih-lh)/2, 13, false, a.theme.Accent)
		}
		dotCol, hasDot := p.dot[i]
		if p.isChecked(i) {
			dotCol, hasDot = a.theme.Accent, p.radio[i]
			if c, ok := p.dot[i]; ok && hasDot {
				dotCol = c
			}
		}
		if hasDot {
			d := a.either(7, cellW) // a dot, a little larger than the bullet glyph
			a.glyph(glyphDot, Rect{x + a.either(14, 12) - d/2, iy + (ih-d)/2, d, d}, dotCol)
		} else if p.isChecked(i) {
			s := a.ux(mt.CheckSize)
			tick := a.theme.Accent
			if c, ok := p.dot[i]; ok { // a Dot on a checked item colours its tick
				tick = c
			}
			a.glyph(glyphCheck, Rect{x + a.deco(4), iy + (ih-s)/2, s, s}, tick)
		}
		label, keys, _ := strings.Cut(it, "\t")
		a.itemText(p, label, x+indent, iy+(ih-lh)/2, a.theme.Text)
		if keys != "" {
			a.textRight(keys, x+w-tail, iy+(ih-lh)/2, 12, false, a.theme.Faint)
		}
		if hasSub {
			a.glyph(glyphChevron, Rect{X: x + w - a.either(18, 0), Y: iy + ih/2}, a.theme.Muted)
			a.onClick(x, iy, w, ih, func(bool) { open() })
		} else {
			a.onClick(x, iy, w, ih, func(bool) {
				a.choose(p, i)
			})
		}
		iy += ih
	}
	if scroll {
		a.scrollbar(x+w-a.scrollW()-a.deco(3), y+pad, h-2*pad, first, visible, len(p.items))
	}
	if p.child != nil {
		a.drawPopupLevel(p.child)
		if b > 0 && p.child.drawR.X == x+w-a.deco(2) && p.childOf >= 0 { // opened to the right: the highlight runs through the child's border
			row := y + pad
			for i := 0; i < p.childOf; i++ {
				if p.items[i] == "-" {
					row += sepH
				} else {
					row += ih
				}
			}
			a.fill(p.child.drawR.X-b, row, b, ih, a.theme.Highlight)
		}
	}
}

// arrowRight strokes a small right-pointing chevron whose tip is at x, centred on cy.
func (a *App) arrowRight(x, cy int32, c RGBA) {
	n, t := max(a.px(4), 3), max(a.px(1.5), 1)
	for i := int32(0); i < n; i++ {
		d := n - 1 - i // distance from the tip
		a.fill(x-t-d, cy-d-t/2, t, t, c)
		a.fill(x-t-d, cy+d-t/2, t, t, c)
	}
}

// Selectable text: lines drawn in a region (a dialog's message, table or
// output) can be selected by dragging over them and copied (Ctrl+C, or a
// right click). A line drawn as one run of text (selTextLine) selects by
// character, double-click a word, triple-click the line; a line with
// no text of its own selects whole.
type textSel struct {
	region string
	from   selPos // where the drag started
	to     selPos // where it is now
	drag   bool
	active bool
	whole  bool // a table's rows: whole lines, whatever the columns
}

// selPos is a position in a region's text: a line and a rune offset in it.
type selPos struct{ line, col int }

func (p selPos) before(q selPos) bool {
	return p.line < q.line || p.line == q.line && p.col < q.col
}

// span is the selection in order, start first.
func (t textSel) span() (selPos, selPos) {
	if t.to.before(t.from) {
		return t.to, t.from
	}
	return t.from, t.to
}

// selHit is a selectable line drawn this frame.
type selHit struct {
	region     string
	idx        int
	x, y, w, h int32
	layer      int
	text       string // the text drawn; "" selects the line whole
	tx         int32  // where it starts
	face       faceKey
}

// Separators selAdd puts before a line when the selection is copied.
const (
	sepLine   = "\n" // a line of its own
	sepWrap   = ""   // the previous line, wrapped: one line when pasted
	sepColumn = "\t" // the previous line's next column (a label's value)
)

// selAdd appends s to region id's text, to be copied after sep, and
// returns its index: a region built as it is drawn, every line of it
// drawn each frame (scrolled-off ones too, unseen).
func (a *App) selAdd(id, s, sep string) int {
	a.selText[id] = append(a.selText[id], s)
	a.selSeps[id] = append(a.selSeps[id], sep)
	return len(a.selText[id]) - 1
}

// stext draws s like text and makes it selectable, as the next line of
// region id after sep.
func (a *App) stext(id, sep, s string, x, y int32, size float64, bold bool, c RGBA) int32 {
	return a.stextW(id, sep, s, x, y, 0, size, bold, c)
}

// stextW is stext whose selection starts anywhere in hitW from x (a
// column's width), not only on the text; 0 for the text's own width.
func (a *App) stextW(id, sep, s string, x, y, hitW int32, size float64, bold bool, c RGBA) int32 {
	idx := a.selAdd(id, s, sep)
	k := faceKey{px: a.fpx(size), bold: bold}
	w := a.textWidth(s, size, bold) + a.px(6)
	a.selTextLine(id, idx, x, y, max(w, hitW), a.lineHeight(size, bold)+a.px(4), s, x, k)
	return a.text(s, x, y, size, bold, c)
}

// smonoAt draws s as line idx of region id, selectable, in the monospaced face.
func (a *App) smonoAt(id string, idx int, s string, x, y int32, c RGBA) int32 {
	k := faceKey{px: a.fpx(12), mono: true}
	w := int32(font.MeasureString(a.rd.faceOf(k), s).Ceil())
	a.selTextLine(id, idx, x, y, w+a.px(6), a.lineHeight(12, false)+a.px(4), s, x, k)
	return a.monoText(s, x, y, c)
}

// selTextLine registers line idx of a region at its rectangle, drawn as
// s (the line, or its ellipsized start) from tx in face k, and draws the
// selected characters' background.
func (a *App) selTextLine(id string, idx int, x, y, w, h int32, s string, tx int32, k faceKey) {
	// Only where it can be seen: a line scrolled out of a clipped area
	// (under a dialog's header) mustn't take a click meant for what is
	// drawn there.
	hx, hy, hw, hh := x, y, w, h
	if n := len(a.clips); n > 0 {
		c := a.clips[n-1]
		x0, y0 := max(hx, c.X), max(hy, c.Y)
		x1, y1 := min(hx+hw, c.X+c.W), min(hy+hh, c.Y+c.H)
		hx, hy, hw, hh = x0, y0, max(0, x1-x0), max(0, y1-y0)
	}
	if hw > 0 && hh > 0 {
		a.selHits = append(a.selHits, selHit{id, idx, hx, hy, hw, hh, a.layer, s, tx, k})
	}
	t := a.tsel
	if !t.active || t.region != id {
		return
	}
	from, to := t.span()
	if from == to || idx < from.line || idx > to.line {
		return
	}
	c0, c1 := 0, a.lineLen(id, idx)
	if idx == from.line {
		c0 = from.col
	}
	if idx == to.line {
		c1 = to.col
	}
	x0, x1 := tx+a.colX(s, c0, k), tx+a.colX(s, c1, k)
	if idx < to.line {
		x1 += a.px(5) // the line break
	}
	if x1 > x0 {
		a.fill(x0, y, x1-x0, h, a.theme.Selection)
	}
}

// colX is where column col of s, drawn in face k, starts; past an
// ellipsis, the end.
func (a *App) colX(s string, col int, k faceKey) int32 {
	r := []rune(s)
	if strings.HasSuffix(s, "…") && col >= len(r)-1 {
		col = len(r)
	}
	return int32(font.MeasureString(a.rd.faceOf(k), string(r[:min(col, len(r))])).Round())
}

// colAt is the column of the hit's line nearest the mouse.
func (a *App) colAt(h *selHit) int {
	if h.text == "" {
		return 0
	}
	r := []rune(h.text)
	best, bestD := 0, int32(1<<30)
	for i := 0; i <= len(r); i++ {
		d := a.mx - h.tx - int32(font.MeasureString(a.rd.faceOf(h.face), string(r[:i])).Round())
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	if strings.HasSuffix(h.text, "…") && best >= len(r)-1 && h.text != a.selText[h.region][h.idx] {
		return a.lineLen(h.region, h.idx) // the ellipsis stands for the rest
	}
	return best
}

// copyText puts text on the clipboard.
func (a *App) copyText(text string) {
	if text == "" {
		return
	}
	clipboard(text)
	a.say("Copied", false)
}

// selMenu is a right click's menu over selectable text. Where the app has a
// ContextMenu there, it opens that, with Copy if text is selected;
// otherwise copy the selection (or the line under the mouse), or the
// region's whole text.
func (a *App) selMenu(h *selHit) {
	from, to := a.tsel.span()
	selected := a.tsel.active && a.tsel.region == h.region && (from != to || a.tsel.whole)
	a.popup, a.menuAt = nil, nil
	a.rightClicking = true
	a.click(false)
	a.rightClicking = false
	if a.menuAt != nil {
		if selected {
			text := a.selected_()
			a.menuMore = []MenuItem{{Label: lang.Copy, Shortcut: "Ctrl+C", Do: func() { a.copyText(text) }}}
		}
		a.menuAt()
		a.menuMore = nil
	}
	if a.popup != nil {
		return
	}
	if !selected {
		a.tsel = textSel{region: h.region, from: selPos{h.idx, 0}, to: selPos{h.idx, a.lineLen(h.region, h.idx)}, active: true, whole: h.text == ""}
	}
	// Taken as the menu opens: the click choosing Copy mustn't be able
	// to change what it copies.
	sel, all := a.selected_(), a.regionText(h.region)
	a.openMenu(a.mx, a.my, []string{lang.Copy + "\tCtrl+C", lang.CopyAll}, func(i int) {
		if i == 0 {
			a.copyText(sel)
		} else {
			a.copyText(all)
		}
	})
}

// checkbox draws a checkbox at x, y (a row's control: the row's label says
// what it is), with label beside it if given, both toggling it; returns
// its width. A nil fn greys it.
func (a *App) checkbox(x, y int32, on bool, label string, fn func()) int32 {
	s := a.ux(a.metrics().CheckSize)
	by := y + (a.uy(a.metrics().ControlH)-s)/2
	gap := a.ux(a.metrics().LabelPad)
	w := s
	if label != "" {
		w += gap + a.textWidth(label, 13, false)
	}
	hover := fn != nil && a.hovered(x, y, w, a.uy(a.metrics().ControlH))
	border, fill := a.controlLine(), a.theme.Field
	switch {
	case fn == nil:
		border = a.theme.Disabled
	case on:
		border, fill = a.theme.Accent, a.theme.Accent
		if hover {
			border, fill = a.theme.Text, a.theme.Accent
		}
	case hover:
		border = a.theme.Muted
	}
	focus := fn != nil && a.stop(chkKey(label), Rect{X: x, Y: y, W: w, H: a.uy(a.metrics().ControlH)}, fn, nil)
	a.note(Node{Role: RoleCheckBox, Name: label, R: Rect{X: x, Y: y, W: w, H: a.uy(a.metrics().ControlH)}, Focused: focus, Checked: on, Disabled: fn == nil, Invoke: fn})
	box := Rect{x, by, s, s}
	if a.rd.cell { // the box is one row, on the row of the control
		box = Rect{x, y, s, a.uy(a.metrics().ControlH)}
	}
	mark := a.theme.Text
	if fn == nil {
		mark = a.theme.Faint
	}
	a.checkBox(box, on, border, fill, mark, focus)
	if label != "" {
		c := a.theme.Text
		if fn == nil {
			c = a.theme.Faint
		}
		lh := a.lineHeight(13, false)
		a.text(label, x+s+gap, y+(a.uy(a.metrics().ControlH)-lh)/2, 13, false, c)
	}
	if fn != nil {
		a.clipHit(x, y, w, a.uy(a.metrics().ControlH), func(bool) { fn() })
	}
	return w
}

// dropShadow draws the soft shadow under a popup-like box: Theme.Shadow (black
// at 8% when unset) stacked in three growing layers, a little below. A
// terminal has none.
func (a *App) dropShadow(x, y, w, h, rad int32) {
	if a.rd.cell {
		return
	}
	sh := a.theme.Shadow
	if sh.A == 0 {
		sh = RGBA{0, 0, 0, 20}
	}
	for k := int32(1); k <= 3; k++ {
		s := a.px(float64(k))
		a.round(x-s, y-s+a.px(2), w+2*s, h+2*s, rad+s, sh)
	}
}

// settling wraps a button's action so that text still being typed in an open
// list (a MultiCombo's) is committed first: Values is complete when fn runs.
func (a *App) settling(fn func()) func() {
	if fn == nil {
		return nil
	}
	return func() {
		if p := a.popup; p != nil && p.leave != nil {
			a.popup = nil
			p.leave()
		}
		fn()
	}
}

// menuRow is the highlight under a menu item the pointer or keys are on.
func (a *App) menuRow(x, y, w, h int32) {
	a.highlight(x+a.deco(4), y, w-a.deco(8), h, a.deco(3), a.theme.Highlight)
}
