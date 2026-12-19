// Package ui is the seed of DemiGlass's widget toolkit (UNSTABLE, see README).
// Ported from doszer internal/gui via AproPoEs; the exported API is not designed yet (docs/DESIGN.md).
package ui

import (
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

type page int

// App is the window and its UI state. Create one with New.
type App struct {
	cfg                   Config
	theme                 Theme
	fontRegular, fontBold *opentype.Font // Settings.Font and FontBold; nil is the built-in
	cell                  bool           // a character grid: metrics are in cells
	square                bool           // Settings.Rounded is false: corners are square
	skew                  time.Duration  // Sim.Advance: time added to now()

	follow            bool // FollowSystem is on
	sysDark, sysLight Theme
	pages             []pageEntry
	postMu            sync.Mutex
	posts             []func()

	grp     *group      // the windows opened by one Run; nil before it
	closed  atomic.Bool // the loop has ended; Post drops
	ctrlDn  bool        // ctrlHeld and shiftHeld as this window left them
	shiftDn bool

	drv   driver // nil until Run opens the window
	pnt   painter
	w, h  int32
	ratio float64
	scale float64
	frame int
	dirty bool

	cursor, curSet Cursor // the shape the page asked for this frame, and the one applied
	quit           bool

	faces map[faceKey]font.Face
	texts map[textKey]*texture
	icons map[string]*texture

	customTitle bool
	title       struct{}
	tip         string
	tipState
	checkTex *texture
	circle   *texture
	small    map[int32]*texture // exact-size circles by radius

	page           page
	layer          int
	hits           []hit
	clips          []Rect
	focus          *Field
	focusArea      *TextArea
	stops          []tabStop   // the controls Tab visits, in draw order
	focusKey       any         // key of the keyboard-focused stop, nil none
	stopN          map[any]int // how often each stop key was used this frame
	areaUnderMouse *TextArea
	menuAt         func()
	rightClicking  bool
	mx, my         int32

	tsel     textSel
	dragFld  *Field // the field a mouse selection is in
	dragArea *TextArea
	dragBar  *TextArea // the area whose scrollbar is being dragged
	selHits  []selHit
	selText  map[string][]string
	selSeps  map[string][]string

	rec  bool   // record drawn text in seen (Sim)
	seen []Seen // text drawn this frame, in order

	popup  *popup
	modals []modalEntry
	status string

	message string
	msgErr  bool
	msgAt   time.Time

	toasts []toast // Toast notifications still showing, oldest first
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
	tw := a.textWidth(a.tip, 12, false) + a.px(16)
	th := a.lineHeight(12, false) + a.px(10)
	x := max(min(a.mx+a.px(12), a.w-tw-a.px(4)), a.px(2))
	y := a.my + a.px(18)
	if y+th > a.h {
		y = a.my - th - a.px(6)
	}
	a.round(x-a.px(1), y-a.px(1), tw+a.px(2), th+a.px(2), a.px(5), a.theme.Line)
	a.round(x, y, tw, th, a.px(5), a.theme.Popup)
	a.text(a.tip, x+a.px(8), y+a.px(5), 12, false, a.theme.Text)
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
