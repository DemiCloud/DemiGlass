// Package ui is the seed of DemiGlass's widget toolkit (UNSTABLE, see README).
// Ported from doszer internal/gui via AproPoEs; the exported API is not designed yet (docs/DESIGN.md).
package ui

import (
	"strconv"
	"time"

	"golang.org/x/image/font/opentype"
)

type page int

// frameState is what one frame's drawing walks through: the page being drawn,
// the layer and clip stack, and (for Sim) the text drawn so far.
type frameState struct {
	page  page
	layer int
	clips []Rect
	rec   bool   // record drawn text in seen (Sim)
	seen  []Seen // text drawn this frame, in order
}

// styleState holds the font and cell rendering settings.
type styleState struct {
	fontRegular, fontBold *opentype.Font // Settings.Font and FontBold; nil is the built-in
	cell                  bool           // a character grid: metrics are in cells
	square                bool           // Settings.Rounded is false: corners are square
}

// App is the window and its UI state. Create one with New.
type App struct {
	cfg Config
	themeState
	styleState
	skew time.Duration // Sim.Advance: time added to now()

	pages []pageEntry
	posts postQueue

	windowState
	win windowManager

	renderCache

	customTitle bool
	title       struct{}
	tip         string
	tipState

	frameState
	focusState
	imeState
	pointerState

	selectState

	overlayState
	noticeState

	ax a11yState
}

func (a *App) say(msg string, isErr bool) {
	a.message, a.msgErr, a.msgAt, a.dirty = msg, isErr, a.now(), true
}

func itoa(n int) string { return strconv.Itoa(n) }

// drawTooltip draws the tooltip set under the mouse this frame (from doszer).
func (a *App) drawTooltip() {
	a.resolveTip()
	if a.tip == "" {
		return
	}
	tw := a.textWidth(a.tip, 12, false) + a.either(16, 2*cellW)
	th := a.lineHeight(12, false) + a.either(10, 0)
	x := max(min(a.mx+a.either(12, cellW), a.win.w-tw-a.either(4, 0)), a.either(2, 0))
	y := a.my + a.either(18, cellH)
	if y+th > a.win.h {
		y = a.my - th - a.either(6, 0)
	}
	a.round(x-a.deco(1), y-a.deco(1), tw+a.deco(2), th+a.deco(2), a.deco(5), a.theme.Line)
	a.round(x, y, tw, th, a.deco(5), a.theme.Popup)
	a.text(a.tip, x+a.either(8, cellW), y+a.either(5, 0), 12, false, a.theme.Text)
	a.tip = ""
}

// tabStop is a control the keyboard can reach: fn runs on Enter or Space
// (buttons, checkboxes), fld is set for a Field.
type tabStop struct {
	r   Rect
	fn  func()
	fld *Field
	key any // identity that survives a redraw
}

// now is the time the UI sees; Sim.Advance moves it forward.
func (a *App) now() time.Time { return time.Now().Add(a.skew) }
