// Package ui is the seed of DemiGlass's widget toolkit (UNSTABLE, see README).
// Ported from doszer internal/gui via AproPoEs; the exported API is not designed yet (docs/DESIGN.md).
package ui

import (
	"strconv"
	"time"

	"github.com/DemiCloud/DemiGlass/sdl"

	"golang.org/x/image/font"
)

type page int

type app struct {
	win, ren uintptr
	w, h     int32
	ratio    float64
	scale    float64
	frame    int
	dirty    bool
	quit     bool

	faces map[faceKey]font.Face
	texts map[textKey]*texture
	icons map[string]*texture

	customTitle bool
	title       struct{}
	tip         string
	checkTex    *texture
	circle      *texture

	page           page
	layer          int
	hits           []hit
	clips          []sdl.Rect
	focus          *field
	focusArea      *textArea
	areaUnderMouse *textArea
	menuAt         func()
	rightClicking  bool
	mx, my         int32

	tsel    textSel
	selHits []selHit
	selText map[string][]string
	selSeps map[string][]string

	popup *popup
	modal bool

	message string
	msgErr  bool
	msgAt   time.Time
}

func (a *app) say(msg string, isErr bool) {
	a.message, a.msgErr, a.msgAt, a.dirty = msg, isErr, time.Now(), true
}

func itoa(n int) string { return strconv.Itoa(n) }

// drawTooltip draws the tooltip set under the mouse this frame (from doszer).
func (a *app) drawTooltip() {
	if a.tip == "" {
		return
	}
	tw := a.textWidth(a.tip, 12, false) + a.px(16)
	th := a.lineHeight(12, false) + a.px(10)
	x := min(a.mx+a.px(12), a.w-tw-a.px(4))
	y := a.my + a.px(18)
	if y+th > a.h {
		y = a.my - th - a.px(6)
	}
	a.round(x-a.px(1), y-a.px(1), tw+a.px(2), th+a.px(2), a.px(5), colLine)
	a.round(x, y, tw, th, a.px(5), colPopup)
	a.text(a.tip, x+a.px(8), y+a.px(5), 12, false, colText)
	a.tip = ""
}
