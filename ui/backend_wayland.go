//go:build linux

package ui

// The native Wayland driver: a window, input and the text clipboard over the
// Wayland protocol, spoken by hand on the compositor's unix socket (standard
// library and golang.org/x/sys/unix only: no cgo and no libwayland). Frames
// are drawn by the software painter and shared as wl_shm buffers.
//
// Coordinates: window units are device pixels, as with the X11 backend. The
// compositor works in logical pixels; the driver sets an integer buffer scale
// from the output the window is on and reports it as the DPI scale, so
// size gives logical size times scale for both the window and the frame. With
// wp_fractional_scale and wp_viewporter the scale is the compositor's
// preferred one (in 120ths), the buffer scale stays 1 and a viewport maps the
// frame to the logical size.
//
// Limits: no input method (key presses make text straight from the keymap;
// dead keys and Compose use the built-in Latin composer shared with X11), no
// horizontal wheel, no raise (Wayland offers a client no way to take focus),
// and no minimized-state query. Without the xdg-decoration protocol (GNOME's
// and WSLg's compositors have none) the app draws a framed window's title bar
// itself (see csd.go). The clipboard is
// text only, and is lost when the window closes.

import (
	"errors"
	"fmt"
	"image"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/sys/unix"
)

// Requests and events of the interfaces the driver uses, by opcode.
const (
	wlDisplaySync        = 0
	wlDisplayGetRegistry = 1

	wlSurfaceAttach   = 1
	wlSurfaceDamage   = 2
	wlSurfaceCommit   = 6
	wlSurfaceSetScale = 8

	wlShmCreatePool       = 0
	wlPoolCreateBuffer    = 0
	wlPoolDestroy         = 1
	wlBufferDestroy       = 0
	wlShmFormatARGB8888   = 0
	wlShmFormatXRGB8888   = 1
	wlSeatGetPointer      = 0
	wlSeatGetKeyboard     = 1
	wlPointerSetCursor    = 0
	wlPointerRelease      = 1
	wlKeyboardRelease     = 0
	wlDDMCreateSource     = 0
	wlDDMGetDevice        = 1
	wlSourceOffer         = 0
	wlSourceDestroy       = 1
	wlDeviceSetSelection  = 1
	wlOfferAccept         = 0
	wlOfferReceive        = 1
	wlOfferDestroy        = 2
	wlOfferFinish         = 3
	wlOfferSetActions     = 4
	wlViewporterGet       = 1
	wlViewportDestination = 2
	wlFracScaleGet        = 1
	xdgWMGetSurface       = 2
	xdgWMPong             = 3
	xdgSurfaceGetToplevel = 1
	xdgSurfaceGeometry    = 3
	xdgSurfaceAck         = 4
	xdgTopSetTitle        = 2
	xdgTopSetAppID        = 3
	xdgTopSetFullscreen   = 11
	xdgTopUnsetFullscreen = 12
	xdgTopMove            = 5
	xdgTopResize          = 6
	xdgTopSetMinSize      = 8
	xdgTopSetMaximized    = 9
	xdgTopUnsetMaximized  = 10
	xdgTopSetMinimized    = 13
	// xdg-session-management-v1 (staging); opcodes follow the protocol's
	// listing order. The session manager's get_session is 1; a session's
	// restore_toplevel is 3.
	xdgSessGet             = 1
	xdgSessRestoreToplevel = 3
	xdgSessLaunch          = 1
	// xdg-activation-v1: the manager's get_activation_token is 1 and
	// activate is 2; a token's set_serial, set_surface, commit and destroy
	// are 0, 2, 3 and 4.
	xdgActGetToken        = 1
	xdgActActivate        = 2
	xdgActTokenSetSerial  = 0
	xdgActTokenSetSurface = 2
	xdgActTokenCommit     = 3
	xdgActTokenDestroy    = 4
	// xdg-toplevel-icon-v1: the manager's create_icon and set_icon are 1
	// and 2, its icon_size event is 0; an icon's set_name, add_buffer and
	// destroy are 1, 2 and 0.
	xdgIconCreate     = 1
	xdgIconSet        = 2
	xdgIconDestroy    = 0
	xdgIconAddBuffer  = 2
	xdgDecoSetMode    = 1
	xdgDecoClientSide = 1
	xdgDecoServerSide = 2
	shapeManagerGet   = 1
	shapeSet          = 1

	xdgStateMaximized  = 1
	xdgStateFullscreen = 2
	wlBtnLeft          = 0x110
)

// Names of the cursor-shape protocol's shapes the toolkit's cursors map to.
var wlCursorShapes = [...]uint32{CursorArrow: 1, CursorResizeH: 26, CursorResizeV: 27, CursorHand: 4}

// wlResizeEdges maps HitResizeTopLeft to HitResizeLeft to xdg_toplevel edges.
var wlResizeEdges = [...]uint32{5, 1, 9, 8, 10, 2, 6, 4}

// wlBuffer is a shared-memory buffer and its mapping.
type wlBuffer struct {
	id          uint32
	w, h        int
	data        []byte
	busy, stale bool   // the compositor holds it; destroy it on release
	seq         uint64 // the frame its pixels show; 0 until one is drawn
}

type wlOutput struct {
	id, name uint32
	scale    int32
	entered  bool // the window is on it
}

type wlOffer struct {
	id      uint32
	mimes   []string
	primary bool // an offer of the primary selection, with its own opcodes
}

// clickCounter counts presses of one button close in time and place.
type clickCounter struct {
	btn     uint8
	at      time.Time
	x, y, n int32
}

func (c *clickCounter) count(btn uint8, x, y int32, t time.Time) uint8 {
	near := abs32(x-c.x) <= 4 && abs32(y-c.y) <= 4
	if btn == c.btn && near && t.Sub(c.at) <= 400*time.Millisecond {
		c.n = min(c.n+1, 255)
	} else {
		c.n = 1
	}
	c.btn, c.at, c.x, c.y = btn, t, x, y
	return uint8(c.n)
}

// waylandBackend is one top-level window.
type waylandBackend struct {
	tray *sni // the notification-area icon, or nil
	conn *wlConn
	// dial connects to the compositor; nil is wlDial. Tests set it.
	dial   func() (*wlConn, error)
	opts   windowOpts
	atStop func() // leaves the accessibility bus
	csd    bool   // the app draws the title bar: the compositor offers no decorations

	mu   sync.Mutex // guards efd and live against wake from another goroutine
	efd  int        // eventfd: wake writes it
	live bool

	// Globals and the objects made from them (0 for none).
	registry, compositor, shm, wm, seat, ddm, decoMgr, shapeMgr, sessionMgr, actMgr, iconMgr uint32
	iconSizes                                                                                []int // the icon sizes the compositor prefers; empty for its default
	compVer                                                                                  uint32
	outputs                                                                                  []*wlOutput

	// Mouse capture: pointer constraints plus relative pointer motion.
	constraints, relMgr, lock, rel uint32
	capt                           bool

	surface, xsurf, top, pointer, keyboard, dataDev, shapeDev uint32

	// Fractional scale: with both globals the surface gets a viewport and the
	// compositor's preferred scale, in 120ths; the buffer scale stays 1.
	fracMgr, viewporter, viewport, fracObj uint32
	frac                                   int32
	ddmVer                                 uint32
	drag                                   *wlOffer   // the offer of a drag over the window
	dragEff                                DropEffect // the action last offered for it
	dragSer                                uint32
	dragSrc                                uint32   // the data source of a drag out of this window
	dragData                               DragData // what it carries
	dragIcon                               uint32   // the drag's icon surface, 0 for none
	dragIconBuf                            *wlBuffer
	dragX, dragY                           int32    // where the drag is over the window
	comp                                   composer // a dead-key or Compose sequence in progress

	lw, lh         int32     // the window's logical size
	scale          int32     // applied buffer scale
	setScale       int32     // the scale the surface was last given
	normW, normH   int32     // the size before maximizing
	edge           HitRegion // HitResize* under the pointer, else 0
	pendW          int32     // from xdg_toplevel.configure, applied by xdg_surface.configure
	pendH          int32
	pendMax        bool
	pendFull, full bool
	max            bool
	configured     bool
	shown          bool
	resized        bool

	bufs []*wlBuffer
	fseq uint64     // frames presented, shown or not
	hist [16][2]int // the rows each recent frame changed, by fseq%16

	out     []Event
	quit    bool   // eventQuit was queued
	serial  uint32 // latest input serial, for the clipboard
	ptrIn   bool
	ptrSer  uint32 // serial of the pointer's enter, for set_cursor
	btnSer  uint32
	px, py  int32      // pointer, device pixels
	axisAcc [2]float64 // unreported wheel travel: vertical, horizontal
	clicks  clickCounter

	cursor     Cursor
	hideCur    bool // SetCursorVisible(false)
	curSurf    uint32
	curBufs    map[Cursor]*wlBuffer
	curBufMul  int32 // the scale curBufs were drawn at
	syms       map[uint32][]uint32
	mods       uint32
	scrollMask uint32 // the modifier bit that Scroll Lock sets
	group      uint32
	repKey     uint32 // the key being repeated, or 0
	repNext    time.Time
	rate       int32
	delay      time.Duration
	clipText   string
	clipPNG    []byte // an image held instead of the text, as PNG
	clipOwn    bool
	ti         wlTextInput
	pri        wlPrimary
	source     uint32
	offers     map[uint32]*wlOffer
	sel        *wlOffer
}

// restoreSession asks the compositor, before the first commit, to place the
// window where the saved session had it. Without the global it does nothing.
func (b *waylandBackend) restoreSession() {
	if b.sessionMgr == 0 {
		return
	}
	c := b.conn
	sess := c.newID(func(op uint16, d *wlDecoder) {
		if op == 0 { // created(session_id)
			if id := d.str(); id != "" && b.opts.onSession != nil {
				b.opts.onSession(id)
			}
		}
	})
	var id any = []byte(nil) // a null string starts a new session
	if b.opts.session != "" {
		id = b.opts.session
	}
	c.send(b.sessionMgr, xdgSessGet, sess, uint32(xdgSessLaunch), id)
	c.send(sess, xdgSessRestoreToplevel, c.newID(nil), b.top, "main")
}

func (b *waylandBackend) open(o windowOpts) (err error) {
	defer func() {
		if err != nil {
			b.close()
		}
	}()
	b.opts = o
	b.atStop = startAtspi(o.a11y, o.title)
	b.lw, b.lh, b.scale, b.setScale = o.size.W, o.size.H, 1, 1
	b.rate, b.delay = 25, 600*time.Millisecond // until wl_keyboard.repeat_info
	b.offers = map[uint32]*wlOffer{}
	b.syms = usLayout
	dial := b.dial
	if dial == nil {
		dial = wlDial
	}
	if b.conn, err = dial(); err != nil {
		return err
	}
	c := b.conn
	efd, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.efd = efd
	b.mu.Unlock()

	c.objs[1] = b.displayEvent
	b.registry = c.newID(b.registryEvent)
	c.send(1, wlDisplayGetRegistry, b.registry)
	if err := b.roundtrip(); err != nil {
		return err
	}
	if b.compositor == 0 || b.shm == 0 || b.wm == 0 {
		return errors.New("ui: the Wayland compositor lacks wl_compositor, wl_shm or xdg_wm_base")
	}
	if b.iconMgr != 0 { // the manager's icon_size events follow its bind
		if err := b.roundtrip(); err != nil {
			return err
		}
	}

	if b.decoMgr == 0 && !o.borderless && o.capH > 0 { // no frame from the compositor: the app draws a title bar
		b.csd = true
		b.lh += o.capH
		o.minSize.H += o.capH
	}

	b.surface = c.newID(b.surfaceEvent)
	c.send(b.compositor, 0, b.surface)
	if b.fracMgr != 0 && b.viewporter != 0 {
		b.viewport = c.newID(nil)
		c.send(b.viewporter, wlViewporterGet, b.viewport, b.surface)
		b.fracObj = c.newID(b.fracScaleEvent)
		c.send(b.fracMgr, wlFracScaleGet, b.fracObj, b.surface)
	}
	b.xsurf = c.newID(b.xdgSurfaceEvent)
	c.send(b.wm, xdgWMGetSurface, b.xsurf, b.surface)
	b.top = c.newID(b.toplevelEvent)
	c.send(b.xsurf, xdgSurfaceGetToplevel, b.top)
	b.setTitle(o.title)
	appID := o.appID
	if appID == "" {
		appID = filepath.Base(os.Args[0])
	}
	c.send(b.top, xdgTopSetAppID, appID)
	b.setIcon(o.icon)
	c.send(b.top, xdgTopSetMinSize, o.minSize.W, o.minSize.H)
	if b.decoMgr != 0 {
		deco := c.newID(nil)
		c.send(b.decoMgr, 1, deco, b.top)
		mode := uint32(xdgDecoServerSide)
		if o.borderless {
			mode = xdgDecoClientSide
		}
		c.send(deco, xdgDecoSetMode, mode)
	}
	b.restoreSession()
	if b.seat != 0 && b.ddm != 0 {
		b.dataDev = c.newID(b.dataDeviceEvent)
		c.send(b.ddm, wlDDMGetDevice, b.dataDev, b.seat)
	}
	b.initPrimary()
	b.initTextInput()
	if o.maximized {
		c.send(b.top, xdgTopSetMaximized)
	}
	c.send(b.surface, wlSurfaceCommit) // the first commit asks for the first configure
	if err := b.roundtrip(); err != nil {
		return err
	}
	for deadline := time.Now().Add(3 * time.Second); !b.configured; {
		if time.Now().After(deadline) {
			return errors.New("ui: the Wayland compositor sent no configure")
		}
		if err := b.pump(time.Until(deadline)); err != nil {
			return err
		}
	}
	if err := b.roundtrip(); err != nil { // the keymap follows get_keyboard
		return err
	}
	b.updateScale()
	b.resized = false
	b.mu.Lock()
	b.live = true
	b.mu.Unlock()
	return nil
}

// pump flushes requests, then waits up to timeout for the compositor and
// dispatches what arrived.
func (b *waylandBackend) pump(timeout time.Duration) error {
	b.conn.flush()
	fds := []unix.PollFd{{Fd: int32(b.conn.fd), Events: unix.POLLIN}}
	if b.conn.err == nil {
		if _, err := unix.Poll(fds, pollMillis(timeout)); err == nil && fds[0].Revents != 0 {
			b.conn.fill()
		}
	}
	b.conn.dispatch()
	return b.conn.err
}

// pollMillis is d in whole milliseconds, rounded up, for unix.Poll.
func pollMillis(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int((d + time.Millisecond - 1) / time.Millisecond)
}

// roundtrip returns once the compositor has handled every request so far.
func (b *waylandBackend) roundtrip() error {
	done := false
	cb := b.conn.newID(func(uint16, *wlDecoder) { done = true })
	b.conn.send(1, wlDisplaySync, cb)
	deadline := time.Now().Add(3 * time.Second)
	for !done {
		if time.Now().After(deadline) {
			return errors.New("ui: the Wayland compositor is not responding")
		}
		if err := b.pump(time.Until(deadline)); err != nil {
			return err
		}
	}
	return nil
}

func (b *waylandBackend) close() {
	if b.atStop != nil {
		b.atStop()
	}
	sniSet(&b.tray, nil, nil)
	b.mu.Lock()
	b.live = false
	if b.efd > 0 {
		_ = unix.Close(b.efd)
		b.efd = 0
	}
	b.mu.Unlock()
	for _, bf := range b.bufs {
		_ = unix.Munmap(bf.data)
	}
	for _, bf := range b.curBufs {
		_ = unix.Munmap(bf.data)
	}
	b.bufs, b.curBufs = nil, nil
	if b.conn != nil {
		b.conn.close()
		b.conn = nil
	}
	b.shown, b.clipOwn, b.pri.own = false, false, false
}

func (b *waylandBackend) size() (winW, winH, pixW, pixH int32, dpi float64) {
	w, h := b.dev(b.lw), b.dev(b.lh)
	return w, h, w, h, float64(b.scale120()) / 120
}

// scale120 is the device pixels per logical pixel, in 120ths.
func (b *waylandBackend) scale120() int32 {
	switch {
	case b.viewport == 0:
		return b.scale * 120
	case b.frac > 0:
		return b.frac
	}
	return 120
}

// dev converts logical pixels to device pixels.
func (b *waylandBackend) dev(l int32) int32 {
	return int32((int64(l)*int64(b.scale120()) + 60) / 120)
}

// bufScale is the integer scale of the cursor surface and its art.
func (b *waylandBackend) bufScale() int32 { return max((b.scale120()+60)/120, 1) }

func (b *waylandBackend) fracScaleEvent(op uint16, d *wlDecoder) {
	if v := int32(d.u32()); op == 0 && v > 0 && v != b.frac { // preferred_scale
		b.frac = v
		b.resized = true
		b.applyCursor()
	}
}

func (b *waylandBackend) wake() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.live {
		_, _ = unix.Write(b.efd, []byte{1, 0, 0, 0, 0, 0, 0, 0})
	}
}

func (b *waylandBackend) startTextInput() {} // key presses always make text

func (b *waylandBackend) setTitle(s string) {
	if b.conn == nil || b.top == 0 {
		return
	}
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
	b.conn.send(b.top, xdgTopSetTitle, s)
	b.conn.flush()
}

func (b *waylandBackend) show() {
	b.shown = true
	b.out = append(b.out, Event{Kind: eventOther}) // the first frame maps the window
}

// raise asks the compositor to focus the window through xdg_activation_v1,
// citing the latest input serial. A client cannot restack itself, so the
// compositor may still only flag the window; without the global or any
// input yet, nothing happens.
func (b *waylandBackend) raise() {
	if b.actMgr == 0 || b.serial == 0 || b.seat == 0 {
		return
	}
	c := b.conn
	var tok uint32
	tok = c.newID(func(op uint16, d *wlDecoder) {
		if op == 0 { // done(token)
			c.send(b.actMgr, xdgActActivate, d.str(), b.surface)
			c.send(tok, xdgActTokenDestroy)
			delete(c.objs, tok)
			c.flush()
		}
	})
	c.send(b.actMgr, xdgActGetToken, tok)
	c.send(tok, xdgActTokenSetSerial, b.serial, b.seat)
	c.send(tok, xdgActTokenSetSurface, b.surface)
	c.send(tok, xdgActTokenCommit)
	c.flush()
}

func (b *waylandBackend) maximize() { b.toplevelRequest(xdgTopSetMaximized) }
func (b *waylandBackend) restore()  { b.toplevelRequest(xdgTopUnsetMaximized) }
func (b *waylandBackend) minimize() { b.toplevelRequest(xdgTopSetMinimized) }

func (b *waylandBackend) toplevelRequest(op uint16, args ...any) {
	if b.conn != nil && b.top != 0 {
		b.conn.send(b.top, op, args...)
		b.conn.flush()
	}
}

func (b *waylandBackend) maximized() bool { return b.max }

func (b *waylandBackend) setFullscreen(on bool) {
	if on {
		b.toplevelRequest(xdgTopSetFullscreen, uint32(0)) // no output: the compositor picks
	} else {
		b.toplevelRequest(xdgTopUnsetFullscreen)
	}
}
func (b *waylandBackend) fullscreen() bool { return b.full }

// center does nothing: the compositor places windows.
func (b *waylandBackend) center() {}

// setIcon sends img through xdg-toplevel-icon-v1 as square ARGB buffers, at
// the sizes the compositor announced (32, 64 and 128 by default). Without
// the global the compositor takes the icon from the app id's desktop file.
func (b *waylandBackend) setIcon(img image.Image) {
	if b.iconMgr == 0 || b.conn == nil || b.top == 0 || img == nil {
		return
	}
	sizes := b.iconSizes
	if len(sizes) == 0 {
		sizes = []int{32, 64, 128}
	}
	c := b.conn
	icon := c.newID(nil)
	c.send(b.iconMgr, xdgIconCreate, icon)
	var bufs []*wlBuffer
	for _, n := range sizes {
		bf, err := b.newBuffer(n, n, wlShmFormatARGB8888)
		if err != nil {
			continue
		}
		fillIcon(bf.data, n, img)
		c.send(icon, xdgIconAddBuffer, bf.id, int32(1))
		bufs = append(bufs, bf)
	}
	c.send(b.iconMgr, xdgIconSet, b.top, icon) // the compositor copies the buffers now
	c.send(icon, xdgIconDestroy)
	delete(c.objs, icon)
	for _, bf := range bufs {
		b.destroyBuffer(bf)
	}
	c.flush()
}

// fillIcon scales img to fit an n by n square, centred, into premultiplied
// ARGB8888 bytes (little-endian: B, G, R, A).
func fillIcon(dst []byte, n int, img image.Image) {
	sq := image.NewNRGBA(image.Rect(0, 0, n, n))
	sb := img.Bounds()
	w, h := n, n
	if sb.Dx() > sb.Dy() {
		h = max(1, n*sb.Dy()/sb.Dx())
	} else if sb.Dy() > sb.Dx() {
		w = max(1, n*sb.Dx()/sb.Dy())
	}
	r := image.Rect((n-w)/2, (n-h)/2, (n-w)/2+w, (n-h)/2+h)
	xdraw.CatmullRom.Scale(sq, r, img, sb, xdraw.Src, nil)
	for i := 0; i < n*n; i++ {
		c := sq.Pix[i*4:]
		a := uint32(c[3])
		dst[i*4+0] = byte(uint32(c[2]) * a / 255)
		dst[i*4+1] = byte(uint32(c[1]) * a / 255)
		dst[i*4+2] = byte(uint32(c[0]) * a / 255)
		dst[i*4+3] = c[3]
	}
}

func (b *waylandBackend) iconEvent(op uint16, d *wlDecoder) {
	if op == 0 { // icon_size
		if n := int(d.i32()); n > 0 && n <= 512 && !slices.Contains(b.iconSizes, n) {
			b.iconSizes = append(b.iconSizes, n)
		}
	}
}

// position: Wayland has no request to place a window or read where it is.
func (b *waylandBackend) position() (Point, bool) { return Point{}, false }

func (b *waylandBackend) windowHandle() uintptr { return 0 }

// Registry and the globals.

func (b *waylandBackend) displayEvent(op uint16, d *wlDecoder) {
	switch op {
	case 0: // error
		obj, code, msg := d.u32(), d.u32(), d.str()
		b.fail(fmt.Errorf("ui: Wayland protocol error on object %d (code %d): %s", obj, code, msg))
	case 1: // delete_id
		delete(b.conn.objs, d.u32())
	}
}

// fail records the first connection error and reports it.
func (b *waylandBackend) fail(err error) {
	if b.conn.err == nil {
		b.conn.err = err
		fmt.Fprintln(os.Stderr, err)
	}
}

func (b *waylandBackend) registryEvent(op uint16, d *wlDecoder) {
	switch op {
	case 0: // global
		name, iface, ver := d.u32(), d.str(), d.u32()
		b.bind(name, iface, ver)
	case 1: // global_remove
		name := d.u32()
		for i, o := range b.outputs {
			if o.name == name {
				b.outputs = append(b.outputs[:i], b.outputs[i+1:]...)
				break
			}
		}
	}
}

func (b *waylandBackend) bind(name uint32, iface string, ver uint32) {
	bindAs := func(maxVer uint32, h wlHandler) uint32 {
		id := b.conn.newID(h)
		b.conn.send(b.registry, 0, name, wlNewID{iface, min(ver, maxVer), id})
		return id
	}
	switch {
	case iface == "wl_compositor" && b.compositor == 0:
		b.compVer = min(ver, 4)
		b.compositor = bindAs(4, nil)
	case iface == "wl_shm" && b.shm == 0:
		b.shm = bindAs(1, nil)
	case iface == "xdg_wm_base" && b.wm == 0:
		b.wm = bindAs(2, b.wmEvent)
	case iface == "wl_seat" && b.seat == 0:
		b.seat = bindAs(5, b.seatEvent)
	case iface == "wl_data_device_manager" && b.ddm == 0:
		b.ddmVer = min(ver, 3)
		b.ddm = bindAs(3, nil)
	case iface == "zwp_primary_selection_device_manager_v1" && b.pri.mgr == 0:
		b.pri.mgr = bindAs(1, nil)
	case iface == "zwp_text_input_manager_v3" && b.ti.mgr == 0:
		b.ti.mgr = bindAs(1, nil)
	case iface == "wp_fractional_scale_manager_v1" && b.fracMgr == 0:
		b.fracMgr = bindAs(1, nil)
	case iface == "wp_viewporter" && b.viewporter == 0:
		b.viewporter = bindAs(1, nil)
	case iface == "zxdg_decoration_manager_v1" && b.decoMgr == 0:
		b.decoMgr = bindAs(1, nil)
	case iface == "wp_cursor_shape_manager_v1" && b.shapeMgr == 0:
		b.shapeMgr = bindAs(1, nil)
	case iface == "zwp_pointer_constraints_v1" && b.constraints == 0:
		b.constraints = bindAs(1, nil)
	case iface == "zwp_relative_pointer_manager_v1" && b.relMgr == 0:
		b.relMgr = bindAs(1, nil)
	case iface == "xdg_activation_v1" && b.actMgr == 0:
		b.actMgr = bindAs(1, nil)
	case iface == "xdg_toplevel_icon_manager_v1" && b.iconMgr == 0:
		b.iconMgr = bindAs(1, b.iconEvent)
	case iface == "xdg_session_manager_v1" && b.sessionMgr == 0:
		b.sessionMgr = bindAs(1, nil)
	case iface == "wl_output":
		o := &wlOutput{name: name, scale: 1}
		o.id = bindAs(3, func(op uint16, d *wlDecoder) { b.outputEvent(o, op, d) })
		b.outputs = append(b.outputs, o)
	}
}

func (b *waylandBackend) outputEvent(o *wlOutput, op uint16, d *wlDecoder) {
	if op == 3 { // scale
		o.scale = max(d.i32(), 1)
		b.updateScale()
	}
}

// updateScale takes the largest scale of the outputs the window is on, or of
// the first output before it is on any.
func (b *waylandBackend) updateScale() {
	s, any := int32(0), false
	for _, o := range b.outputs {
		if o.entered {
			s, any = max(s, o.scale), true
		}
	}
	if !any && len(b.outputs) > 0 {
		s = b.outputs[0].scale
	}
	if b.compVer < 3 || s < 1 {
		s = 1
	}
	if s != b.scale {
		b.scale = s
		b.resized = true
	}
}

func (b *waylandBackend) wmEvent(op uint16, d *wlDecoder) {
	if op == 0 { // ping
		b.conn.send(b.wm, xdgWMPong, d.u32())
	}
}

func (b *waylandBackend) surfaceEvent(op uint16, d *wlDecoder) {
	if op > 1 { // enter, leave
		return
	}
	id := d.object()
	for _, o := range b.outputs {
		if o.id == id {
			o.entered = op == 0
		}
	}
	b.updateScale()
}

func (b *waylandBackend) xdgSurfaceEvent(op uint16, d *wlDecoder) {
	if op != 0 { // configure
		return
	}
	b.conn.send(b.xsurf, xdgSurfaceAck, d.u32())
	if (b.pendMax || b.pendFull) && !b.max && !b.full { // going maximized: remember the size to come back to
		b.normW, b.normH = b.lw, b.lh
	}
	w, h := b.pendW, b.pendH
	if (w <= 0 || h <= 0) && !b.pendMax && !b.pendFull && b.normW > 0 { // 0x0 leaves the size to us: the one before maximizing
		w, h = b.normW, b.normH
	}
	if w > 0 && h > 0 && (w != b.lw || h != b.lh) {
		b.lw, b.lh = w, h
		b.resized = true
	}
	if !b.pendMax && !b.pendFull {
		b.normW, b.normH = 0, 0
	}
	b.max, b.full = b.pendMax, b.pendFull
	b.conn.send(b.xsurf, xdgSurfaceGeometry, int32(0), int32(0), b.lw, b.lh) // takes effect at the next commit
	b.configured = true
	b.out = append(b.out, Event{Kind: eventOther})
}

func (b *waylandBackend) toplevelEvent(op uint16, d *wlDecoder) {
	switch op {
	case 0: // configure
		b.pendW, b.pendH = d.i32(), d.i32()
		b.pendMax, b.pendFull = false, false
		states := d.array()
		for i := 0; i+4 <= len(states); i += 4 {
			switch uint32(states[i]) | uint32(states[i+1])<<8 | uint32(states[i+2])<<16 | uint32(states[i+3])<<24 {
			case xdgStateMaximized:
				b.pendMax = true
			case xdgStateFullscreen:
				b.pendFull = true
			}
		}
	case 1: // close
		b.out = append(b.out, Event{Kind: eventCloseRequest})
	}
}

// Seat: pointer and keyboard.

func (b *waylandBackend) seatEvent(op uint16, d *wlDecoder) {
	if op != 0 { // capabilities
		return
	}
	caps := d.u32()
	c := b.conn
	switch {
	case caps&1 != 0 && b.pointer == 0:
		b.pointer = c.newID(b.pointerEvent)
		c.send(b.seat, wlSeatGetPointer, b.pointer)
		if b.shapeMgr != 0 {
			b.shapeDev = c.newID(nil)
			c.send(b.shapeMgr, shapeManagerGet, b.shapeDev, b.pointer)
		}
	case caps&1 == 0 && b.pointer != 0:
		c.send(b.pointer, wlPointerRelease)
		b.pointer, b.shapeDev, b.ptrIn = 0, 0, false
	}
	switch {
	case caps&2 != 0 && b.keyboard == 0:
		b.keyboard = c.newID(b.keyboardEvent)
		c.send(b.seat, wlSeatGetKeyboard, b.keyboard)
	case caps&2 == 0 && b.keyboard != 0:
		c.send(b.keyboard, wlKeyboardRelease)
		b.keyboard, b.repKey = 0, 0
	}
}

// evdevButton is the ui button number of a Linux button code, or 0.
func evdevButton(code uint32) uint8 {
	switch code {
	case wlBtnLeft:
		return 1
	case wlBtnLeft + 1: // right
		return 3
	case wlBtnLeft + 2: // middle
		return 2
	case wlBtnLeft + 3: // side: back
		return 4
	case wlBtnLeft + 4: // extra: forward
		return 5
	}
	return 0
}

func (b *waylandBackend) pointerEvent(op uint16, d *wlDecoder) {
	switch op {
	case 0: // enter
		b.ptrSer, b.serial = d.u32(), b.ptrSer
		d.object()
		b.ptrIn = true
		b.movePointer(d.fixed(), d.fixed())
		b.applyCursor()
	case 1: // leave
		b.ptrIn = false
	case 2: // motion
		d.u32()
		if b.capt {
			return
		}
		b.movePointer(d.fixed(), d.fixed())
	case 3: // button
		serial, _, code, state := d.u32(), d.u32(), d.u32(), d.u32()
		b.serial, b.btnSer = serial, serial
		if btn := evdevButton(code); btn != 0 {
			b.button(btn, state == 1)
		}
	case 4: // axis
		d.u32()
		if axis, v := d.u32(), d.fixed().float(); axis < 2 { // 0 vertical, 1 horizontal; a notch is 10
			kind, sign := EventWheel, -1 // the vertical axis grows downward
			if axis == 1 {
				kind, sign = EventWheelX, 1
			}
			b.axisAcc[axis] += v
			for ; b.axisAcc[axis] >= 10; b.axisAcc[axis] -= 10 {
				b.out = append(b.out, Event{Kind: kind, Wheel: int32(sign)})
			}
			for ; b.axisAcc[axis] <= -10; b.axisAcc[axis] += 10 {
				b.out = append(b.out, Event{Kind: kind, Wheel: int32(-sign)})
			}
		}
	case 7: // axis_stop
		d.u32()
		if axis := d.u32(); axis < 2 {
			b.axisAcc[axis] = 0
		}
	}
}

func (b *waylandBackend) movePointer(x, y wlFixed) {
	s := float64(b.scale120()) / 120
	b.px, b.py = int32(math.Round(x.float()*s)), int32(math.Round(y.float()*s))
	if edge := b.edgeAt(b.px, b.py); edge != b.edge {
		b.edge = edge
		b.applyCursor()
	}
	e := Event{Kind: EventMouseMove, X: b.px, Y: b.py}
	if n := len(b.out); n > 0 && b.out[n-1].Kind == EventMouseMove {
		b.out[n-1] = e
		return
	}
	b.out = append(b.out, e)
}

func (b *waylandBackend) button(btn uint8, down bool) {
	if !down {
		b.out = append(b.out, Event{Kind: EventMouseUp, X: b.px, Y: b.py, Button: btn})
		return
	}
	clicks := b.clicks.count(btn, b.px, b.py, time.Now())
	if btn == 1 && b.edge != HitNormal && b.windowHit(b.edge, clicks) {
		return
	}
	if btn == 1 && b.opts.hitTest != nil {
		if v := b.opts.hitTest(b.px, b.py); v != HitNormal && b.windowHit(v, clicks) {
			return
		}
	}
	b.out = append(b.out, Event{Kind: EventMouseDown, X: b.px, Y: b.py, Button: btn, Clicks: clicks})
}

// clientDeco reports whether the app must draw this framed window's title bar.
func (b *waylandBackend) clientDeco() bool { return b.csd }

// edgeAt is the resize edge at a point: a thin band inside the window, for
// compositors whose frame gives none (GNOME draws no frame at all, and WSLg's
// offers no edges). Borderless windows get theirs from HitTest.
func (b *waylandBackend) edgeAt(x, y int32) HitRegion {
	if b.opts.borderless || b.max {
		return HitNormal
	}
	w, h, m := b.dev(b.lw), b.dev(b.lh), b.dev(4)
	l, r, t, bt := x < m, x >= w-m, y < m, y >= h-m
	switch {
	case t && l:
		return HitResizeTopLeft
	case t && r:
		return HitResizeTopRight
	case bt && l:
		return HitResizeBottomLeft
	case bt && r:
		return HitResizeBottomRight
	case t:
		return HitResizeTop
	case bt:
		return HitResizeBottom
	case l:
		return HitResizeLeft
	case r:
		return HitResizeRight
	}
	return HitNormal
}

// windowHit lets the compositor move or size the window for a press on a
// HitTest region; it reports whether the press was taken.
func (b *waylandBackend) windowHit(v HitRegion, clicks uint8) bool {
	if v < HitDrag || v > HitResizeLeft {
		return false
	}
	if v >= HitResizeTopLeft && b.max {
		return false
	}
	switch {
	case v == HitDrag && clicks == 2: // double-click on the caption
		if b.max {
			b.restore()
		} else {
			b.maximize()
		}
	case v == HitDrag:
		b.conn.send(b.top, xdgTopMove, b.seat, b.btnSer)
	default:
		b.conn.send(b.top, xdgTopResize, b.seat, b.btnSer, wlResizeEdges[v-HitResizeTopLeft])
	}
	return true
}

func (b *waylandBackend) keyboardEvent(op uint16, d *wlDecoder) {
	switch op {
	case 0: // keymap
		format, fd, size := d.u32(), d.fd(), d.u32()
		if fd < 0 {
			return
		}
		defer func() { _ = unix.Close(fd) }()
		if format == 1 && size > 0 && size < 16<<20 {
			if m, err := unix.Mmap(fd, 0, int(size), unix.PROT_READ, unix.MAP_PRIVATE); err == nil {
				text := strings.TrimRight(string(m), "\x00")
				if rows := parseXKBKeymap(text); rows != nil {
					b.syms = rows
				}
				b.scrollMask = xkbScrollMask(text)
				_ = unix.Munmap(m)
			}
		}
	case 1: // enter
		b.serial = d.u32()
	case 2: // leave
		b.serial = d.u32()
		b.repKey, b.mods, b.group, b.comp = 0, 0, 0, composer{}
		b.out = append(b.out, Event{Kind: EventFocusLost})
	case 3: // key
		serial, _, code, state := d.u32(), d.u32(), d.u32(), d.u32()
		b.serial = serial
		b.key(code, state != 0, false)
	case 4: // modifiers
		d.u32()
		dep, lat, lock, group := d.u32(), d.u32(), d.u32(), d.u32()
		b.mods, b.group = dep|lat|lock, group
	case 5: // repeat_info
		b.rate, b.delay = d.i32(), time.Duration(d.i32())*time.Millisecond
	}
}

// key turns an evdev key code's press or release into events.
func (b *waylandBackend) key(code uint32, down, repeat bool) {
	sc := int32(0)
	if code < uint32(len(evdevToHID)) {
		sc = int32(evdevToHID[code])
	}
	if sc == 0 {
		return
	}
	state := uint16(b.mods&0xFF) | uint16(b.group&3)<<13
	ctrl, shift, alt := state&xControl != 0, state&xShift != 0, state&xMod1 != 0
	switch sc { // the modifier's own state follows the key
	case 224, 228:
		ctrl = down
	case 225, 229:
		shift = down
	case 226, 230:
		alt = down
	}
	if !down {
		if b.repKey == code {
			b.repKey = 0
		}
		b.out = append(b.out, Event{Kind: EventKeyUp, Key: sc, Alt: alt, Caps: state&xLock != 0, Num: state&xMod2 != 0, Scroll: b.mods&b.scrollMask != 0})
		return
	}
	b.out = append(b.out, Event{Kind: EventKey, Key: sc, Ctrl: ctrl, Shift: shift, Alt: alt, Caps: state&xLock != 0, Num: state&xMod2 != 0, Scroll: b.mods&b.scrollMask != 0, Repeat: repeat})
	if !repeat && (sc < 224 || sc > 231) && sc != 57 && sc != 83 && sc != 71 { // modifiers and locks do not repeat
		b.repKey, b.repNext = code, time.Now().Add(b.delay)
	}
	if state&(xControl|xMod1|xMod4) != 0 {
		return
	}
	row := b.syms[code]
	r := keyRune(row, state)
	if r < 0x20 || r == 0x7f {
		r = 0
	}
	if repeat && r == 0 { // a held dead or Compose key does not start again
		return
	}
	if txt, took := b.comp.feed(keySym(row, state), r); took {
		if txt != "" {
			b.out = append(b.out, Event{Kind: EventText, Text: txt})
		}
		return
	}
	if r != 0 {
		b.out = append(b.out, Event{Kind: EventText, Text: string(r)})
	}
}

// repeatKeys emits the repeats of a held key that are due.
func (b *waylandBackend) repeatKeys(now time.Time) {
	if b.repKey == 0 || b.rate <= 0 {
		return
	}
	period := time.Second / time.Duration(b.rate)
	for n := 0; n < 8 && b.repKey != 0 && !now.Before(b.repNext); n++ {
		b.key(b.repKey, true, true)
		b.repNext = b.repNext.Add(period)
	}
	if !now.Before(b.repNext) { // far behind: do not catch up
		b.repNext = now.Add(period)
	}
}

// Event loop.

// poll waits up to d for the compositor or a wake, and dispatches what comes;
// it reports whether the compositor sent anything.
func (b *waylandBackend) poll(d time.Duration) bool {
	b.conn.flush()
	if b.conn.err != nil {
		return false
	}
	fds := []unix.PollFd{{Fd: int32(b.conn.fd), Events: unix.POLLIN}, {Fd: int32(b.efd), Events: unix.POLLIN}}
	if n, err := unix.Poll(fds, pollMillis(d)); err != nil || n == 0 {
		return false
	}
	if fds[1].Revents != 0 {
		var buf [8]byte
		_, _ = unix.Read(b.efd, buf[:])
		b.out = append(b.out, Event{Kind: eventOther})
	}
	got := false
	if fds[0].Revents != 0 {
		got = b.conn.fill()
		b.conn.dispatch()
	}
	return got
}

func (b *waylandBackend) wait(timeout time.Duration, handle func(Event)) {
	if b.conn == nil {
		return
	}
	b.conn.dispatch()
	if len(b.out) == 0 && !b.resized && timeout > 0 {
		if b.repKey != 0 && b.rate > 0 {
			timeout = min(timeout, max(time.Until(b.repNext), 0))
		}
		b.poll(timeout)
	}
	for i := 0; i < 64 && b.poll(0); i++ {
	}
	b.repeatKeys(time.Now())
	if b.resized {
		b.resized = false
		b.out = append(b.out, Event{Kind: eventResize})
	}
	if b.conn.err != nil && !b.quit {
		b.quit = true
		b.out = append(b.out, Event{Kind: eventQuit})
	}
	out := b.out
	b.out = nil
	for _, e := range out {
		handle(e)
	}
}

// Frames.

// presentRGBA converts the frame to the compositor's pixel format in a shared
// buffer and commits it; it does not wait for a frame callback.
func (b *waylandBackend) presentRGBA(buf []byte, w, h, stride int) {
	b.presentBand(buf, w, h, stride, 0, h)
}

// presentBand is presentRGBA for a frame that differs from the last one only
// in rows y0 to y1. The buffers rotate, so each is brought up to date with
// the rows that changed since the frame it shows.
func (b *waylandBackend) presentBand(buf []byte, w, h, stride, y0, y1 int) {
	b.fseq++
	b.hist[b.fseq%16] = [2]int{y0, y1}
	if b.conn == nil || !b.shown || w <= 0 || h <= 0 || len(buf) < (h-1)*stride+w*4 {
		return
	}
	s := int(b.scale)
	if b.viewport == 0 && (w%s != 0 || h%s != 0) { // a frame the scale cannot divide is a protocol error
		return
	}
	bf := b.buffer(w, h)
	if bf == nil {
		return
	}
	r0, r1 := 0, h
	if bf.seq != 0 && b.fseq-bf.seq < uint64(len(b.hist)) {
		r0, r1 = y0, y1
		for q := bf.seq + 1; q < b.fseq; q++ {
			r0, r1 = min(r0, b.hist[q%16][0]), max(r1, b.hist[q%16][1])
		}
	}
	r0, r1 = max(r0, 0), min(r1, h)
	bf.seq = b.fseq
	if r0 < r1 {
		convertXRGB(bf.data[r0*w*4:], buf[r0*stride:], w, r1-r0, stride)
	}
	c := b.conn
	dw, dh := int32(w/s), int32(h/s)
	if b.viewport != 0 {
		dw, dh = b.lw, b.lh
		c.send(b.viewport, wlViewportDestination, dw, dh)
	} else if b.setScale != b.scale {
		c.send(b.surface, wlSurfaceSetScale, b.scale)
		b.setScale = b.scale
	}
	c.send(b.surface, wlSurfaceAttach, bf.id, int32(0), int32(0))
	if b.viewport == 0 && r0 < r1 { // damage only the rows that changed
		d0, d1 := int32(r0/s), min(int32((r1+s-1)/s), dh)
		c.send(b.surface, wlSurfaceDamage, int32(0), d0, dw, d1-d0)
	} else {
		c.send(b.surface, wlSurfaceDamage, int32(0), int32(0), dw, dh)
	}
	c.send(b.surface, wlSurfaceCommit)
	bf.busy = true
	c.flush()
}

// convertXRGB converts straight R, G, B, A bytes to little-endian XRGB8888.
func convertXRGB(dst, src []byte, w, h, stride int) {
	fast := stride%4 == 0 && uintptr(unsafe.Pointer(&src[0]))%4 == 0 && uintptr(unsafe.Pointer(&dst[0]))%4 == 0
	for y := 0; y < h; y++ {
		if fast {
			s := unsafe.Slice((*uint32)(unsafe.Pointer(&src[y*stride])), w)
			d := unsafe.Slice((*uint32)(unsafe.Pointer(&dst[y*w*4])), w)
			for x, v := range s { // little-endian: R,G,B,A bytes are A<<24|B<<16|G<<8|R
				d[x] = 0xFF000000 | v&0xFF00 | v>>16&0xFF | v&0xFF<<16
			}
			continue
		}
		s, d := src[y*stride:y*stride+w*4], dst[y*w*4:(y+1)*w*4]
		for i := 0; i < len(d); i += 4 {
			d[i], d[i+1], d[i+2], d[i+3] = s[i+2], s[i+1], s[i], 0xFF
		}
	}
}

// buffer returns an idle w x h buffer, making one if the others are held by
// the compositor (up to a few), or waiting briefly for a release.
func (b *waylandBackend) buffer(w, h int) *wlBuffer {
	kept := b.bufs[:0]
	for _, bf := range b.bufs { // a size change retires the old buffers
		switch {
		case bf.w == w && bf.h == h:
			kept = append(kept, bf)
		case bf.busy:
			bf.stale = true
			kept = append(kept, bf)
		default:
			b.destroyBuffer(bf)
		}
	}
	b.bufs = kept
	for try := 0; ; try++ {
		for _, bf := range b.bufs {
			if bf.w == w && bf.h == h && !bf.busy {
				return bf
			}
		}
		if len(b.bufs) < 4 {
			bf, err := b.newBuffer(w, h, wlShmFormatXRGB8888)
			if err != nil {
				fmt.Fprintln(os.Stderr, "ui: Wayland buffer:", err)
				return nil
			}
			b.bufs = append(b.bufs, bf)
			return bf
		}
		if try == 5 {
			return nil
		}
		b.poll(10 * time.Millisecond)
	}
}

// newBuffer makes a shared-memory buffer of the given format.
func (b *waylandBackend) newBuffer(w, h int, format uint32) (*wlBuffer, error) {
	size := w * h * 4
	fd, err := unix.MemfdCreate("demiglass-shm", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(fd) }()
	if err := unix.Ftruncate(fd, int64(size)); err != nil {
		return nil, err
	}
	data, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	bf := &wlBuffer{w: w, h: h, data: data}
	c := b.conn
	pool := c.newID(nil)
	c.send(b.shm, wlShmCreatePool, pool, wlFD(fd), int32(size))
	bf.id = c.newID(func(op uint16, d *wlDecoder) {
		if op != 0 { // release
			return
		}
		bf.busy = false
		if bf.stale {
			b.destroyBuffer(bf)
			for i, o := range b.bufs {
				if o == bf {
					b.bufs = append(b.bufs[:i], b.bufs[i+1:]...)
					break
				}
			}
		}
	})
	c.send(pool, wlPoolCreateBuffer, bf.id, int32(0), int32(w), int32(h), int32(w*4), format)
	c.send(pool, wlPoolDestroy)
	return bf, c.err
}

func (b *waylandBackend) destroyBuffer(bf *wlBuffer) {
	_ = unix.Munmap(bf.data)
	bf.data = nil
	if b.conn != nil {
		b.conn.send(bf.id, wlBufferDestroy)
	}
}

// Cursor.

func (b *waylandBackend) setCursor(c Cursor) {
	if b.conn == nil {
		return
	}
	b.cursor = c
	b.applyCursor()
	b.conn.flush()
}

// setCursorVisible hides or shows the pointer over the window.
func (b *waylandBackend) setCursorVisible(v bool) {
	b.hideCur = !v
	if b.conn == nil {
		return
	}
	b.applyCursor()
	b.conn.flush()
}

// applyCursor shows the cursor over the window: a shape from the compositor
// if it offers them, else a small bitmap on a surface of the driver's own.
func (b *waylandBackend) applyCursor() {
	if b.pointer == 0 || !b.ptrIn {
		return
	}
	c := b.conn
	if b.hideCur || b.capt { // a null surface hides the pointer
		c.send(b.pointer, wlPointerSetCursor, b.ptrSer, uint32(0), int32(0), int32(0))
		return
	}
	if b.shapeDev != 0 && b.edge == HitNormal { // edges use the bitmaps: not every compositor draws the edge shapes
		c.send(b.shapeDev, shapeSet, b.ptrSer, wlCursorShapes[b.cursor])
		return
	}
	if b.curBufMul != b.bufScale() { // drawn for another scale: draw again
		for _, bf := range b.curBufs {
			b.destroyBuffer(bf)
		}
		b.curBufs, b.curBufMul = nil, b.bufScale()
	}
	cur := b.cursor
	switch b.edge { // no diagonal art: corners show the horizontal arrows
	case HitNormal:
	case HitResizeTop, HitResizeBottom:
		cur = CursorResizeV
	default:
		cur = CursorResizeH
	}
	bf, ok := b.curBufs[cur]
	art := cursorArt(cur)
	if !ok {
		var err error
		if bf, err = b.cursorBuffer(art, int(b.bufScale())); err != nil {
			return
		}
		if b.curBufs == nil {
			b.curBufs = map[Cursor]*wlBuffer{}
		}
		b.curBufs[cur] = bf
	}
	if b.curSurf == 0 {
		b.curSurf = c.newID(nil)
		c.send(b.compositor, 0, b.curSurf)
	}
	if b.compVer >= 3 {
		c.send(b.curSurf, wlSurfaceSetScale, b.bufScale())
	}
	c.send(b.curSurf, wlSurfaceAttach, bf.id, int32(0), int32(0))
	c.send(b.curSurf, wlSurfaceDamage, int32(0), int32(0), int32(art.w), int32(art.h))
	c.send(b.curSurf, wlSurfaceCommit)
	c.send(b.pointer, wlPointerSetCursor, b.ptrSer, b.curSurf, int32(art.hx), int32(art.hy))
}

// cursorBuffer draws the art, each of its pixels scale x scale device pixels.
func (b *waylandBackend) cursorBuffer(art cursorBitmap, scale int) (*wlBuffer, error) {
	bf, err := b.newBuffer(art.w*scale, art.h*scale, wlShmFormatARGB8888)
	if err != nil {
		return nil, err
	}
	for y := 0; y < bf.h; y++ {
		for x := 0; x < bf.w; x++ {
			var px uint32 // premultiplied ARGB
			switch art.at(x/scale, y/scale) {
			case '#':
				px = 0xFF000000
			case 'o':
				px = 0xFFFFFFFF
			}
			i := (y*bf.w + x) * 4
			bf.data[i], bf.data[i+1], bf.data[i+2], bf.data[i+3] = byte(px), byte(px>>8), byte(px>>16), byte(px>>24)
		}
	}
	return bf, nil
}

// cursorBitmap is a cursor drawn as text: '#' black, 'o' white, else clear.
type cursorBitmap struct {
	rows   []string
	w, h   int
	hx, hy int // the hot spot
}

func (c cursorBitmap) at(x, y int) byte {
	if y < len(c.rows) && x < len(c.rows[y]) {
		return c.rows[y][x]
	}
	return ' '
}

func newCursorBitmap(hx, hy int, rows ...string) cursorBitmap {
	c := cursorBitmap{rows: rows, h: len(rows), hx: hx, hy: hy}
	for _, r := range rows {
		c.w = max(c.w, len(r))
	}
	return c
}

func (c cursorBitmap) transposed() cursorBitmap {
	rows := make([]string, c.w)
	for x := range rows {
		r := make([]byte, c.h)
		for y := range r {
			r[y] = c.at(x, y)
		}
		rows[x] = string(r)
	}
	return newCursorBitmap(c.hy, c.hx, rows...)
}

var (
	arrowArt = newCursorBitmap(0, 0,
		"#           ",
		"##          ",
		"#o#         ",
		"#oo#        ",
		"#ooo#       ",
		"#oooo#      ",
		"#ooooo#     ",
		"#oooooo#    ",
		"#ooooooo#   ",
		"#oooooooo#  ",
		"#ooooooooo# ",
		"#oooooo#####",
		"#oo#oo#     ",
		"#o# #oo#    ",
		"##  #oo#    ",
		"#    #oo#   ",
		"     #oo#   ",
		"      ##    ")
	handArt = newCursorBitmap(4, 0,
		"    ##        ",
		"   #oo#       ",
		"   #oo#       ",
		"   #oo#       ",
		"   #oo###     ",
		"   #oo#oo##   ",
		" ###oo#oo#o#  ",
		"#oo#oooooo#o# ",
		"#ooooooooooo# ",
		" #oooooooooo# ",
		"  #ooooooooo# ",
		"  #ooooooooo# ",
		"   #oooooooo# ",
		"   #oooooooo# ",
		"    #oooooo#  ",
		"    #oooooo#  ",
		"    ########  ")
	resizeHArt = newCursorBitmap(8, 4,
		"    #       #    ",
		"   ##       ##   ",
		"  #o#       #o#  ",
		" #oo#########oo# ",
		"#ooooooooooooooo#",
		" #oo#########oo# ",
		"  #o#       #o#  ",
		"   ##       ##   ",
		"    #       #    ")
	resizeVArt = resizeHArt.transposed()
)

func cursorArt(c Cursor) cursorBitmap {
	switch c {
	case CursorResizeH:
		return resizeHArt
	case CursorResizeV:
		return resizeVArt
	case CursorHand:
		return handArt
	}
	return arrowArt
}

// Clipboard.

const wlURIList = "text/uri-list"

var wlTextMimes = []string{"text/plain;charset=utf-8", "UTF8_STRING", "text/plain", "TEXT", "STRING"}

func (b *waylandBackend) setClipboard(s string) {
	b.clipText, b.clipPNG = s, nil
	b.ownSelection(wlTextMimes)
}

// ownSelection takes the clipboard with what clipText or clipPNG holds,
// offered as mimes.
func (b *waylandBackend) ownSelection(mimes []string) {
	if b.conn == nil {
		return
	}
	b.clipOwn = true
	if b.ddm == 0 || b.dataDev == 0 {
		return // no data device: the content stays inside the window
	}
	c := b.conn
	if b.source != 0 {
		c.send(b.source, wlSourceDestroy)
		b.source = 0
	}
	src := c.newID(nil)
	c.objs[src] = func(op uint16, d *wlDecoder) { b.sourceEvent(src, op, d) }
	c.send(b.ddm, wlDDMCreateSource, src)
	for _, m := range mimes {
		c.send(src, wlSourceOffer, m)
	}
	c.send(b.dataDev, wlDeviceSetSelection, src, b.serial)
	b.source = src
	c.flush()
}

func (b *waylandBackend) sourceEvent(id uint32, op uint16, d *wlDecoder) {
	switch op {
	case 1: // send
		mime := d.str()
		fd := d.fd()
		if fd < 0 {
			return
		}
		data := []byte(b.clipText)
		if mime == wlPNG {
			data = b.clipPNG
		}
		go func() { // the reader may be slow: do not stall the window
			f := os.NewFile(uintptr(fd), "clipboard")
			_, _ = f.Write(data)
			_ = f.Close()
		}()
	case 2: // cancelled: someone else took the selection
		b.conn.send(id, wlSourceDestroy)
		delete(b.conn.objs, id)
		if b.source == id {
			b.source, b.clipOwn, b.clipText, b.clipPNG = 0, false, "", nil
		}
	}
}

func (b *waylandBackend) dataDeviceEvent(op uint16, d *wlDecoder) {
	switch op {
	case 0: // data_offer
		o := &wlOffer{id: d.newObject()}
		b.offers[o.id] = o
		b.conn.objs[o.id] = func(op uint16, d *wlDecoder) {
			if op == 0 {
				o.mimes = append(o.mimes, d.str())
			}
		}
	case 1: // enter: a drag; file lists are taken
		serial := d.u32()
		d.object()
		x, y := d.fixed(), d.fixed()
		b.endDrag()
		if o := b.offers[d.object()]; o != nil {
			b.drag, b.dragSer = o, serial
			if mime := dragMime(o); mime != "" {
				b.dragAt(x, y)
				b.conn.send(o.id, wlOfferAccept, serial, mime)
				if b.ddmVer >= 3 {
					b.dragEff = DropCopy
					b.conn.send(o.id, wlOfferSetActions, uint32(1), uint32(1)) // copy
				}
			}
		}
	case 2: // leave
		if b.drag != nil {
			b.out = append(b.out, Event{Kind: eventDragLeave})
		}
		b.endDrag()
	case 3: // motion
		d.u32()
		x, y := d.fixed(), d.fixed()
		if b.drag != nil && dragMime(b.drag) != "" {
			b.dragAt(x, y)
		}
	case 4: // drop
		o := b.drag
		b.drag = nil
		if o == nil {
			return
		}
		if mime := dragMime(o); mime != "" {
			if mime == wlURIList {
				list := b.readOffer(o, wlURIList)
				if files := parseURIList(list); len(files) > 0 {
					b.out = append(b.out, Event{Kind: EventDropFile, X: b.dragX, Y: b.dragY, Files: files})
				} else if t := webURIs(list); t != "" {
					b.out = append(b.out, Event{Kind: EventDropText, X: b.dragX, Y: b.dragY, Text: t})
				}
			} else if t := b.readOffer(o, mime); t != "" {
				b.out = append(b.out, Event{Kind: EventDropText, X: b.dragX, Y: b.dragY, Text: t})
			}
			if b.ddmVer >= 3 {
				b.conn.send(o.id, wlOfferFinish)
			}
		}
		b.dropOffer(o.id)
	case 5: // selection
		id := d.object()
		if b.sel != nil && b.sel.id != id {
			b.dropOffer(b.sel.id)
		}
		b.sel = b.offers[id]
	}
}

// dragMime is the type to take of a drag: a file list, or else plain text.
func dragMime(o *wlOffer) string {
	if o.has(wlURIList) {
		return wlURIList
	}
	for _, m := range wlTextMimes {
		if o.has(m) {
			return m
		}
	}
	return ""
}

func dragKind(o *wlOffer) DropKind {
	if o != nil && o.has(wlURIList) {
		return DropFiles | DropText // a link is text, known only at the drop
	}
	return DropText
}

// dragAt notes where the drag is over the window and tells the app.
func (b *waylandBackend) dragAt(x, y wlFixed) {
	s := float64(b.scale120()) / 120
	b.dragX, b.dragY = int32(math.Round(x.float()*s)), int32(math.Round(y.float()*s))
	b.out = append(b.out, Event{Kind: eventDragOver, drop: dragKind(b.drag), X: b.dragX, Y: b.dragY})
}

// endDrag releases the offer of a drag that left the window.
func (b *waylandBackend) endDrag() {
	if b.drag != nil {
		b.dropOffer(b.drag.id)
	}
}

// parseURIList is the paths of the file:// URIs of a text/uri-list, in order.
func parseURIList(data string) []string {
	var paths []string
	for _, l := range strings.Split(data, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(l), "file://")
		if !ok {
			continue
		}
		if i := strings.IndexByte(rest, '/'); i > 0 { // a host name
			rest = rest[i:]
		}
		if p, err := url.PathUnescape(rest); err == nil && p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

func (o *wlOffer) has(mime string) bool {
	for _, m := range o.mimes {
		if m == mime {
			return true
		}
	}
	return false
}

func (b *waylandBackend) dropOffer(id uint32) {
	if o := b.offers[id]; o != nil {
		if o.primary {
			b.conn.send(id, wlPOfferDestroy)
		} else {
			b.conn.send(id, wlOfferDestroy)
		}
		delete(b.offers, id)
		delete(b.conn.objs, id)
		if b.sel == o {
			b.sel = nil
		}
		if b.pri.sel == o {
			b.pri.sel = nil
		}
		if b.drag == o {
			b.drag = nil
		}
	}
}

func (b *waylandBackend) clipboard() string {
	if b.conn == nil {
		return ""
	}
	if b.clipOwn {
		return b.clipText
	}
	if b.sel == nil {
		return ""
	}
	mime := ""
	for _, want := range wlTextMimes[:3] {
		for _, m := range b.sel.mimes {
			if m == want && mime == "" {
				mime = m
			}
		}
	}
	if mime == "" {
		return ""
	}
	return b.readOffer(b.sel, mime)
}

// readOffer is an offer's text in one MIME type.
func (b *waylandBackend) readOffer(o *wlOffer, mime string) string {
	return strings.ToValidUTF8(string(b.readOfferData(o, mime)), "\uFFFD")
}

// readOfferData reads the data of an offer in one MIME type through a pipe;
// nil if the source is stuck for a second.
func (b *waylandBackend) readOfferData(o *wlOffer, mime string) []byte {
	var p [2]int
	if unix.Pipe2(p[:], unix.O_CLOEXEC) != nil {
		return nil
	}
	defer func() { _ = unix.Close(p[0]) }()
	op := uint16(wlOfferReceive)
	if o.primary {
		op = wlPOfferReceive
	}
	b.conn.send(o.id, op, mime, wlFD(p[1]))
	_ = unix.Close(p[1]) // the owner has its own copy now
	deadline := time.Now().Add(time.Second)
	var data []byte
	buf := make([]byte, 32<<10)
	for len(data) < 64<<20 {
		fds := []unix.PollFd{{Fd: int32(p[0]), Events: unix.POLLIN}}
		if n, err := unix.Poll(fds, pollMillis(time.Until(deadline))); err == unix.EINTR {
			continue
		} else if err != nil || n == 0 {
			return nil // the owner is stuck
		}
		n, err := unix.Read(p[0], buf)
		if n > 0 {
			data = append(data, buf[:n]...)
		}
		if n == 0 || (err != nil && err != unix.EINTR) {
			break
		}
	}
	return data
}

// wlProbe reports whether a Wayland compositor is there to talk to.
func wlProbe() bool {
	c, err := wlDial()
	if err != nil {
		return false
	}
	c.close()
	return true
}

func (b *waylandBackend) setTray(t *Tray, post func(func())) bool { return sniSet(&b.tray, t, post) }

func (b *waylandBackend) notify(n Notification, post func(func()), failed func()) bool {
	return dbusNotify(n, post, failed)
}

// hide takes the window off the screen.
func (b *waylandBackend) hide() {
	b.minimize() // a Wayland client cannot unmap its window and map it again
}

// setDropEffect tells the compositor what a drop over the window would do: a
// copy, a move, or (no action) a refusal.
func (b *waylandBackend) setDropEffect(e DropEffect) {
	if b.drag == nil || b.ddmVer < 3 || e == b.dragEff || dragMime(b.drag) == "" {
		return
	}
	b.dragEff = e
	act := uint32(1)
	switch e {
	case DropMove:
		act = 2
	case dropNone:
		act = 0
	}
	b.conn.send(b.drag.id, wlOfferSetActions, act, act)
}

// canCapture reports whether the compositor offers pointer locking and
// relative motion.
func (b *waylandBackend) canCapture() bool { return b.constraints != 0 && b.relMgr != 0 }

// captureMouse locks the pointer to the window and hides it; movement arrives
// as DX, DY from the compositor's relative pointer.
func (b *waylandBackend) captureMouse(on bool) {
	if b.conn == nil || on == b.capt || (on && (!b.canCapture() || b.pointer == 0 || !b.shown)) {
		return
	}
	c := b.conn
	b.capt = on
	if on {
		b.rel = c.newID(b.relativeEvent)
		c.send(b.relMgr, 1, b.rel, b.pointer) // get_relative_pointer
		b.lock = c.newID(nil)
		// lock_pointer(id, surface, pointer, region none, lifetime persistent)
		c.send(b.constraints, 1, b.lock, b.surface, b.pointer, uint32(0), uint32(2))
	} else {
		c.send(b.lock, 0) // destroy
		c.send(b.rel, 0)
		b.lock, b.rel = 0, 0
	}
	b.applyCursor()
	c.flush()
}

// relativeEvent handles zwp_relative_pointer_v1.relative_motion: the
// unaccelerated movement, in logical pixels.
func (b *waylandBackend) relativeEvent(op uint16, d *wlDecoder) {
	if op != 0 || !b.capt {
		return
	}
	d.u32()
	d.u32()
	d.fixed()
	d.fixed()
	s := float64(b.scale120()) / 120
	dx := int32(math.Round(d.fixed().float() * s))
	dy := int32(math.Round(d.fixed().float() * s))
	if dx == 0 && dy == 0 {
		return
	}
	w, h, _, _, _ := b.size()
	e := Event{Kind: EventMouseMove, X: w / 2, Y: h / 2, DX: dx, DY: dy}
	if n := len(b.out); n > 0 && b.out[n-1].Kind == EventMouseMove && b.out[n-1].DX|b.out[n-1].DY != 0 {
		e.DX += b.out[n-1].DX
		e.DY += b.out[n-1].DY
		b.out[n-1] = e
		return
	}
	b.out = append(b.out, e)
}
