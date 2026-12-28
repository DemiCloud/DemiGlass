package ui

// The backend seam: everything the toolkit needs from the platform goes
// through the two interfaces below, and only a backend file may import a
// windowing or graphics library. A driver owns the window, input and OS
// services; a painter draws one frame. A new platform implements the same
// methods.

import (
	"image"
	"image/color"
	"time"
)

// backend is one value that is both the window and its painter.
type backend interface {
	driver
	painter
}

// Kinds of Event only the backend and the loop see; they continue EventKind.
const (
	eventQuit         EventKind = iota + 100 // the window was closed
	eventResize                              // the window's size changed
	eventOther                               // anything else: just redraw
	eventSettings                            // the OS settings changed (light or dark mode)
	eventDragOver                            // a drag from another application hovers at X, Y, carrying drop
	eventDragLeave                           // they left, or the drag was cancelled
	eventPastePaths                          // a terminal paste of existing file paths: Files, and Text as pasted, at X, Y
	eventCloseRequest                        // the user asked to close the window: Config.OnCloseRequest may refuse
)

// reachable reports whether a window w wide placed at p keeps a piece of its
// top edge, where the title bar is, on one of screens: a saved position from
// another monitor layout would otherwise leave the window out of reach.
func reachable(p Point, w int32, screens []Rect) bool {
	grab := Rect{p.X + w/2 - min(w, 64)/2, p.Y, min(w, 64), 32}
	for _, s := range screens {
		x0, y0 := max(grab.X, s.X), max(grab.Y, s.Y)
		x1, y1 := min(grab.X+grab.W, s.X+s.W), min(grab.Y+grab.H, s.Y+s.H)
		if x1-x0 >= min(grab.W, 32) && y1-y0 >= 16 {
			return true
		}
	}
	return false
}

// windowOpts is what driver.open creates the window from.
type windowOpts struct {
	title      string
	appID      string // Wayland application id; empty for the executable's name
	size       Size   // logical pixels; the driver applies the display's DPI
	minSize    Size   // logical pixels
	borderless bool
	capH       int32 // logical pixels the app draws a title bar in, if the window has none of its own
	maximized  bool
	pos        *Point                     // screen pixels of the window's top-left; nil lets the OS place it
	icon       image.Image                // nil for none
	hitTest    func(x, y int32) HitRegion // Hit* for a point in window coordinates; nil for none
	dark       bool                       // the theme is dark: a native title bar may follow
	// frame lays out and draws one frame now. A driver whose OS runs its own
	// loop during a resize may call it from there; nil for none.
	frame func()
	// session names a Wayland session to restore; onSession gets the id of
	// the session in use, to save for next time. Both may be empty.
	session   string
	onSession func(id string)
	// a11y connects the window to assistive technology; nil for none.
	a11y *a11yBridge
}

// driver is the window, its input and the OS services. Everything runs on
// the thread that called open, except wake, which any goroutine may call.
type driver interface {
	// open creates the window, hidden, and the painter's surface.
	open(o windowOpts) error
	// close destroys them; it is safe after a failed open.
	close()
	// size is the window's size in window units and in device pixels, and
	// the display's DPI over 96 (1 where the OS does not report it).
	size() (winW, winH, pixW, pixH int32, dpi float64)
	// wait handles the next event, waiting up to timeout, then every other
	// event already queued. Pointer events carry window coordinates.
	wait(timeout time.Duration, handle func(Event))
	// wake makes wait return; a no-op before open.
	wake()
	// startTextInput makes the window send EventText.
	startTextInput()
	// setIME says whether a text widget has the caret and, if so, where
	// (window pixels), so the input method can place its candidate list and
	// be off while nothing takes text.
	setIME(on bool, caret Rect)
	setTitle(s string)
	// show shows the window.
	show()
	// raise restores the window if minimized, and brings it to the front.
	raise()
	maximize()
	restore()
	minimize()
	maximized() bool
	// position is the window's top-left on the screen in pixels; ok is false
	// where the platform has no such thing (Wayland, a terminal).
	position() (p Point, ok bool)
	// windowHandle is the native handle (an HWND on Windows), or 0.
	windowHandle() uintptr
	// presentRGBA shows a w x h frame of straight R, G, B, A bytes, rows
	// stride bytes apart (the soft painter's frame).
	presentRGBA(buf []byte, w, h, stride int)
	clipboard() string
	setClipboard(s string)
	// setCursor sets the pointer's shape over the window's client area.
	setCursor(c Cursor)
	// setCursorVisible hides or shows the pointer over the window, apart from
	// a captured mouse: the pointer is hidden if either asks.
	setCursorVisible(visible bool)
}

// windowExtras are optional driver methods; a backend without them (a
// terminal) leaves the window alone.
type windowExtras interface {
	setFullscreen(on bool)
	fullscreen() bool
	// center puts the window in the middle of the screen it is on.
	center()
	setIcon(img image.Image)
}

// dropEffector is an optional driver method: it tells the source of a drag
// from another application what a drop at the pointer would do, for its cursor.
type dropEffector interface{ setDropEffect(DropEffect) }

// dragOuter is an optional driver method: it hands a drag that left the window
// to the operating system, which carries d (its Files or Text) to whatever is
// under the pointer. It reports whether the OS took the drag over; the button
// is held when it is called.
type dragOuter interface{ dragOut(d DragData) bool }

// Cursor is the pointer's shape over the window.
type Cursor uint8

const (
	CursorArrow   Cursor = iota
	CursorResizeH        // left-right arrows: over a column edge
	CursorResizeV        // up-down arrows: over a horizontal divider
	CursorHand           // a pointing hand: over a link
)

// imageID names an image owned by the painter; 0 is none.
type imageID uintptr

// painter draws a frame in device pixels. Colours are not premultiplied.
type painter interface {
	// clear fills the whole frame with c, ignoring its alpha.
	clear(c color.NRGBA)
	// fillRect fills r, blending c over what is there.
	fillRect(r Rect, c color.NRGBA)
	// setClip limits drawing to r until noClip or the next setClip.
	setClip(r Rect)
	noClip()
	// newImage makes a w x h image, or returns 0.
	newImage(w, h int32) imageID
	// update sets the image's pixels from pix, NRGBA rows stride bytes apart.
	update(img imageID, pix []byte, stride int)
	// draw blends the part src (nil: all) of img into dst, scaled, its
	// colour multiplied by mod's RGB and its alpha by mod's A. smooth
	// scales linearly, else nearest-neighbour.
	draw(img imageID, src *Rect, dst Rect, mod color.NRGBA, smooth bool)
	// free releases the image.
	free(img imageID)
	// present shows the finished frame.
	present()
}
