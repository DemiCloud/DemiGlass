//go:build darwin

package ui

// The Cocoa backend: AppKit through the Objective-C runtime, loaded at run
// time by purego (no cgo). It is a driver under the software painter. See
// COCOA_DESIGN.md. It can't be tested on the Linux dev machine, only
// cross-compiled there.
//
// Cmd is reported as Event.Ctrl, so every Ctrl+key shortcut is Cmd+key here.
// The physical Control key is not reported.

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"runtime"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func init() { runtime.LockOSThread() } // AppKit wants the main thread

type (
	cgPoint struct{ X, Y float64 }
	cgSize  struct{ W, H float64 }
	cgRect  struct{ X, Y, W, H float64 }
)

// NSEvent types, modifier flags and window style bits.
const (
	nsLeftMouseDown   = 1
	nsLeftMouseUp     = 2
	nsRightMouseDown  = 3
	nsRightMouseUp    = 4
	nsMouseMoved      = 5
	nsLeftDragged     = 6
	nsRightDragged    = 7
	nsKeyDown         = 10
	nsKeyUp           = 11
	nsFlagsChanged    = 12
	nsScrollWheel     = 22
	nsOtherMouseDown  = 25
	nsOtherMouseUp    = 26
	nsOtherDragged    = 27
	nsApplicationDef  = 15
	nsAlphaShiftMask  = 1 << 16
	nsShiftMask       = 1 << 17
	nsControlMask     = 1 << 18
	nsOptionMask      = 1 << 19
	nsCommandMask     = 1 << 20
	nsStyleTitled     = 1
	nsStyleClosable   = 2
	nsStyleMiniaturiz = 4
	nsStyleResizable  = 8
)

// cocoa is the driver: newSoftBackend wraps it.
type cocoa struct {
	app, win, view, pool objc.ID
	opts                 windowOpts
	sels                 map[string]objc.SEL
	flags                uint // modifier flags as the last event left them
	hidCur               bool // NSCursor hide is outstanding (SetCursorVisible)
	cs                   uintptr
	cgCreate             func(data unsafe.Pointer, w, h, bpc, stride uint, cs uintptr, info uint32) uintptr
	cgImage              func(ctx uintptr) uintptr
	cgRelease            func(ref uintptr)
	cgImageRel           func(ref uintptr)
	cgSpace              func() uintptr
	closed, shown        bool
	lastSize             [2]int32
	wakeEv               func()
	tr                   cocoaTray
	ax                   cocoaAX
	marked               string      // input-method text being composed
	imeOn                bool        // a text widget has the caret
	imeCaret             Rect        // its caret, window pixels
	inHandle             func(Event) // where key text goes, during a key
}

func osBackend() backend {
	d := &cocoa{sels: map[string]objc.SEL{}}
	if err := d.load(); err != nil {
		return nil
	}
	return newSoftBackend(d)
}

func (d *cocoa) load() error {
	for _, p := range []string{
		"/System/Library/Frameworks/Foundation.framework/Foundation",
		"/System/Library/Frameworks/AppKit.framework/AppKit",
	} {
		if _, err := purego.Dlopen(p, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return err
		}
	}
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&d.cgCreate, cg, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&d.cgImage, cg, "CGBitmapContextCreateImage")
	purego.RegisterLibFunc(&d.cgRelease, cg, "CGContextRelease")
	purego.RegisterLibFunc(&d.cgImageRel, cg, "CGImageRelease")
	purego.RegisterLibFunc(&d.cgSpace, cg, "CGColorSpaceCreateDeviceRGB")
	return nil
}

func (d *cocoa) sel(name string) objc.SEL {
	s, ok := d.sels[name]
	if !ok {
		s = objc.RegisterName(name)
		d.sels[name] = s
	}
	return s
}

func (d *cocoa) send(id objc.ID, sel string, args ...any) objc.ID {
	return id.Send(d.sel(sel), args...)
}

func (d *cocoa) class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func (d *cocoa) str(s string) objc.ID {
	return d.send(d.class("NSString"), "stringWithUTF8String:", s)
}

func goStr(d *cocoa, s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[uintptr](s, d.sel("UTF8String"))
	if p == 0 {
		return ""
	}
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&p)) // a C string owned by AppKit
	n := 0
	for *(*byte)(unsafe.Add(ptr, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(ptr), n))
}

func (d *cocoa) open(o windowOpts) error {
	d.opts = o
	d.app = d.send(d.class("NSApplication"), "sharedApplication")
	if d.app == 0 {
		return errors.New("ui: no NSApplication")
	}
	d.send(d.app, "setActivationPolicy:", 0)
	d.send(d.app, "finishLaunching")
	style := uint(nsStyleTitled | nsStyleClosable | nsStyleMiniaturiz | nsStyleResizable)
	rect := cgRect{X: 200, Y: 200, W: float64(o.size.W), H: float64(o.size.H)}
	if o.pos != nil && reachable(*o.pos, o.size.W, screenRects()) { // top-down screen pixels to AppKit's bottom-up points
		rect.X, rect.Y = float64(o.pos.X), primaryHeight()-float64(o.pos.Y)-rect.H
	}
	w := d.send(d.class("NSWindow"), "alloc")
	d.win = d.send(w, "initWithContentRect:styleMask:backing:defer:", rect, style, uint(2), false)
	if d.win == 0 {
		return errors.New("ui: NSWindow failed")
	}
	d.send(d.win, "setReleasedWhenClosed:", false)
	d.send(d.win, "setAcceptsMouseMovedEvents:", true)
	d.send(d.win, "setTitle:", d.str(o.title))
	if o.minSize.W > 0 {
		d.send(d.win, "setContentMinSize:", cgSize{float64(o.minSize.W), float64(o.minSize.H)})
	}
	d.view = d.send(d.win, "contentView")
	d.send(d.view, "setWantsLayer:", true)
	d.cs = d.cgSpace()
	d.wakeEv = d.makeWake()
	d.inputView()
	d.axStart()
	return nil
}

func (d *cocoa) close() {
	d.removeTray()
	if d.win != 0 {
		d.send(d.win, "close")
		d.win = 0
	}
}

func (d *cocoa) scale() float64 {
	if d.win == 0 {
		return 1
	}
	if s := objc.Send[float64](d.win, d.sel("backingScaleFactor")); s > 0 {
		return s
	}
	return 1
}

func (d *cocoa) contentSize() (w, h float64) {
	r := objc.Send[cgRect](d.view, d.sel("frame"))
	return r.W, r.H
}

func (d *cocoa) size() (winW, winH, pixW, pixH int32, dpi float64) {
	if d.win == 0 {
		return 0, 0, 0, 0, 1
	}
	w, h := d.contentSize()
	s := d.scale()
	// dpi stays 1: the window manager already multiplies by pixels over window
	// units, which is the backing scale; reporting it here too counted it twice.
	return int32(w), int32(h), int32(w*s + 0.5), int32(h*s + 0.5), 1
}

// makeWake returns a function that posts an application-defined event,
// which ends a pending wait. It may run on any goroutine.
func (d *cocoa) makeWake() func() {
	app := d.app
	postSel, mkSel := d.sel("postEvent:atStart:"), d.sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:")
	cls := objc.ID(objc.GetClass("NSEvent"))
	return func() {
		ev := cls.Send(mkSel, uint(nsApplicationDef), cgPoint{}, uint(0), float64(0), int(0), objc.ID(0), int16(0), int(0), int(0))
		if ev != 0 {
			app.Send(postSel, ev, true)
		}
	}
}

func (d *cocoa) wake() {
	if f := d.wakeEv; f != nil {
		f()
	}
}

func (d *cocoa) wait(timeout time.Duration, handle func(Event)) {
	if d.win == 0 {
		return
	}
	pool := d.send(d.send(d.class("NSAutoreleasePool"), "alloc"), "init")
	defer d.send(pool, "drain")
	mode := d.str("kCFRunLoopDefaultMode")
	date := func(t time.Duration) objc.ID {
		return d.send(d.class("NSDate"), "dateWithTimeIntervalSinceNow:", t.Seconds())
	}
	until := date(timeout)
	for {
		ev := d.send(d.app, "nextEventMatchingMask:untilDate:inMode:dequeue:", ^uint(0), until, mode, true)
		if ev == 0 {
			break
		}
		d.translate(ev, handle)
		until = date(0) // now drain what is already queued
	}
	d.axPoll()
	if d.win != 0 && !d.closed && !objc.Send[bool](d.win, d.sel("isVisible")) &&
		!objc.Send[bool](d.win, d.sel("isMiniaturized")) && d.shown {
		d.closed = true
		handle(Event{Kind: eventQuit})
	}
	if w, h, _, _, _ := d.size(); [2]int32{w, h} != d.lastSize {
		d.lastSize = [2]int32{w, h}
		handle(Event{Kind: eventResize})
	}
}

func (d *cocoa) translate(ev objc.ID, handle func(Event)) {
	t := objc.Send[uint](ev, d.sel("type"))
	flags := objc.Send[uint](ev, d.sel("modifierFlags"))
	mods := Event{Ctrl: flags&nsCommandMask != 0, Shift: flags&nsShiftMask != 0, Alt: flags&nsOptionMask != 0, Caps: flags&nsAlphaShiftMask != 0}
	pos := func() (int32, int32, bool) {
		if objc.Send[objc.ID](ev, d.sel("window")) != d.win {
			return 0, 0, false
		}
		p := objc.Send[cgPoint](ev, d.sel("locationInWindow"))
		_, h := d.contentSize()
		return int32(p.X), int32(h - p.Y), p.Y <= h // window units (points); the app scales by pixels over units
	}
	forward := true
	switch t {
	case nsLeftMouseDown, nsRightMouseDown, nsOtherMouseDown:
		if x, y, ok := pos(); ok {
			forward = false
			clicks := objc.Send[int](ev, d.sel("clickCount"))
			e := mods
			e.Kind, e.X, e.Y, e.Button = EventMouseDown, x, y, d.button(ev, t)
			e.Clicks = uint8(clicks)
			handle(e)
		}
	case nsLeftMouseUp, nsRightMouseUp, nsOtherMouseUp:
		if x, y, ok := pos(); ok {
			e := mods
			e.Kind, e.X, e.Y, e.Button = EventMouseUp, x, y, d.button(ev, t)
			handle(e)
		}
	case nsMouseMoved, nsLeftDragged, nsRightDragged, nsOtherDragged:
		if x, y, ok := pos(); ok {
			forward = false
			e := mods
			e.Kind, e.X, e.Y = EventMouseMove, x, y
			handle(e)
		}
	case nsScrollWheel:
		precise := objc.Send[bool](ev, d.sel("hasPreciseScrollingDeltas"))
		for _, ax := range [...]struct {
			sel  string
			kind EventKind
			sign float64 // Cocoa's X delta is positive when the content moves right
		}{{"scrollingDeltaY", EventWheel, 1}, {"scrollingDeltaX", EventWheelX, -1}} {
			dv := objc.Send[float64](ev, d.sel(ax.sel)) * ax.sign
			if dv == 0 {
				continue
			}
			forward = false
			// A precise (trackpad) delta is in points; a wheel's is in lines.
			if precise {
				dv /= 10
			}
			n := int32(dv)
			if n == 0 {
				n = 1
				if dv < 0 {
					n = -1
				}
			}
			e := mods
			e.Kind, e.Wheel = ax.kind, n
			handle(e)
		}
	case nsKeyDown, nsKeyUp:
		forward = false
		d.key(ev, t == nsKeyDown, mods, flags, handle)
	case nsFlagsChanged:
		forward = false
		d.modifiers(ev, flags, handle)
	}
	if forward {
		d.send(d.app, "sendEvent:", ev)
	}
}

func (d *cocoa) button(ev objc.ID, t uint) uint8 {
	switch t {
	case nsLeftMouseDown, nsLeftMouseUp:
		return 1
	case nsRightMouseDown, nsRightMouseUp:
		return 3
	}
	return 2
}

// modifiers turns a change of modifier flags into key events for the
// modifier keys, which the loop uses to track Shift and Ctrl (Cmd).
func (d *cocoa) modifiers(ev objc.ID, flags uint, handle func(Event)) {
	code := objc.Send[uint16](ev, d.sel("keyCode"))
	sc := macKeys[code]
	changed := d.flags ^ flags
	d.flags = flags
	if sc == 0 {
		return
	}
	var bit uint
	switch sc {
	case KeyCapsLock: // the system reports each toggle once: a press and a release
		if changed&nsAlphaShiftMask != 0 {
			e := Event{Kind: EventKey, Key: int32(sc), Ctrl: flags&nsCommandMask != 0, Shift: flags&nsShiftMask != 0, Alt: flags&nsOptionMask != 0, Caps: flags&nsAlphaShiftMask != 0}
			handle(e)
			e.Kind = EventKeyUp
			handle(e)
		}
		return
	case 224, 228, 227, 231:
		bit = nsCommandMask
	case 225, 229:
		bit = nsShiftMask
	case 226, 230:
		bit = nsOptionMask
	default:
		return
	}
	if changed&bit == 0 {
		return
	}
	if sc == 227 || sc == 231 { // Cmd is reported as Ctrl
		sc = 224
	}
	kind := EventKeyUp
	if flags&bit != 0 {
		kind = EventKey
	}
	handle(Event{Kind: kind, Key: int32(sc), Ctrl: flags&nsCommandMask != 0, Shift: flags&nsShiftMask != 0, Alt: flags&nsOptionMask != 0, Caps: flags&nsAlphaShiftMask != 0})
}

func (d *cocoa) key(ev objc.ID, down bool, mods Event, flags uint, handle func(Event)) {
	code := objc.Send[uint16](ev, d.sel("keyCode"))
	sc := macKeys[code]
	if sc == 0 {
		return
	}
	if d.imeOn && d.marked != "" && down && !mods.Ctrl {
		d.interpret(ev, handle) // the input method owns the keys while it composes
		return
	}
	e := mods
	e.Key = int32(sc)
	if down {
		e.Kind = EventKey
		e.Repeat = objc.Send[bool](ev, d.sel("isARepeat"))
	} else {
		e.Kind = EventKeyUp
	}
	handle(e)
	if !down || mods.Ctrl {
		return
	}
	// Text: through the input context (dead keys, input methods) while a text
	// widget has the caret; otherwise what the layout made of the key.
	if d.imeOn {
		d.interpret(ev, handle)
		return
	}
	s := goStr(d, d.send(ev, "characters"))
	for _, r := range s {
		if r >= 0x20 && r != 0x7f && !(r >= 0xF700 && r <= 0xF8FF) {
			handle(Event{Kind: EventText, Text: string(r)})
		}
	}
}

// interpret runs a key event through the input context; the view's client
// methods report what it composed or committed.
func (d *cocoa) interpret(ev objc.ID, handle func(Event)) {
	d.inHandle = handle
	defer func() { d.inHandle = nil }()
	d.send(d.view, "interpretKeyEvents:", d.send(d.class("NSArray"), "arrayWithObject:", ev))
}

func (d *cocoa) startTextInput() {}
func (d *cocoa) setIME(on bool, caret Rect) {
	d.imeOn, d.imeCaret = on, caret
	if !on && d.marked != "" && d.view != 0 {
		if ic := d.send(d.view, "inputContext"); ic != 0 {
			d.send(ic, "discardMarkedText")
		}
		d.marked = ""
	}
}

func (d *cocoa) setTitle(s string) {
	if d.win != 0 {
		d.send(d.win, "setTitle:", d.str(s))
	}
}

func (d *cocoa) show() {
	if d.win == 0 {
		return
	}
	d.send(d.win, "makeKeyAndOrderFront:", objc.ID(0))
	d.send(d.app, "activateIgnoringOtherApps:", true)
	if d.opts.maximized {
		d.opts.maximized = false
		d.send(d.win, "zoom:", objc.ID(0))
	}
	d.shown = true
}

func (d *cocoa) raise() {
	if d.win == 0 {
		return
	}
	if objc.Send[bool](d.win, d.sel("isMiniaturized")) {
		d.send(d.win, "deminiaturize:", objc.ID(0))
	}
	d.show()
}

func (d *cocoa) maximize() {
	if d.win != 0 && !d.maximized() {
		d.send(d.win, "zoom:", objc.ID(0))
	}
}

func (d *cocoa) restore() {
	if d.win != 0 && d.maximized() {
		d.send(d.win, "zoom:", objc.ID(0))
	}
}

func (d *cocoa) minimize() {
	if d.win != 0 {
		d.send(d.win, "miniaturize:", objc.ID(0))
	}
}

func (d *cocoa) maximized() bool {
	return d.win != 0 && objc.Send[bool](d.win, d.sel("isZoomed"))
}

// setFullscreen enters or leaves AppKit's full-screen mode (it animates, so
// fullscreen() may lag the call by a moment).
func (d *cocoa) setFullscreen(on bool) {
	if d.win != 0 && on != d.fullscreen() {
		d.send(d.win, "toggleFullScreen:", objc.ID(0))
	}
}

func (d *cocoa) fullscreen() bool {
	const fullScreenMask = 1 << 14 // NSWindowStyleMaskFullScreen
	return d.win != 0 && objc.Send[uint](d.win, d.sel("styleMask"))&fullScreenMask != 0
}

// center puts the window in the middle of its screen.
func (d *cocoa) center() {
	if d.win != 0 {
		d.send(d.win, "center")
	}
}

// setIcon makes img the application's Dock icon.
func (d *cocoa) setIcon(img image.Image) {
	var buf bytes.Buffer
	if img == nil || png.Encode(&buf, img) != nil || buf.Len() == 0 {
		return
	}
	b := buf.Bytes()
	data := objc.ID(objc.GetClass("NSData")).Send(d.sel("dataWithBytes:length:"), unsafe.Pointer(&b[0]), uint(len(b)))
	nsimg := objc.ID(objc.GetClass("NSImage")).Send(d.sel("alloc")).Send(d.sel("initWithData:"), data)
	if nsimg != 0 {
		d.send(d.app, "setApplicationIconImage:", nsimg)
	}
}

// screenRects lists the screens in top-down points from the primary's top-left.
func screenRects() (rs []Rect) {
	h := primaryHeight()
	screens := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
	n := int(objc.Send[uint](screens, objc.RegisterName("count")))
	for i := range n {
		s := screens.Send(objc.RegisterName("objectAtIndex:"), uint(i))
		f := objc.Send[cgRect](s, objc.RegisterName("frame"))
		rs = append(rs, Rect{int32(f.X), int32(h - f.Y - f.H), int32(f.W), int32(f.H)})
	}
	return rs
}

// primaryHeight is the height of the primary screen, which AppKit measures y up from.
func primaryHeight() float64 {
	screens := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
	first := screens.Send(objc.RegisterName("objectAtIndex:"), uint(0))
	return objc.Send[cgRect](first, objc.RegisterName("frame")).H
}

// position is the window's top-left, in points from the primary screen's top.
func (d *cocoa) position() (Point, bool) {
	if d.win == 0 {
		return Point{}, false
	}
	f := objc.Send[cgRect](d.win, d.sel("frame"))
	return Point{int32(f.X + .5), int32(primaryHeight() - f.Y - f.H + .5)}, true
}

func (d *cocoa) windowHandle() uintptr { return uintptr(d.win) }

// presentRGBA copies the frame into a CGImage and hands it to the view's
// layer. The soft painter's frame is opaque, so the alpha byte is skipped.
func (d *cocoa) presentRGBA(buf []byte, w, h, stride int) {
	if d.win == 0 || w <= 0 || h <= 0 || len(buf) < stride*h {
		return
	}
	const noneSkipLast = 5 // kCGImageAlphaNoneSkipLast
	ctx := d.cgCreate(unsafe.Pointer(&buf[0]), uint(w), uint(h), 8, uint(stride), d.cs, noneSkipLast)
	if ctx == 0 {
		return
	}
	img := d.cgImage(ctx) // copies the pixels
	d.cgRelease(ctx)
	if img == 0 {
		return
	}
	layer := d.send(d.view, "layer")
	d.send(layer, "setContentsScale:", d.scale())
	d.send(layer, "setContents:", objc.ID(img))
	d.cgImageRel(img)
	runtime.KeepAlive(buf)
}

func (d *cocoa) pasteboard() objc.ID {
	return d.send(d.class("NSPasteboard"), "generalPasteboard")
}

const utf8Type = "public.utf8-plain-text"

func (d *cocoa) clipboard() string {
	return goStr(d, d.send(d.pasteboard(), "stringForType:", d.str(utf8Type)))
}

func (d *cocoa) setClipboard(s string) {
	pb := d.pasteboard()
	d.send(pb, "clearContents")
	if s != "" {
		d.send(pb, "setString:forType:", d.str(s), d.str(utf8Type))
	}
}

// setClipboardSecret adds the concealed type that clipboard managers skip.
func (d *cocoa) setClipboardSecret(s string) {
	d.setClipboard(s)
	d.send(d.pasteboard(), "setString:forType:", d.str(""), d.str("org.nspasteboard.ConcealedType"))
}

// setCursorVisible hides or shows the pointer; hide and unhide calls are
// balanced by tracking whether one is outstanding.
func (d *cocoa) setCursorVisible(v bool) {
	if v == !d.hidCur {
		return
	}
	d.hidCur = !v
	name := "unhide"
	if !v {
		name = "hide"
	}
	d.send(d.class("NSCursor"), name)
}

func (d *cocoa) setCursor(c Cursor) {
	name := "arrowCursor"
	switch c {
	case CursorResizeH:
		name = "resizeLeftRightCursor"
	case CursorResizeV:
		name = "resizeUpDownCursor"
	case CursorHand:
		name = "pointingHandCursor"
	}
	d.send(d.send(d.class("NSCursor"), name), "set")
}

// macKeys maps a macOS virtual key code (ANSI layout positions) to a USB HID
// scancode; 0 is no key. Command is 227/231 and is reported as Ctrl.
var macKeys = func() (t [128]uint8) {
	for code, sc := range map[int]uint8{
		0: 4, 11: 5, 8: 6, 2: 7, 14: 8, 3: 9, 5: 10, 4: 11, 34: 12, 38: 13, 40: 14, 37: 15, 46: 16,
		45: 17, 31: 18, 35: 19, 12: 20, 15: 21, 1: 22, 17: 23, 32: 24, 9: 25, 13: 26, 7: 27, 16: 28, 6: 29,
		18: 30, 19: 31, 20: 32, 21: 33, 23: 34, 22: 35, 26: 36, 28: 37, 25: 38, 29: 39,
		36: 40, 53: 41, 51: 42, 48: 43, 49: 44, 27: 45, 24: 46, 33: 47, 30: 48, 42: 49,
		41: 51, 39: 52, 50: 53, 43: 54, 47: 55, 44: 56, 57: 57, 10: 100, 110: 101,
		105: 104, 107: 105, 113: 106, 106: 107, 64: 108, 79: 109, 80: 110, 90: 111, // F13 to F20
		71: 83, 81: 103, // keypad Clear (NumLock), keypad =
		122: 58, 120: 59, 99: 60, 118: 61, 96: 62, 97: 63, 98: 64, 100: 65, 101: 66, 109: 67, 103: 68, 111: 69,
		114: 73, 115: 74, 116: 75, 117: 76, 119: 77, 121: 78, 124: 79, 123: 80, 125: 81, 126: 82,
		75: 84, 67: 85, 78: 86, 69: 87, 76: 88,
		83: 89, 84: 90, 85: 91, 86: 92, 87: 93, 88: 94, 89: 95, 91: 96, 92: 97, 82: 98, 65: 99,
		59: 224, 56: 225, 58: 226, 55: 227, 62: 228, 60: 229, 61: 230, 54: 231,
	} {
		t[code] = sc
	}
	return
}()
