package ui

import (
	"image"
	"sort"
	"strings"
	"time"

	"golang.org/x/image/font"
)

// The App side of the unexported state and service types (window manager,
// renderer, input method, selection): the forwards and the few methods that
// need both an App and one of them. boundary_test.go keeps the type files
// themselves free of *App.

// rescale takes the window's new scale into the renderer, which drops what
// it cached at the old one.
func (a *App) rescale() {
	a.rd.scale = a.win.scale
	a.rd.clearCaches()
}

// osTextScale is the OS text size factor while following the OS, else 0.
func (a *App) osTextScale() float64 {
	if a.follow {
		return a.textScale
	}
	return 0
}

// The drawing primitives, forwarded to the renderer.
func (a *App) textWidth(s string, size float64, bold bool) int32 {
	return a.rd.textWidth(s, size, bold)
}

func (a *App) lineHeight(size float64, bold bool) int32 { return a.rd.lineHeight(size, bold) }

func (a *App) fill(x, y, w, h int32, c RGBA) { a.rd.fill(x, y, w, h, c) }

func (a *App) round(x, y, w, h, r int32, c RGBA) { a.rd.round(x, y, w, h, r, c) }

func (a *App) outline(x, y, w, h, r, t int32, c, inside RGBA) {
	a.rd.outline(x, y, w, h, r, t, c, inside)
}

func (a *App) ellipsize(s string, width int32, size float64, bold bool) string {
	return a.rd.ellipsize(s, width, size, bold)
}

func (a *App) wrap(s string, width int32, size float64) []string { return a.rd.wrap(s, width, size) }

func (a *App) wrapAny(s string, width int32, size float64) []string {
	return a.rd.wrapAny(s, width, size)
}

func (a *App) image(t *texture, x, y, size int32) { a.rd.image(t, x, y, size) }

func (a *App) px(n float64) int32 { return a.rd.px(n) }

func (a *App) fpx(n float64) int { return a.rd.fpx(n) }

func (a *App) monoWidth() int32 { return a.rd.monoWidth() }

func (a *App) monoText(s string, x, y int32, c RGBA) int32 {
	return a.rd.monoText(s, x, y, c)
}

func (a *App) upload(img *image.NRGBA, linear bool) *texture { return a.rd.upload(img, linear) }

func (a *App) face(px int, bold bool) font.Face { return a.rd.face(px, bold) }

func (a *App) evict() { a.rd.evict() }

func (a *App) clearCaches() { a.rd.clearCaches() }

// setPreedit makes s, with the cursor at byte offset cur, the pending text.
func (a *App) setPreedit(s string, cur int) {
	if a.ime.setPreedit(s, cur) {
		a.dirty = true
	}
}

// imeAt records that a text widget has the caret, spanning r.
func (a *App) imeAt(r Rect) { a.ime.at(r) }

// imeMark underlines the pending text spanning r and returns r, at least as
// wide as a caret, for imeAt.
func (a *App) imeMark(r Rect, c RGBA) Rect {
	a.fill(r.X, r.Y+r.H-a.hair(), r.W, a.hair(), c)
	r.W = max(r.W, a.hair())
	return r
}

// composing reports whether an input method has pending text.
func (a *App) composing() bool { return a.ime.composing() }

// syncIME tells the driver where the caret is, once per change.
func (a *App) syncIME() { a.ime.sync(a.win.drv) }

// selAt is the selectable line under the mouse on the top layer, if any.
func (a *App) selAt() *selHit { return a.selectState.selAt(a.mx, a.my, a.top()) }

// selStart starts a selection at the hit under the mouse.
func (a *App) selStart(h *selHit, clicks uint8) { a.selectState.selStart(h, clicks, a.colAt) }

// selDrag extends a drag to the mouse.
func (a *App) selDrag() { a.selectState.selDrag(a.mx, a.my, a.top(), a.colAt) }

// text is renderer.text, also noting the text for accessibility.
func (a *App) text(s string, x, y int32, size float64, bold bool, c RGBA) int32 {
	w := a.rd.text(s, x, y, size, bold, c)
	if s != "" && a.capture != nil {
		*a.capture = append(*a.capture, capText{x, y, s})
	}
	if s != "" && a.ax.on {
		a.note(Node{Role: RoleText, Name: s, R: Rect{X: x, Y: y, W: w, H: a.rd.lineHeight(size, bold)}})
	}
	return w
}

// capText is a piece of drawn text, kept while a Dialog draws so that Ctrl+C
// can copy the whole dialog as text.
type capText struct {
	x, y int32
	s    string
}

// capString joins pieces into lines, top to bottom, those on one row
// separated by a tab (the buttons of a dialog), as a Win32 message box does.
func capString(p []capText) string {
	sort.SliceStable(p, func(i, j int) bool {
		if d := p[i].y - p[j].y; d > 3 || d < -3 {
			return p[i].y < p[j].y
		}
		return p[i].x < p[j].x
	})
	var sb strings.Builder
	for i, t := range p {
		switch {
		case i == 0:
		case t.y-p[i-1].y > 3 || p[i-1].y-t.y > 3:
			sb.WriteByte('\n')
		default:
			sb.WriteByte('\t')
		}
		sb.WriteString(t.s)
	}
	return sb.String()
}

// textRight draws s ending at x.
func (a *App) textRight(s string, x, y int32, size float64, bold bool, c RGBA) {
	a.text(s, x-a.rd.textWidth(s, size, bold), y, size, bold, c)
}

// scrollbar draws a thin bar for lines first..first+visible of total at
// x, y, h tall, when they don't all fit.
func (a *App) scrollbar(x, y, h int32, first, visible, total int) {
	if total <= visible || total == 0 {
		return
	}
	w := a.scrollW()
	th := max(a.thumbMinV(), h*int32(visible)/int32(total))
	ty := y + (h-th)*int32(first)/int32(max(1, total-visible))
	a.scrollbarTrack(Rect{x, y, w, h}, true, Rect{x, ty, w, th})
}

// checkMark is a white anti-aliased check mark, the size of a checkbox,
// drawn once per scale.
func (a *App) checkMark() *texture {
	return a.rd.checkMark(int(a.ux(a.metrics().CheckSize)))
}

// note records a node for the accessibility tree when a screen reader listens.
func (a *App) note(n Node) { a.ax.note(n) }

func (a *App) a11yBegin()               { a.ax.begin() }
func (a *App) a11yEnd()                 { a.ax.end(&a.focusState) }
func (a *App) a11yNodes() ([]Node, int) { return a.ax.snapshot() }

// a11yEnable turns recording on; the next frame fills the tree.
func (a *App) a11yEnable() {
	if a.ax.enable() {
		a.dirty = true
	}
}

// flash starts the pressed look of the keyboard-focused button and draws a
// frame when it is over.
func (a *App) flash() {
	a.flashEnd = time.Now().Add(flashFor)
	time.AfterFunc(flashFor+10*time.Millisecond, a.Invalidate)
}

// Focused returns the *Field or *TextArea that holds the caret, or nil if
// neither does. A Combo or button can hold the keyboard focus too: ask about
// one with Canvas.Focused. Call it on the UI goroutine.
func (a *App) Focused() Focusable {
	a.assertUI("Focused")
	switch {
	case a.focus != nil:
		return a.focus
	case a.focusArea != nil:
		return a.focusArea
	}
	return nil
}

// PopupOpen reports whether a menu, drop-down list or calendar popup is open.
func (a *App) PopupOpen() bool { return a.popup != nil }

// ClosePopup closes the open popup, with any submenu, as Esc would, but
// without calling its dismiss callback. Call it on the UI goroutine.
func (a *App) ClosePopup() {
	a.assertUI("ClosePopup")
	if a.popup != nil {
		a.popup, a.dirty = nil, true
	}
}

// OpenSubmenu opens the submenu of item i in the innermost open menu, as the
// keyboard's Right arrow would, on the next frame. It reports false when no
// menu is open or it has no submenus. Call it on the UI goroutine.
func (a *App) OpenSubmenu(i int) bool {
	a.assertUI("OpenSubmenu")
	p := a.popup
	for p != nil && p.child != nil {
		p = p.child
	}
	if p == nil || p.sub == nil || i < 0 || i >= len(p.items) {
		return false
	}
	p.kb, p.wantSub = i+1, true
	a.dirty = true
	return true
}
