// Package ui is DemiGlass's widget toolkit: pure Go, one widget tree for Windows, Linux (Wayland and X11), macOS and the terminal.
// Pre-1.0: the API is still being settled (see .wiki/Design.md).
package ui

import (
	"strconv"
	"sync/atomic"
	"time"
)

type page int

// frameState is what one frame's drawing walks through: the page being drawn
// and the layer and clip stack.
type frameState struct {
	page  page
	layer int
	clips []Rect
}

// App is the window and its UI state. Create one with New.
type App struct {
	cfg Config
	themeState
	skew    time.Duration // Sim.Advance: time added to now()
	capture *[]capText    // while a Dialog draws: the text it draws

	pages []pageEntry
	posts postQueue
	uiG   atomic.Uint64 // the UI goroutine, while checkThread is on

	windowState
	win windowManager
	csd csdState // the toolkit-drawn title bar of a framed window

	rd renderer

	tip string
	tipState

	frameState
	focusState
	ime inputMethod
	pointerState
	drag dragState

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
	// A long tip wraps at a maximum width, and "\n" breaks a line.
	padX := a.either(16, 2*cellW)
	maxW := min(a.ux(a.metrics().TipW), a.win.w-padX)
	lines := a.wrapAny(a.tip, maxW, 12)
	var textW int32
	for _, l := range lines {
		textW = max(textW, a.textWidth(l, 12, false))
	}
	lh := a.lineHeight(12, false)
	tw := textW + padX
	th := lh*int32(len(lines)) + a.either(10, 0)
	x := max(min(a.mx+a.either(12, cellW), a.win.w-tw-a.either(4, 0)), a.either(2, 0))
	y := a.my + a.either(18, cellH)
	if y+th > a.win.h {
		y = max(a.my-th-a.either(6, 0), 0)
	}
	a.round(x-a.deco(1), y-a.deco(1), tw+a.deco(2), th+a.deco(2), a.deco(5), a.theme.Line)
	a.round(x, y, tw, th, a.deco(5), a.theme.Popup)
	for i, l := range lines {
		a.text(l, x+a.either(8, cellW), y+a.either(5, 0)+int32(i)*lh, 12, false, a.theme.Text)
	}
	a.tip = ""
}

// tabStop is a control the keyboard can reach: fn runs on Enter or Space
// (buttons, checkboxes), fld is set for a Field.
type tabStop struct {
	r    Rect
	fn   func()
	fld  *Field
	area *TextArea
	menu func() // opens the menu of a context area's stop
	key  any    // identity that survives a redraw
}

// now is the time the UI sees; Sim.Advance moves it forward.
func (a *App) now() time.Time { return time.Now().Add(a.skew) }
