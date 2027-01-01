//go:build linux

package ui

// The native X11 driver: a window, input, clipboard and file drop over the X
// protocol (github.com/jezek/xgb, pure Go, no cgo and no libX11), with frames
// drawn by the software painter and shown with PutImage.
//
// Coordinates: window units are device pixels, as with the Win32 backend;
// size reports the client size for both, and Xft.dpi over 96 as the scale.
// One window is one connection to the server, so windows need no registry.
//
// Limits: no input method (no XIM or IME, so no CJK entry; dead keys and the
// Compose key are handled by a composer that reads ~/.XCompose or the system Compose file, with a small built-in Latin set as fallback), no
// horizontal wheel, no MIT-SHM (frames go over the socket), and the clipboard
// is lost when the window closes (there is no clipboard manager handoff).

import (
	"errors"
	"image"
	"image/draw"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// x11Atoms are the atoms the driver uses, interned at open.
type x11Atoms struct {
	ximXConnect, ximProtocol, ximMoreData                                               xproto.Atom
	wmProtocols, wmDeleteWindow, wmChangeState                                          xproto.Atom
	netWMPing, netWMName, netWMIcon, netWMState, netWMPid, netWMUserTime                xproto.Atom
	netWMStateMaxV, netWMStateMaxH, netWMStateFull, netWMMoveResize, netActiveWindow    xproto.Atom
	motifHints, gtkThemeVariant, utf8, resourceManager                                  xproto.Atom
	clipboard, targets, timestamp, text, plainUTF8, plainText, incr, imagePNG           xproto.Atom
	selProp, xdndAware, xdndEnter, xdndPosition, xdndStatus, xdndLeave                  xproto.Atom
	xdndDrop, xdndFinished, xdndSelection, xdndTypeList, xdndActionCopy, xdndActionMove xproto.Atom
	uriList                                                                             xproto.Atom
}

// x11Backend is one top-level window.
type x11Backend struct {
	tray   *sni // the notification-area icon, or nil
	c      *xgb.Conn
	win    xproto.Window
	root   xproto.Window
	gc     xproto.Gcontext
	depth  byte
	a      x11Atoms
	maxReq int // the largest request, in bytes

	cursors map[uint16]xproto.Cursor // by cursor-font glyph
	blank   xproto.Cursor            // an invisible cursor, for a captured mouse
	shape   xproto.Cursor            // the shape setCursor chose
	hideCur bool                     // SetCursorVisible(false)
	capt    bool                     // the pointer is grabbed and reported as movement

	// Pixel format of the window's depth: shifts of the colour channels in a
	// pixel, and the server's byte order.
	rs, gs, bs uint
	msb        bool

	opts     windowOpts
	atStop   func() // leaves the accessibility bus
	cw, ch   int32
	dpiScale float64
	shown    bool // show was called
	iconic   bool // the window manager has it unmapped (minimized)
	startMax bool

	live   atomic.Bool
	evch   chan xgb.Event
	wakech chan struct{}
	done   chan struct{}
	closed bool // the connection is gone and Quit was reported

	backlog []xgb.Event // events read ahead (while waiting for a selection)
	out     []Event

	minKey     xproto.Keycode
	scrollTest bool // stands in for the LED when there is no connection (tests)
	perKey     int
	keymap     []uint32
	lastTime   xproto.Timestamp

	xim      *xim // the input method connection, or nil
	ximWin   xproto.Window
	ximSrv   xproto.Window
	ximBuf   []byte
	ximProp  int
	winFocus bool // the window has the input focus
	imOn     bool // a text widget has the caret

	lastBtn uint8
	lastAt  time.Time
	lastX   int32
	lastY   int32
	nClicks uint8

	img    []byte // the last frame in the server's format
	fw, fh int

	clipText string
	clipPNG  []byte // an image held instead of the text, as PNG
	clipOwn  bool
	comp     composer // a dead-key or Compose sequence in progress
	primText string   // the PRIMARY selection (select to copy, middle-click to paste)
	primOwn  bool

	xout       *xdndOut // a drag from this window to another application
	dndSource  xproto.Window
	dndOK      bool
	dndEff     DropEffect  // what the application said a drop would do
	dndAtom    xproto.Atom // the type asked of the source: file list, or else text
	dndKind    DropKind
	dndX, dndY int32 // where the drag is over the window
	dndVer     uint32
}

func (b *x11Backend) intern(ptrs map[string]*xproto.Atom) {
	type pending struct {
		p *xproto.Atom
		c xproto.InternAtomCookie
	}
	var ps []pending
	for n, p := range ptrs {
		ps = append(ps, pending{p, xproto.InternAtom(b.c, false, uint16(len(n)), n)})
	}
	for _, p := range ps {
		if r, err := p.c.Reply(); err == nil {
			*p.p = r.Atom
		}
	}
}

func (b *x11Backend) open(o windowOpts) (err error) {
	defer func() {
		if err != nil {
			b.close()
		}
	}()
	b.opts, b.startMax = o, o.maximized
	b.atStop = startAtspi(o.a11y, o.title)
	c, err := xgb.NewConn()
	if err != nil {
		return err
	}
	b.c = c
	setup := xproto.Setup(c)
	scr := setup.DefaultScreen(c)
	b.root, b.depth = scr.Root, scr.RootDepth
	b.maxReq = int(setup.MaximumRequestLength) * 4
	b.msb = setup.ImageByteOrder == xproto.ImageOrderMSBFirst
	if err := b.pixelFormat(setup, scr); err != nil {
		return err
	}

	a := &b.a
	b.intern(map[string]*xproto.Atom{
		"WM_PROTOCOLS": &a.wmProtocols, "WM_DELETE_WINDOW": &a.wmDeleteWindow, "WM_CHANGE_STATE": &a.wmChangeState,
		"_NET_WM_PING": &a.netWMPing, "_NET_WM_NAME": &a.netWMName, "_NET_WM_ICON": &a.netWMIcon,
		"_NET_WM_STATE": &a.netWMState, "_NET_WM_PID": &a.netWMPid, "_NET_WM_USER_TIME": &a.netWMUserTime, "_NET_WM_STATE_MAXIMIZED_VERT": &a.netWMStateMaxV,
		"_NET_WM_STATE_MAXIMIZED_HORZ": &a.netWMStateMaxH, "_NET_WM_STATE_FULLSCREEN": &a.netWMStateFull, "_NET_WM_MOVERESIZE": &a.netWMMoveResize,
		"_NET_ACTIVE_WINDOW": &a.netActiveWindow, "_MOTIF_WM_HINTS": &a.motifHints,
		"_GTK_THEME_VARIANT": &a.gtkThemeVariant, "UTF8_STRING": &a.utf8, "RESOURCE_MANAGER": &a.resourceManager,
		"CLIPBOARD": &a.clipboard, "TARGETS": &a.targets, "TIMESTAMP": &a.timestamp, "TEXT": &a.text,
		"text/plain;charset=utf-8": &a.plainUTF8, "text/plain": &a.plainText, "INCR": &a.incr, "image/png": &a.imagePNG,
		"_DEMIGLASS_SEL": &a.selProp, "XdndAware": &a.xdndAware, "XdndEnter": &a.xdndEnter,
		"XdndPosition": &a.xdndPosition, "XdndStatus": &a.xdndStatus, "XdndLeave": &a.xdndLeave,
		"XdndDrop": &a.xdndDrop, "XdndFinished": &a.xdndFinished, "XdndSelection": &a.xdndSelection,
		"XdndTypeList": &a.xdndTypeList, "_XIM_XCONNECT": &a.ximXConnect, "_XIM_PROTOCOL": &a.ximProtocol, "_XIM_MOREDATA": &a.ximMoreData, "XdndActionCopy": &a.xdndActionCopy, "XdndActionMove": &a.xdndActionMove, "text/uri-list": &a.uriList,
	})
	b.dpiScale = b.xftDPI() / 96
	b.loadKeymap(setup)

	s := b.dpiScale
	cw, ch := int32(float64(o.size.W)*s), int32(float64(o.size.H)*s)
	mw, mh := int32(float64(o.minSize.W)*s), int32(float64(o.minSize.H)*s)
	x, y := max((int32(scr.WidthInPixels)-cw)/2, 0), max((int32(scr.HeightInPixels)-ch)/2, 0)
	if o.pos != nil && reachable(*o.pos, cw, []Rect{{0, 0, int32(scr.WidthInPixels), int32(scr.HeightInPixels)}}) {
		x, y = o.pos.X, o.pos.Y
	}
	b.cw, b.ch = cw, ch

	wid, err := xproto.NewWindowId(c)
	if err != nil {
		return err
	}
	const events = xproto.EventMaskExposure | xproto.EventMaskStructureNotify | xproto.EventMaskKeyPress |
		xproto.EventMaskKeyRelease | xproto.EventMaskButtonPress | xproto.EventMaskButtonRelease |
		xproto.EventMaskPointerMotion | xproto.EventMaskPropertyChange | xproto.EventMaskFocusChange
	if err := xproto.CreateWindowChecked(c, b.depth, wid, b.root, int16(x), int16(y), uint16(cw), uint16(ch), 0,
		xproto.WindowClassInputOutput, scr.RootVisual, xproto.CwEventMask, []uint32{events}).Check(); err != nil {
		return err
	}
	b.win = wid
	// Xft.dpi lives on the root window: watch it so a DPI change applies live.
	xproto.ChangeWindowAttributes(c, b.root, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
	if b.gc, err = xproto.NewGcontextId(c); err != nil {
		return err
	}
	xproto.CreateGC(c, b.gc, xproto.Drawable(wid), xproto.GcGraphicsExposures, []uint32{0})

	// ICCCM: protocols, size hints (PPosition, PSize, PMinSize), input focus,
	// class; EWMH: name, pid, state, icon.
	b.setProp(xproto.AtomWmNormalHints, xproto.AtomWmNormalHints, 32, u32s(4|8|16, uint32(x), uint32(y),
		uint32(cw), uint32(ch), uint32(mw), uint32(mh), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0))
	b.setProp(xproto.AtomWmHints, xproto.AtomWmHints, 32, u32s(1|2, 1, 1, 0, 0, 0, 0, 0, 0))
	b.setProp(a.wmProtocols, xproto.AtomAtom, 32, u32s(uint32(a.wmDeleteWindow), uint32(a.netWMPing)))
	exe := filepath.Base(os.Args[0])
	class := exe
	if r, n := utf8.DecodeRuneInString(exe); n > 0 {
		class = string(unicode.ToUpper(r)) + exe[n:]
	}
	b.setProp(xproto.AtomWmClass, xproto.AtomString, 8, []byte(exe+"\x00"+class+"\x00"))
	b.setProp(a.netWMPid, xproto.AtomCardinal, 32, u32s(uint32(os.Getpid())))
	b.setProp(a.xdndAware, xproto.AtomAtom, 32, u32s(5))
	b.setTitle(o.title)
	if o.borderless { // MWM_HINTS_DECORATIONS with no decorations
		b.setProp(a.motifHints, a.motifHints, 32, u32s(2, 0, 0, 0, 0))
	}
	if o.dark {
		b.setProp(a.gtkThemeVariant, a.utf8, 8, []byte("dark"))
	}
	if o.maximized {
		b.setProp(a.netWMState, xproto.AtomAtom, 32, u32s(uint32(a.netWMStateMaxV), uint32(a.netWMStateMaxH)))
	}
	if o.icon != nil {
		b.setIcon(o.icon)
	}

	b.evch = make(chan xgb.Event, 256)
	b.wakech = make(chan struct{}, 1)
	b.done = make(chan struct{})
	go func(c *xgb.Conn, evch chan<- xgb.Event, done <-chan struct{}) {
		defer close(evch)
		for {
			ev, xerr := c.WaitForEvent()
			if ev == nil {
				if xerr == nil { // the connection is closed
					return
				}
				continue // an X error from a request nobody checks
			}
			select {
			case evch <- ev:
			case <-done:
				return
			}
		}
	}(c, b.evch, b.done)
	b.winFocus = true
	b.ximStart()
	b.live.Store(true)
	return nil
}

// pixelFormat checks the window's depth is a 32-bit-per-pixel TrueColor one
// with 8-bit channels and records where the channels sit.
func (b *x11Backend) pixelFormat(setup *xproto.SetupInfo, scr *xproto.ScreenInfo) error {
	bpp := byte(0)
	for _, f := range setup.PixmapFormats {
		if f.Depth == b.depth {
			bpp = f.BitsPerPixel
		}
	}
	if bpp != 32 {
		return errors.New("ui: X11 depth has no 32-bit pixels")
	}
	for _, d := range scr.AllowedDepths {
		if d.Depth != b.depth {
			continue
		}
		for _, v := range d.Visuals {
			if v.VisualId != scr.RootVisual {
				continue
			}
			shift := func(m uint32) (uint, bool) {
				for i := uint(0); i < 24; i++ {
					if m == 0xFF<<i {
						return i, true
					}
				}
				return 0, false
			}
			var ok1, ok2, ok3 bool
			b.rs, ok1 = shift(v.RedMask)
			b.gs, ok2 = shift(v.GreenMask)
			b.bs, ok3 = shift(v.BlueMask)
			if !ok1 || !ok2 || !ok3 {
				return errors.New("ui: X11 root visual is not 8-bit RGB")
			}
			return nil
		}
	}
	return errors.New("ui: X11 root visual not found")
}

// xftDPI is Xft.dpi of the server's resource database, else 96.
func (b *x11Backend) xftDPI() float64 {
	r, err := xproto.GetProperty(b.c, false, b.root, b.a.resourceManager, xproto.AtomString, 0, 1<<14).Reply()
	if err != nil {
		return 96
	}
	return xftDPIOf(string(r.Value))
}

// xftDPIOf is the Xft.dpi line of an X resource database, else 96.
func xftDPIOf(db string) float64 {
	for _, l := range strings.Split(db, "\n") {
		if v, ok := strings.CutPrefix(l, "Xft.dpi:"); ok {
			var d float64
			v = strings.TrimSpace(v)
			if n, _ := parseFloat(v, &d); n > 0 && d >= 48 && d <= 960 {
				return d
			}
		}
	}
	return 96
}

// refreshDPI re-reads Xft.dpi and reports whether the scale changed.
func (b *x11Backend) refreshDPI() bool {
	s := b.xftDPI() / 96
	if s == b.dpiScale {
		return false
	}
	b.dpiScale = s
	return true
}

// parseFloat reads a decimal number; it reports how many bytes it used.
func parseFloat(s string, f *float64) (int, bool) {
	i, frac, div := 0, false, 1.0
	*f = 0
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			if frac {
				div *= 10
				*f += float64(c-'0') / div
			} else {
				*f = *f*10 + float64(c-'0')
			}
		case c == '.' && !frac:
			frac = true
		default:
			return i, i > 0
		}
	}
	return i, i > 0
}

func (b *x11Backend) loadKeymap(setup *xproto.SetupInfo) {
	b.minKey = setup.MinKeycode
	n := int(setup.MaxKeycode) - int(setup.MinKeycode) + 1
	r, err := xproto.GetKeyboardMapping(b.c, setup.MinKeycode, byte(n)).Reply()
	if err != nil || r.KeysymsPerKeycode == 0 {
		return
	}
	b.perKey = int(r.KeysymsPerKeycode)
	b.keymap = make([]uint32, len(r.Keysyms))
	for i, k := range r.Keysyms {
		b.keymap[i] = uint32(k)
	}
}

func u32s(v ...uint32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		b[4*i], b[4*i+1], b[4*i+2], b[4*i+3] = byte(x), byte(x>>8), byte(x>>16), byte(x>>24)
	}
	return b
}

// setProp replaces a property of the window.
func (b *x11Backend) setProp(prop, typ xproto.Atom, format byte, data []byte) {
	b.setPropOn(b.win, prop, typ, format, data)
}

// setPropOn replaces a property, appending in pieces that fit a request.
func (b *x11Backend) setPropOn(w xproto.Window, prop, typ xproto.Atom, format byte, data []byte) {
	unit := int(format / 8)
	chunk := (b.maxReq - 64) &^ 3
	mode := byte(xproto.PropModeReplace)
	for first := true; first || len(data) > 0; first = false {
		n := min(len(data), chunk)
		xproto.ChangeProperty(b.c, mode, w, prop, typ, format, uint32(n/unit), data[:n])
		data, mode = data[n:], xproto.PropModeAppend
	}
}

// setIcon sets _NET_WM_ICON: width, height, then ARGB pixels.
func (b *x11Backend) setIcon(src image.Image) {
	r := src.Bounds()
	w, h := r.Dx(), r.Dy()
	if w <= 0 || h <= 0 || w*h*4+8 > 4<<20 {
		return
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), src, r.Min, draw.Src)
	d := make([]byte, 8+w*h*4)
	copy(d, u32s(uint32(w), uint32(h)))
	for i := 0; i < w*h*4; i += 4 { // ARGB as a little-endian 32-bit value: B, G, R, A
		d[8+i], d[8+i+1], d[8+i+2], d[8+i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], img.Pix[i+3]
	}
	b.setProp(b.a.netWMIcon, xproto.AtomCardinal, 32, d)
}

func (b *x11Backend) close() {
	if b.atStop != nil {
		b.atStop()
	}
	sniSet(&b.tray, nil, nil)
	b.live.Store(false)
	if b.c != nil {
		b.ximClose()
		if b.win != 0 {
			xproto.DestroyWindow(b.c, b.win)
		}
		b.c.Close()
		b.c = nil
	}
	if b.done != nil {
		close(b.done)
		b.done = nil
	}
	b.win, b.img, b.clipOwn, b.primOwn, b.shown = 0, nil, false, false, false
}

func (b *x11Backend) size() (winW, winH, pixW, pixH int32, dpi float64) {
	return b.cw, b.ch, b.cw, b.ch, b.dpiScale
}

// position is the client area's top-left in root coordinates.
func (b *x11Backend) position() (Point, bool) {
	if b.win == 0 {
		return Point{}, false
	}
	r, err := xproto.TranslateCoordinates(b.c, b.win, b.root, 0, 0).Reply()
	if err != nil || !r.SameScreen {
		return Point{}, false
	}
	return Point{int32(r.DstX), int32(r.DstY)}, true
}

func (b *x11Backend) wake() {
	if b.live.Load() {
		select {
		case b.wakech <- struct{}{}:
		default:
		}
	}
}

func (b *x11Backend) startTextInput() {} // key presses always make text
func (b *x11Backend) setIME(on bool, caret Rect) {
	b.imOn = on
	if b.xim != nil {
		s := b.dpiScale
		b.xim.setSpot(int16(float64(caret.X)*s), int16(float64(caret.Y+caret.H)*s))
		b.ximFocus()
	}
}

func (b *x11Backend) setTitle(s string) {
	s = strings.ToValidUTF8(s, "\uFFFD")
	b.setProp(b.a.netWMName, b.a.utf8, 8, []byte(s))
	b.setProp(xproto.AtomWmName, b.a.utf8, 8, []byte(s))
}

// setCursor picks a glyph from the server's standard "cursor" font.
func (b *x11Backend) setCursor(c Cursor) {
	glyph := uint16(68) // XC_left_ptr
	switch c {
	case CursorResizeH:
		glyph = 108 // XC_sb_h_double_arrow
	case CursorResizeV:
		glyph = 116 // XC_sb_v_double_arrow
	case CursorHand:
		glyph = 60 // XC_hand2
	}
	cur, ok := b.cursors[glyph]
	if !ok {
		font, err := xproto.NewFontId(b.c)
		if err != nil {
			return
		}
		if xproto.OpenFontChecked(b.c, font, 6, "cursor").Check() != nil {
			return
		}
		if cur, err = xproto.NewCursorId(b.c); err != nil {
			return
		}
		xproto.CreateGlyphCursor(b.c, cur, font, font, glyph, glyph+1, 0, 0, 0, 0xffff, 0xffff, 0xffff)
		xproto.CloseFont(b.c, font)
		if b.cursors == nil {
			b.cursors = map[uint16]xproto.Cursor{}
		}
		b.cursors[glyph] = cur
	}
	b.shape = cur
	b.applyShape()
}

// applyShape puts the window's cursor: the last shape, or the blank one while
// the pointer is hidden.
func (b *x11Backend) applyShape() {
	cur := b.shape
	if b.hideCur && b.makeBlank() {
		cur = b.blank
	}
	xproto.ChangeWindowAttributes(b.c, b.win, xproto.CwCursor, []uint32{uint32(cur)})
}

// setCursorVisible hides or shows the pointer over the window (a captured
// mouse stays hidden through its own grab).
func (b *x11Backend) setCursorVisible(v bool) {
	b.hideCur = !v
	if b.c != nil {
		b.applyShape()
	}
}

// makeBlank makes the invisible cursor once; it reports whether there is one.
func (b *x11Backend) makeBlank() bool {
	if b.blank != 0 {
		return true
	}
	pm, err1 := xproto.NewPixmapId(b.c)
	cur, err2 := xproto.NewCursorId(b.c)
	if err1 != nil || err2 != nil {
		return false
	}
	xproto.CreatePixmap(b.c, 1, pm, xproto.Drawable(b.win), 1, 1)
	xproto.CreateCursor(b.c, cur, pm, pm, 0, 0, 0, 0, 0, 0, 0, 0)
	xproto.FreePixmap(b.c, pm)
	b.blank = cur
	return true
}

// captureMouse grabs the pointer, hides it and reports movement as DX, DY
// from the window centre, to which the pointer is warped back.
func (b *x11Backend) captureMouse(on bool) {
	if !b.shown || on == b.capt {
		return
	}
	if !on {
		b.capt = false
		xproto.UngrabPointer(b.c, xproto.TimeCurrentTime)
		return
	}
	if !b.makeBlank() {
		return
	}
	const mask = xproto.EventMaskButtonPress | xproto.EventMaskButtonRelease | xproto.EventMaskPointerMotion
	r, err := xproto.GrabPointer(b.c, true, b.win, mask, xproto.GrabModeAsync, xproto.GrabModeAsync, b.win, b.blank, xproto.TimeCurrentTime).Reply()
	if err != nil || r.Status != xproto.GrabStatusSuccess {
		return
	}
	b.capt = true
	xproto.WarpPointer(b.c, 0, b.win, 0, 0, 0, 0, int16(b.cw/2), int16(b.ch/2))
}

func (b *x11Backend) show() {
	b.shown = true
	b.startMax = false // the property set at open is what the window manager reads
	xproto.MapWindow(b.c, b.win)
}

// sendRoot sends a client message to the root window, as the window manager
// protocols (EWMH, ICCCM 4.1.4) want.
func (b *x11Backend) sendRoot(typ xproto.Atom, data ...uint32) {
	var d [5]uint32
	copy(d[:], data)
	ev := xproto.ClientMessageEvent{Format: 32, Window: b.win, Type: typ,
		Data: xproto.ClientMessageDataUnionData32New(d[:])}
	xproto.SendEvent(b.c, false, b.root,
		xproto.EventMaskSubstructureNotify|xproto.EventMaskSubstructureRedirect, string(ev.Bytes()))
}

// sendTo sends a client message to a window (the XDND replies).
func (b *x11Backend) sendTo(dst xproto.Window, typ xproto.Atom, data ...uint32) {
	var d [5]uint32
	copy(d[:], data)
	ev := xproto.ClientMessageEvent{Format: 32, Window: dst, Type: typ,
		Data: xproto.ClientMessageDataUnionData32New(d[:])}
	xproto.SendEvent(b.c, false, dst, 0, string(ev.Bytes()))
}

func (b *x11Backend) raise() {
	if b.iconic {
		xproto.MapWindow(b.c, b.win)
	}
	if b.lastTime != 0 {
		// the window manager compares this with its focus time and
		// may otherwise refuse to take focus as stealing
		b.setProp(b.a.netWMUserTime, xproto.AtomCardinal, 32, u32s(uint32(b.lastTime)))
	}
	b.sendRoot(b.a.netActiveWindow, 1, uint32(b.lastTime), 0)
	xproto.ConfigureWindow(b.c, b.win, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
}

const (
	netWMStateRemove = 0
	netWMStateAdd    = 1
	netWMStateToggle = 2
)

func (b *x11Backend) setMaximized(action uint32) {
	b.sendRoot(b.a.netWMState, action, uint32(b.a.netWMStateMaxV), uint32(b.a.netWMStateMaxH), 1)
}

func (b *x11Backend) maximize() {
	if !b.shown { // the state at map time is the property
		b.startMax = true
		b.setProp(b.a.netWMState, xproto.AtomAtom, 32, u32s(uint32(b.a.netWMStateMaxV), uint32(b.a.netWMStateMaxH)))
		return
	}
	b.setMaximized(netWMStateAdd)
}

func (b *x11Backend) restore() {
	if !b.shown {
		b.startMax = false
		b.setProp(b.a.netWMState, xproto.AtomAtom, 32, nil)
		return
	}
	b.setMaximized(netWMStateRemove)
	if b.iconic {
		xproto.MapWindow(b.c, b.win)
	}
}

func (b *x11Backend) setFullscreen(on bool) {
	action := uint32(netWMStateRemove)
	if on {
		action = netWMStateAdd
	}
	if !b.shown {
		var d []byte
		if on {
			d = u32s(uint32(b.a.netWMStateFull))
		}
		b.setProp(b.a.netWMState, xproto.AtomAtom, 32, d)
		return
	}
	b.sendRoot(b.a.netWMState, action, uint32(b.a.netWMStateFull), 0, 1)
}

func (b *x11Backend) fullscreen() bool {
	r, err := xproto.GetProperty(b.c, false, b.win, b.a.netWMState, xproto.AtomAtom, 0, 32).Reply()
	if err != nil {
		return false
	}
	for i := 0; i+4 <= len(r.Value); i += 4 {
		if xproto.Atom(uint32(r.Value[i])|uint32(r.Value[i+1])<<8|uint32(r.Value[i+2])<<16|uint32(r.Value[i+3])<<24) == b.a.netWMStateFull {
			return true
		}
	}
	return false
}

// center moves the window to the middle of the root window (the whole X
// screen; a multi-monitor setup centers across all of it).
func (b *x11Backend) center() {
	g, err := xproto.GetGeometry(b.c, xproto.Drawable(b.root)).Reply()
	if err != nil || b.win == 0 {
		return
	}
	x, y := (int32(g.Width)-b.cw)/2, (int32(g.Height)-b.ch)/2
	xproto.ConfigureWindow(b.c, b.win, xproto.ConfigWindowX|xproto.ConfigWindowY, []uint32{uint32(max(x, 0)), uint32(max(y, 0))})
}

// workArea is the first desktop's _NET_WORKAREA, else the whole root window.
func (b *x11Backend) workArea() (Rect, bool) {
	if at, err := xproto.InternAtom(b.c, true, uint16(len("_NET_WORKAREA")), "_NET_WORKAREA").Reply(); err == nil && at.Atom != 0 {
		r, err := xproto.GetProperty(b.c, false, b.root, at.Atom, xproto.AtomCardinal, 0, 4).Reply()
		if err == nil && r.Format == 32 && len(r.Value) >= 16 {
			u := func(i int) int32 {
				return int32(uint32(r.Value[i]) | uint32(r.Value[i+1])<<8 | uint32(r.Value[i+2])<<16 | uint32(r.Value[i+3])<<24)
			}
			if u(8) > 0 && u(12) > 0 {
				return Rect{X: u(0), Y: u(4), W: u(8), H: u(12)}, true
			}
		}
	}
	g, err := xproto.GetGeometry(b.c, xproto.Drawable(b.root)).Reply()
	if err != nil {
		return Rect{}, false
	}
	return Rect{W: int32(g.Width), H: int32(g.Height)}, true
}

func (b *x11Backend) minimize() {
	if b.shown {
		b.sendRoot(b.a.wmChangeState, 3) // IconicState
	}
}

func (b *x11Backend) maximized() bool {
	if !b.shown {
		return b.startMax
	}
	r, err := xproto.GetProperty(b.c, false, b.win, b.a.netWMState, xproto.AtomAtom, 0, 32).Reply()
	if err != nil {
		return false
	}
	v, h := false, false
	for i := 0; i+4 <= len(r.Value); i += 4 {
		switch xproto.Atom(uint32(r.Value[i]) | uint32(r.Value[i+1])<<8 | uint32(r.Value[i+2])<<16 | uint32(r.Value[i+3])<<24) {
		case b.a.netWMStateMaxV:
			v = true
		case b.a.netWMStateMaxH:
			h = true
		}
	}
	return v && h
}

func (b *x11Backend) windowHandle() uintptr { return uintptr(b.win) }

// presentRGBA converts the RGBA frame to the server's pixel format in a buffer
// kept between frames, then sends it.
func (b *x11Backend) presentRGBA(buf []byte, w, h, stride int) {
	b.presentBand(buf, w, h, stride, 0, h)
}

// presentBand is presentRGBA for a frame that differs from the last one only
// in rows y0 to y1; the rest of the kept buffer is still right.
func (b *x11Backend) presentBand(buf []byte, w, h, stride, y0, y1 int) {
	if w <= 0 || h <= 0 || b.win == 0 || len(buf) < (h-1)*stride+w*4 {
		return
	}
	n := w * h * 4
	if cap(b.img) < n {
		b.img = make([]byte, n)
	}
	if b.fw != w || b.fh != h || len(b.img) != n {
		y0, y1 = 0, h
	}
	y0, y1 = max(y0, 0), min(y1, h)
	b.img, b.fw, b.fh = b.img[:n], w, h
	fast := !b.msb && b.rs == 16 && b.gs == 8 && b.bs == 0 &&
		stride%4 == 0 && uintptr(unsafe.Pointer(&buf[0]))%4 == 0 && uintptr(unsafe.Pointer(&b.img[0]))%4 == 0
	for y := y0; y < y1; y++ {
		if fast {
			s := unsafe.Slice((*uint32)(unsafe.Pointer(&buf[y*stride])), w)
			d := unsafe.Slice((*uint32)(unsafe.Pointer(&b.img[y*w*4])), w)
			for x, v := range s { // little-endian: R,G,B,A bytes are A<<24|B<<16|G<<8|R
				d[x] = v&0xFF00FF00 | v>>16&0xFF | v&0xFF<<16
			}
			continue
		}
		s, d := buf[y*stride:y*stride+w*4], b.img[y*w*4:(y+1)*w*4]
		for i := 0; i < len(d); i += 4 {
			v := uint32(s[i])<<b.rs | uint32(s[i+1])<<b.gs | uint32(s[i+2])<<b.bs
			if b.msb {
				d[i], d[i+1], d[i+2], d[i+3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
			} else {
				d[i], d[i+1], d[i+2], d[i+3] = byte(v), byte(v>>8), byte(v>>16), byte(v>>24)
			}
		}
	}
	b.blit(y0, y1)
}

// blit sends rows y0 to y1 of the last frame, in requests under the server's
// size limit.
func (b *x11Backend) blit(y0, y1 int) {
	y0, y1 = max(y0, 0), min(y1, b.fh)
	row := b.fw * 4
	if row == 0 || len(b.img) < b.fh*row {
		return
	}
	per := (b.maxReq - 32) / row
	if per < 1 || b.fw > 0xFFFF {
		return
	}
	for y := y0; y < y1; {
		n := min(per, y1-y, 0xFFFF)
		xproto.PutImage(b.c, xproto.ImageFormatZPixmap, xproto.Drawable(b.win), b.gc,
			uint16(b.fw), uint16(n), 0, int16(y), 0, b.depth, b.img[y*row:(y+n)*row])
		y += n
	}
}

// Event reading.

// fill takes an event from the reader goroutine into q; ok is false once the
// connection is gone.
func (b *x11Backend) fill(q []xgb.Event, ev xgb.Event, ok bool) []xgb.Event {
	if !ok {
		if !b.closed {
			b.closed = true
			b.out = append(b.out, Event{Kind: eventQuit})
		}
		b.evch = nil
		return q
	}
	return append(q, ev)
}

func (b *x11Backend) wait(timeout time.Duration, handle func(Event)) {
	q := b.backlog
	b.backlog = nil
	if len(q) == 0 && timeout > 0 {
		t := time.NewTimer(timeout)
		select {
		case ev, ok := <-b.evch:
			q = b.fill(q, ev, ok)
		case <-b.wakech:
			b.out = append(b.out, Event{Kind: eventOther})
		case <-t.C:
		}
		t.Stop()
	}
	for more := true; more; {
		select {
		case ev, ok := <-b.evch:
			q = b.fill(q, ev, ok)
			more = ok
		case <-b.wakech:
			b.out = append(b.out, Event{Kind: eventOther})
		default:
			more = false
		}
	}
	resized := false
	for i := 0; i < len(q); i++ {
		switch ev := q[i].(type) {
		case xproto.KeyReleaseEvent:
			if i+1 == len(q) && b.evch != nil { // the press of an auto-repeat follows at once
				select {
				case e2, ok := <-b.evch:
					q = b.fill(q, e2, ok)
				case <-time.After(time.Millisecond):
				}
			}
			if i+1 < len(q) {
				if p, ok := q[i+1].(xproto.KeyPressEvent); ok && p.Detail == ev.Detail && p.Time == ev.Time {
					b.keyPress(p, true)
					i++
					continue
				}
			}
			b.keyRelease(ev)
		case xproto.MotionNotifyEvent:
			if i+1 < len(q) {
				if _, ok := q[i+1].(xproto.MotionNotifyEvent); ok {
					continue
				}
			}
			b.lastTime = ev.Time
			if b.dragOutting() {
				b.dragMotion(ev.RootX, ev.RootY)
				continue
			}
			if b.capt {
				cx, cy := b.cw/2, b.ch/2
				if dx, dy := int32(ev.EventX)-cx, int32(ev.EventY)-cy; dx != 0 || dy != 0 {
					xproto.WarpPointer(b.c, 0, b.win, 0, 0, 0, 0, int16(cx), int16(cy))
					b.out = append(b.out, Event{Kind: EventMouseMove, X: cx, Y: cy, DX: dx, DY: dy})
				}
				continue
			}
			b.out = append(b.out, Event{Kind: EventMouseMove, X: int32(ev.EventX), Y: int32(ev.EventY)})
		case xproto.ConfigureNotifyEvent:
			if ev.Window == b.win && (int32(ev.Width) != b.cw || int32(ev.Height) != b.ch) {
				b.cw, b.ch = int32(ev.Width), int32(ev.Height)
				resized = true
			}
		case xproto.PropertyNotifyEvent:
			if ev.Window == b.root && ev.Atom == b.a.resourceManager { // xrdb or a settings daemon changed Xft.dpi
				if b.refreshDPI() {
					resized = true
				}
			} else {
				b.process(ev)
			}
		default:
			b.process(ev)
		}
	}
	if resized {
		b.out = append(b.out, Event{Kind: eventResize})
	}
	out := b.out
	b.out = nil
	for _, e := range out {
		handle(e)
	}
}

func (b *x11Backend) process(ev xgb.Event) {
	switch ev := ev.(type) {
	case xproto.FocusInEvent:
		if ev.Event == b.win && ev.Mode != 1 {
			b.winFocus = true
			b.ximFocus()
		}
	case xproto.FocusOutEvent:
		if ev.Event == b.win && ev.Mode != 1 { // 1: NotifyGrab
			b.winFocus = false
			b.ximFocus()
			b.out = append(b.out, Event{Kind: EventFocusLost})
		}
	case xproto.ExposeEvent:
		if ev.Window == b.win {
			b.blit(int(ev.Y), int(ev.Y)+int(ev.Height))
		}
	case xproto.MapNotifyEvent:
		if ev.Window == b.win {
			b.iconic = false
		}
	case xproto.UnmapNotifyEvent:
		if ev.Window == b.win && b.shown {
			b.iconic = true
		}
	case xproto.MappingNotifyEvent:
		if ev.Request == xproto.MappingKeyboard {
			b.loadKeymap(xproto.Setup(b.c))
		}
	case xproto.KeyPressEvent:
		if b.dragOutting() {
			if e, ok := b.keyEvent(ev.Detail, ev.State, true); ok && e.Key == scEscape {
				b.dragCancel()
			}
			return
		}
		b.keyPress(ev, false)
	case xproto.ButtonPressEvent:
		b.lastTime = ev.Time
		b.buttonPress(ev)
	case xproto.ButtonReleaseEvent:
		b.lastTime = ev.Time
		if b.dragOutting() {
			if ev.Detail == 1 {
				b.dragRelease()
			}
			return
		}
		if btn := xButton(ev.Detail); btn != 0 {
			b.out = append(b.out, Event{Kind: EventMouseUp, X: int32(ev.EventX), Y: int32(ev.EventY), Button: btn})
		}
	case xproto.ClientMessageEvent:
		b.clientMessage(ev)
	case xproto.SelectionRequestEvent:
		b.selectionRequest(ev)
	case xproto.SelectionClearEvent:
		switch ev.Selection {
		case b.a.clipboard:
			b.clipOwn, b.clipText, b.clipPNG = false, "", nil
		case xproto.AtomPrimary:
			b.primOwn, b.primText = false, ""
		}
	case xproto.SelectionNotifyEvent: // a drop's data (the clipboard's are read in convert)
		if ev.Selection == b.a.xdndSelection {
			b.dropData(ev)
		}
	}
}

// xButton is the ui button number of an X one (1 left, 2 middle, 3 right, 4
// and 5 the back and forward buttons), or 0 for none, wheel included.
func xButton(d xproto.Button) uint8 {
	switch d {
	case 1, 2, 3:
		return uint8(d)
	case 8:
		return 4
	case 9:
		return 5
	}
	return 0
}

// clickCount counts presses of one button close in time and place.
func (b *x11Backend) clickCount(btn uint8, x, y int32, t time.Time) uint8 {
	near := abs32(x-b.lastX) <= 4 && abs32(y-b.lastY) <= 4
	if btn == b.lastBtn && near && t.Sub(b.lastAt) <= 400*time.Millisecond {
		b.nClicks = min(b.nClicks+1, 255)
	} else {
		b.nClicks = 1
	}
	b.lastBtn, b.lastAt, b.lastX, b.lastY = btn, t, x, y
	return b.nClicks
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func (b *x11Backend) buttonPress(ev xproto.ButtonPressEvent) {
	x, y := int32(ev.EventX), int32(ev.EventY)
	switch ev.Detail {
	case 4, 5: // wheel up, down
		w := int32(1)
		if ev.Detail == 5 {
			w = -1
		}
		b.out = append(b.out, Event{Kind: EventWheel, Wheel: w})
		return
	case 6, 7: // horizontal wheel: left, right
		w := int32(-1)
		if ev.Detail == 7 {
			w = 1
		}
		b.out = append(b.out, Event{Kind: EventWheelX, Wheel: w})
		return
	}
	btn := xButton(ev.Detail)
	if btn == 0 {
		return
	}
	clicks := b.clickCount(btn, x, y, time.Now())
	if btn == 1 && b.opts.hitTest != nil {
		if v := b.opts.hitTest(x, y); v != HitNormal && b.windowHit(v, ev, clicks) {
			return
		}
	}
	b.out = append(b.out, Event{Kind: EventMouseDown, X: x, Y: y, Button: btn, Clicks: clicks})
}

// windowHit lets the window manager move or size the window for a press on a
// HitTest region; it reports whether the press was taken.
func (b *x11Backend) windowHit(v HitRegion, ev xproto.ButtonPressEvent, clicks uint8) bool {
	if v < HitDrag || v > HitResizeLeft {
		return false
	}
	if v >= HitResizeTopLeft && b.maximized() {
		return false
	}
	if v == HitDrag && clicks == 2 { // double-click on the caption
		b.setMaximized(netWMStateToggle)
		return true
	}
	dir := uint32(8) // _NET_WM_MOVERESIZE_MOVE
	if v >= HitResizeTopLeft {
		dir = uint32(v - HitResizeTopLeft) // the ui order is EWMH's: top-left, top, ... left
	}
	xproto.UngrabPointer(b.c, 0) // the window manager grabs the pointer itself
	b.sendRoot(b.a.netWMMoveResize, uint32(ev.RootX), uint32(ev.RootY), dir, 1, 1)
	return true
}

// scrollLock reports whether the Scroll Lock LED is lit. Scroll Lock is in no
// modifier mask on most keymaps, so the LED is the state to read (the third
// LED, bit 2).
func (b *x11Backend) scrollLock() bool {
	if b.c == nil {
		return b.scrollTest
	}
	r, err := xproto.GetKeyboardControl(b.c).Reply()
	return err == nil && r.LedMask&xLEDScroll != 0
}

const xLEDScroll = 1 << 2

func (b *x11Backend) keyEvent(code xproto.Keycode, state uint16, down bool) (Event, bool) {
	sc := int32(0)
	if code >= 8 {
		sc = int32(evdevToHID[code-8])
	}
	if sc == 0 {
		return Event{}, false
	}
	ctrl, shift, alt := state&xControl != 0, state&xShift != 0, state&xMod1 != 0
	switch sc { // the modifier's own state follows the key
	case 224, 228:
		ctrl = down
	case 225, 229:
		shift = down
	case 226, 230:
		alt = down
	}
	scroll := b.scrollLock()
	if !down {
		return Event{Kind: EventKeyUp, Key: sc, Alt: alt, Caps: state&xLock != 0, Num: state&xMod2 != 0, Scroll: scroll}, true
	}
	return Event{Kind: EventKey, Key: sc, Ctrl: ctrl, Shift: shift, Alt: alt, Caps: state&xLock != 0, Num: state&xMod2 != 0, Scroll: scroll}, true
}

func (b *x11Backend) keyPress(ev xproto.KeyPressEvent, repeat bool) {
	b.lastTime = ev.Time
	if e, ok := b.keyEvent(ev.Detail, ev.State, true); ok {
		e.Repeat = repeat
		b.out = append(b.out, e)
	}
	if b.xim != nil && b.xim.key(ev, true) {
		return // the input method makes the text, or hands the key back
	}
	b.keyText(ev)
}

// keyText makes the text a key press types, from the keymap and the dead keys.
func (b *x11Backend) keyText(ev xproto.KeyPressEvent) {
	if ev.State&(xControl|xMod1|xMod4) != 0 || int(ev.Detail) < int(b.minKey) || b.perKey == 0 {
		return
	}
	i := (int(ev.Detail) - int(b.minKey)) * b.perKey
	if i+b.perKey > len(b.keymap) {
		return
	}
	row := b.keymap[i : i+b.perKey]
	r := keyRune(row, ev.State)
	if r < 0x20 || r == 0x7f {
		r = 0
	}
	if txt, took := b.comp.feed(keySym(row, ev.State), r); took {
		if txt != "" {
			b.out = append(b.out, Event{Kind: EventText, Text: txt})
		}
		return
	}
	if r != 0 {
		b.out = append(b.out, Event{Kind: EventText, Text: string(r)})
	}
}

func (b *x11Backend) keyRelease(ev xproto.KeyReleaseEvent) {
	b.lastTime = ev.Time
	if b.xim != nil {
		b.xim.key(xproto.KeyPressEvent(ev), false)
	}
	if e, ok := b.keyEvent(ev.Detail, ev.State, false); ok {
		b.out = append(b.out, e)
	}
}

func (b *x11Backend) clientMessage(ev xproto.ClientMessageEvent) {
	d := ev.Data.Data32
	switch ev.Type {
	case b.a.ximXConnect, b.a.ximProtocol, b.a.ximMoreData:
		b.ximMessage(ev)
	case b.a.wmProtocols:
		switch xproto.Atom(d[0]) {
		case b.a.wmDeleteWindow:
			b.out = append(b.out, Event{Kind: eventCloseRequest})
		case b.a.netWMPing: // answer so the window manager sees we are alive
			ev.Window = b.root
			xproto.SendEvent(b.c, false, b.root,
				xproto.EventMaskSubstructureNotify|xproto.EventMaskSubstructureRedirect, string(ev.Bytes()))
		}
	case b.a.xdndStatus:
		b.dragStatus(d)
	case b.a.xdndFinished:
		b.dragFinished(d)
	case b.a.xdndEnter:
		b.dndSource, b.dndVer, b.dndOK = xproto.Window(d[0]), d[1]>>24, false
		types := []uint32{d[2], d[3], d[4]}
		if d[1]&1 != 0 { // more than three types: they are in a property of the source
			if r, err := xproto.GetProperty(b.c, false, b.dndSource, b.a.xdndTypeList, xproto.AtomAtom, 0, 1024).Reply(); err == nil {
				types = types[:0]
				for i := 0; i+4 <= len(r.Value); i += 4 {
					types = append(types, uint32(r.Value[i])|uint32(r.Value[i+1])<<8|uint32(r.Value[i+2])<<16|uint32(r.Value[i+3])<<24)
				}
			}
		}
		b.dndAtom, b.dndKind = 0, 0
		for _, t := range types { // a file list wins over text
			switch xproto.Atom(t) {
			case b.a.uriList:
				b.dndAtom, b.dndKind = b.a.uriList, DropFiles|DropText // a link is text, known only at the drop
			case b.a.plainUTF8:
				if b.dndKind&DropFiles == 0 {
					b.dndAtom, b.dndKind = b.a.plainUTF8, DropText
				}
			case b.a.plainText:
				if b.dndAtom == 0 {
					b.dndAtom, b.dndKind = b.a.plainText, DropText
				}
			}
		}
		b.dndOK = b.dndAtom != 0
		b.dndEff = DropCopy
	case b.a.xdndPosition:
		accept := uint32(0)
		act := uint32(0)
		if b.dndOK && b.dndEff != dropNone {
			accept, act = 1, b.dndAction()
		}
		b.sendTo(xproto.Window(d[0]), b.a.xdndStatus, uint32(b.win), accept, 0, 0, act)
		if b.dndOK { // d[2] is the pointer in root coordinates
			if r, err := xproto.TranslateCoordinates(b.c, b.root, b.win, int16(d[2]>>16), int16(d[2])).Reply(); err == nil {
				b.dndX, b.dndY = int32(r.DstX), int32(r.DstY)
				b.out = append(b.out, Event{Kind: eventDragOver, drop: b.dndKind, X: b.dndX, Y: b.dndY})
			}
		}
	case b.a.xdndLeave:
		if b.dndOK {
			b.out = append(b.out, Event{Kind: eventDragLeave})
		}
		b.dndOK = false
	case b.a.xdndDrop:
		src := xproto.Window(d[0])
		if !b.dndOK {
			b.sendTo(src, b.a.xdndFinished, uint32(b.win), 0, 0)
			return
		}
		t := xproto.Timestamp(0)
		if b.dndVer >= 1 {
			t = xproto.Timestamp(d[2])
		}
		xproto.ConvertSelection(b.c, b.win, b.a.xdndSelection, b.dndAtom, b.a.selProp, t)
	}
}

// dropData handles the data of a drop: file:// URIs, one per file.
func (b *x11Backend) dropData(ev xproto.SelectionNotifyEvent) {
	ok := uint32(0)
	if ev.Property != 0 {
		data, _ := b.readProp(b.win, ev.Property)
		if b.dndKind == DropText {
			if t := strings.ToValidUTF8(string(data), "\uFFFD"); t != "" {
				b.out = append(b.out, Event{Kind: EventDropText, X: b.dndX, Y: b.dndY, Text: t})
				ok = 1
			}
			data = nil
		}
		var files []string
		for _, l := range strings.Split(string(data), "\n") {
			l = strings.TrimSpace(l)
			rest, isFile := strings.CutPrefix(l, "file://")
			if !isFile {
				continue
			}
			if i := strings.IndexByte(rest, '/'); i > 0 { // a host name
				rest = rest[i:]
			}
			if p, err := url.PathUnescape(rest); err == nil && p != "" {
				files = append(files, p)
				ok = 1
			}
		}
		if len(files) > 0 {
			b.out = append(b.out, Event{Kind: EventDropFile, X: b.dndX, Y: b.dndY, Files: files})
		} else if t := webURIs(string(data)); t != "" { // a browser's link or image: its address, as text
			b.out = append(b.out, Event{Kind: EventDropText, X: b.dndX, Y: b.dndY, Text: t})
			ok = 1
		}
	}
	act := uint32(0)
	if ok != 0 {
		act = b.dndAction()
	}
	b.sendTo(b.dndSource, b.a.xdndFinished, uint32(b.win), ok, act)
	b.dndOK = false
}

// readProp reads and deletes a property in full.
func (b *x11Backend) readProp(w xproto.Window, prop xproto.Atom) (data []byte, typ xproto.Atom) {
	for off := uint32(0); len(data) < 256<<20; {
		r, err := xproto.GetProperty(b.c, true, w, prop, xproto.GetPropertyTypeAny, off, 1<<18).Reply()
		if err != nil || r.Format == 0 {
			return data, typ
		}
		typ = r.Type
		data = append(data, r.Value...)
		off += uint32(len(r.Value)) / 4
		if r.BytesAfter == 0 {
			break
		}
	}
	return data, typ
}

// Clipboard.

var _ primarySel = (*x11Backend)(nil)

func (b *x11Backend) setClipboard(s string) {
	if b.win == 0 {
		return
	}
	b.clipText, b.clipPNG, b.clipOwn = s, nil, true
	xproto.SetSelectionOwner(b.c, b.win, b.a.clipboard, b.lastTime)
}

func (b *x11Backend) selectionRequest(ev xproto.SelectionRequestEvent) {
	if ev.Selection == b.a.xdndSelection {
		b.serveDrag(ev)
		return
	}
	prop := ev.Property
	if prop == 0 { // an old client: the target names the property
		prop = ev.Target
	}
	text, ok := b.clipText, b.clipOwn && ev.Selection == b.a.clipboard
	if ev.Selection == xproto.AtomPrimary {
		text, ok = b.primText, b.primOwn
	}
	img := ev.Selection == b.a.clipboard && b.clipPNG != nil
	if ok {
		switch ev.Target {
		case b.a.targets:
			if img {
				b.setPropOn(ev.Requestor, prop, xproto.AtomAtom, 32, u32s(uint32(b.a.targets), uint32(b.a.timestamp), uint32(b.a.imagePNG)))
				break
			}
			b.setPropOn(ev.Requestor, prop, xproto.AtomAtom, 32, u32s(uint32(b.a.targets), uint32(b.a.timestamp),
				uint32(b.a.utf8), uint32(b.a.plainUTF8), uint32(b.a.text), xproto.AtomString, uint32(b.a.plainText)))
		case b.a.imagePNG:
			if !img {
				ok = false
				break
			}
			b.setPropOn(ev.Requestor, prop, b.a.imagePNG, 8, b.clipPNG)
		case b.a.timestamp:
			b.setPropOn(ev.Requestor, prop, xproto.AtomInteger, 32, u32s(uint32(b.lastTime)))
		case b.a.utf8, b.a.plainUTF8, b.a.text:
			if img {
				ok = false
				break
			}
			b.setPropOn(ev.Requestor, prop, b.a.utf8, 8, []byte(text))
		case xproto.AtomString, b.a.plainText:
			if img {
				ok = false
				break
			}
			l1 := make([]byte, 0, len(text))
			for _, r := range text {
				if r > 0xFF {
					r = '?'
				}
				l1 = append(l1, byte(r))
			}
			b.setPropOn(ev.Requestor, prop, xproto.AtomString, 8, l1)
		default:
			ok = false
		}
	}
	n := xproto.SelectionNotifyEvent{Time: ev.Time, Requestor: ev.Requestor, Selection: ev.Selection, Target: ev.Target}
	if ok {
		n.Property = prop
	}
	xproto.SendEvent(b.c, false, ev.Requestor, 0, string(n.Bytes()))
}

func (b *x11Backend) clipboard() string {
	if b.win == 0 {
		return ""
	}
	if b.clipOwn {
		return b.clipText
	}
	return b.fetch(b.a.clipboard)
}

// setPrimary and primary are the PRIMARY selection: what is selected, pasted
// by a middle click.
func (b *x11Backend) setPrimary(s string) {
	if b.win == 0 {
		return
	}
	b.primText, b.primOwn = s, true
	xproto.SetSelectionOwner(b.c, b.win, xproto.AtomPrimary, b.lastTime)
}

func (b *x11Backend) primary() string {
	if b.win == 0 {
		return ""
	}
	if b.primOwn {
		return b.primText
	}
	return b.fetch(xproto.AtomPrimary)
}

// fetch is the text of selection sel from its owner.
func (b *x11Backend) fetch(sel xproto.Atom) string {
	for _, target := range []xproto.Atom{b.a.utf8, xproto.AtomString} {
		if s, ok := b.convert(sel, target); ok {
			if target == xproto.AtomString { // Latin-1
				r := make([]rune, len(s))
				for i := range s {
					r[i] = rune(s[i])
				}
				return string(r)
			}
			return string(s)
		}
	}
	return ""
}

// waitEvent reads events until one matches, up to the deadline; the others
// are kept for wait.
func (b *x11Backend) waitEvent(deadline <-chan time.Time, match func(xgb.Event) bool) (xgb.Event, bool) {
	for b.evch != nil {
		select {
		case ev, ok := <-b.evch:
			if !ok {
				b.evch = nil
				b.closed = true
				b.out = append(b.out, Event{Kind: eventQuit})
				return nil, false
			}
			if match(ev) {
				return ev, true
			}
			b.backlog = append(b.backlog, ev)
		case <-deadline:
			return nil, false
		}
	}
	return nil, false
}

// convert asks the clipboard's owner for it as target, waiting up to a second
// (and through an INCR transfer).
func (b *x11Backend) convert(sel, target xproto.Atom) ([]byte, bool) {
	t := time.NewTimer(time.Second)
	defer t.Stop()
	xproto.DeleteProperty(b.c, b.win, b.a.selProp)
	xproto.ConvertSelection(b.c, b.win, sel, target, b.a.selProp, b.lastTime)
	ev, ok := b.waitEvent(t.C, func(e xgb.Event) bool {
		n, ok := e.(xproto.SelectionNotifyEvent)
		return ok && n.Selection == sel && n.Requestor == b.win
	})
	if !ok || ev.(xproto.SelectionNotifyEvent).Property == 0 {
		return nil, false
	}
	data, typ := b.readProp(b.win, b.a.selProp)
	if typ != b.a.incr {
		return data, true
	}
	data = nil // INCR: the owner sends pieces, an empty one ends it
	for {
		_, ok := b.waitEvent(t.C, func(e xgb.Event) bool {
			p, ok := e.(xproto.PropertyNotifyEvent)
			return ok && p.Window == b.win && p.Atom == b.a.selProp && p.State == xproto.PropertyNewValue
		})
		if !ok {
			return nil, false
		}
		piece, _ := b.readProp(b.win, b.a.selProp)
		if len(piece) == 0 {
			return data, true
		}
		data = append(data, piece...)
		if len(data) > 256<<20 {
			return nil, false
		}
	}
}

func (b *x11Backend) setTray(t *Tray, post func(func())) bool { return sniSet(&b.tray, t, post) }

func (b *x11Backend) notify(n Notification, post func(func()), failed func()) bool {
	return dbusNotify(n, post, failed)
}

// hide takes the window off the screen and the taskbar.
func (b *x11Backend) hide() {
	b.shown = false
	xproto.UnmapWindow(b.c, b.win)
}

// dndAction is the XDND action for the effect the application asked for.
func (b *x11Backend) dndAction() uint32 {
	if b.dndEff == DropMove {
		return uint32(b.a.xdndActionMove)
	}
	return uint32(b.a.xdndActionCopy)
}

// setDropEffect records what a drop over the window would do.
func (b *x11Backend) setDropEffect(e DropEffect) { b.dndEff = e }
