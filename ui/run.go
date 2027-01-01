package ui

import (
	"errors"
	"image"
	"image/color"
	"io"
	"runtime"
	"sync"
	"time"

	"golang.org/x/image/font"
)

// Config describes the window.
type Config struct {
	Title string
	Size  Size    // logical pixels; zero is 900x680
	Theme *Theme  // nil is DarkTheme
	Scale float64 // extra UI scale on top of the display's (Settings.Scale); 0 is 1

	// Settings is the app's decoded [gui] table. It sets Theme (when Theme is
	// nil; empty or "system" follows the OS, with the colour overrides applied
	// to both dark and light) and Scale (when Scale is 0). Bad entries are
	// logged and skipped.
	Settings *Settings

	// Strings translates the text the toolkit shows itself (edit menu, date
	// picker names, file dialog titles); nil or empty fields stay English.
	Strings *Strings

	// State, if set, is applied by New (it overrides Size, Maximized, Pos and
	// SessionID) and kept current: size and position while not maximized,
	// maximized, and the Wayland session id. The app saves it where it likes.
	State *WindowState

	// Root is one View owning the whole window: no pages, toolbar or
	// status bar (Say and Status then show nothing). AddPage is not needed.
	Root       View
	Borderless bool                       // no title bar or frame: draw your own and set HitTest; ignored on macOS, which keeps its native frame (see App.Borderless)
	HitTest    func(x, y int32) HitRegion // a borderless window's regions at x, y in pixels, inside the resize edges the toolkit adds: HitDrag, HitResize*; nil is HitNormal
	Icon       image.Image
	AppID      string          // Wayland application id, which the compositor matches to a desktop file; empty is the executable's file name
	MinSize    Size            // logical pixels; zero is half of Size
	Hidden     bool            // stay hidden until App.Show
	Log        io.Writer       // diagnostics, one line per decision; nil is off (or the file named by $DEMIGLASS_LOG)
	MenuKey    int32           // key that opens a MenuBar's first menu; 0 is F10 (some terminals keep F10 for themselves)
	Maximized  bool            // start maximized; with Size, for restoring state the app saved (Size is the restored size, so save it only while !App.Maximized)
	Pos        *Point          // screen pixels of the window's top-left; nil, or a spot off every screen (a changed monitor layout), lets the OS place it (see App.Position for where it is honoured)
	SessionID  string          // Wayland: the session to restore (position, size) from OnSession's last id; "" starts a new one. Compositors without xdg-session-management ignore it
	OnSession  func(id string) // called once with the id to save for SessionID, where the compositor keeps sessions
	OnShow     func()          // called once, under the UI lock, after the first frame is drawn: widgets exist, so App.Focus works here
	OnClose    func()          // called once, under the UI lock, when the window has closed
	// OnCloseRequest, if set, is called under the UI lock when the user closes
	// the window (title-bar button, Alt+F4, the system menu). Return true to
	// close as usual, false to keep it open. To ask first, show a dialog,
	// return false, and call App.Quit when it is confirmed (Quit does not ask
	// again). It is not called for App.Quit, a lost display connection or a
	// terminal signal, and OnClose runs only once the window really closes.
	OnCloseRequest func() bool
	OnResize       func(Size) // called after the window's size changed, with its logical size
}

// HitRegion is what Config.HitTest says a point of a borderless window is.
type HitRegion int

// Results for Config.HitTest.
const (
	HitNormal HitRegion = iota
	HitDrag             // moves the window
	HitResizeTopLeft
	HitResizeTop
	HitResizeTopRight
	HitResizeRight
	HitResizeBottomRight
	HitResizeBottom
	HitResizeBottomLeft
	HitResizeLeft
)

// Event is input handed to a View.
type Event struct {
	Kind        EventKind
	X, Y        int32 // pointer, pixels
	Button      uint8 // mouse button, 1 is left
	Clicks      uint8
	Key         int32 // USB HID scancode, EventKey only
	Ctrl, Shift bool
	Alt, Repeat bool     // EventKey, EventKeyUp
	Caps, Num   bool     // EventKey, EventKeyUp: Caps Lock and Num Lock are on (X11 and Wayland assume Num Lock is Mod2; macOS has no Num Lock, the TUI reports no locks)
	Scroll      bool     // EventKey, EventKeyUp: Scroll Lock is on (X11 reads the LED; Wayland takes the modifier the keymap gives it; macOS and the TUI report false)
	Text        string   // EventText
	Files       []string // EventDropFile: the paths dropped; X, Y is where. Text: a link dragged with them, if any
	Wheel       int32    // EventWheel: notches, positive up. EventWheelX: positive right
	DX, DY      int32    // EventMouseMove while the mouse is captured: movement since the last event; X, Y is then the window centre
	CaretPos    int32    // EventPreedit: the IME cursor's byte offset in Text
	drop        DropKind // eventDragOver: what the drag from another application carries
}

// EventKind is what an Event is.
type EventKind int

const (
	EventKey EventKind = iota
	EventText
	EventWheel
	EventWheelX // the horizontal wheel or trackpad axis: Wheel notches, positive scrolls right
	EventMouseDown
	EventMouseUp
	EventMouseMove
	EventKeyUp
	EventDropFile  // files dropped on the window, none of its drop targets took: Files, at X, Y
	EventDropText  // text dropped on the window, none of its drop targets took: Text, at X, Y
	EventPreedit   // an input method is composing Text, its cursor at byte offset Cursor; empty Text ends it
	EventFocusLost // the window lost the keyboard focus: release held keys and mouse buttons
)

type pageEntry struct {
	name string
	view View
}

// New returns an app; Run opens its window.
func New(cfg Config) *App {
	if cfg.Size.W <= 0 || cfg.Size.H <= 0 {
		cfg.Size = Size{900, 680}
	}
	if cfg.Log == nil {
		cfg.Log = envLog()
	}
	cfg.applyState()
	if runtime.GOOS == "darwin" { // the native title bar and traffic lights, not a drawn one
		cfg.Borderless = false
	}
	lang = EnglishStrings()
	if cfg.Strings != nil {
		lang = cfg.Strings.withDefaults()
	}
	var warn []error
	if s := cfg.Settings; s != nil {
		if cfg.Scale == 0 && s.Scale > 0 {
			cfg.Scale = s.Scale
		}
		if cfg.Theme == nil {
			cfg.Theme, warn = settingsTheme(*s)
		}
	}
	a := &App{cfg: cfg, themeState: themeState{theme: DarkTheme()}, windowState: windowState{dirty: true}}
	a.win = windowManager{ratio: 1, extra: cfg.Scale, post: a.Post, onUI: a.onUI, rescaled: a.rescale}
	a.rd.osText = a.osTextScale
	if s := cfg.Settings; s != nil && s.Rounded != nil && !*s.Rounded {
		a.rd.square = true
	}
	if s := cfg.Settings; s != nil {
		var err error
		if a.rd.fontRegular, err = loadFont(s.Font); err != nil {
			warn = append(warn, err)
		}
		if a.rd.fontBold, err = loadFont(s.FontBold); err != nil {
			warn = append(warn, err)
		}
	}
	for _, w := range warn {
		a.logf("settings", "%v", w)
	}
	switch {
	case cfg.Theme != nil:
		a.theme = *cfg.Theme
	case cfg.Settings != nil:
		cs := Settings{Colors: cfg.Settings.Colors}
		dark, _ := cs.Resolve(DarkTheme())
		light, _ := cs.Resolve(LightTheme())
		a.FollowSystem(dark, light)
	default:
		a.FollowSystem(DarkTheme(), LightTheme()) // the default; SetTheme or Config.Theme overrides
	}
	return a
}

// AddPage adds a tab showing v. Call it before Run.
func (a *App) AddPage(name string, v View) { a.pages = append(a.pages, pageEntry{name, v}) }

// SetTheme changes the theme; call it on the UI goroutine (see Post).
// An explicit theme ends FollowSystem.
func (a *App) SetTheme(t Theme) {
	a.assertUI("SetTheme")
	a.theme, a.dirty, a.follow = t, true, false
}

// FollowSystem uses dark or light as the OS is set to, now and whenever it
// changes. Where the OS doesn't say, it uses dark. It also follows the OS's
// text size where there is one (Windows: Settings > Accessibility > Text
// size), scaling text and the row and control heights drawn from it,
// but not padding or window chrome. Call it on the UI goroutine; SetTheme
// stops it.
func (a *App) FollowSystem(dark, light Theme) {
	a.assertUI("FollowSystem")
	a.follow, a.sysDark, a.sysLight = true, dark, light
	a.watchOS()
	a.applySystem()
}

// Following reports whether FollowSystem is in effect.
func (a *App) Following() bool { return a.follow }

// Dark reports whether the current theme is dark (by its background).
func (a *App) Dark() bool { return luminance(a.theme.Background) < 0.5 }

// watchOS has appearance changes of the OS (where it reports them apart from
// the backend's own events) re-apply the theme.
func (a *App) watchOS() {
	if a.watching {
		return
	}
	a.watching = true
	watchSystem(func() {
		a.Post(func() {
			if a.follow {
				a.applySystem()
			}
		})
	})
}

// HighContrast reports whether the current theme is HighContrastTheme.
func (a *App) HighContrast() bool { return a.theme.HighContrast }

func (a *App) applySystem() {
	a.textScale = systemTextScale()
	if systemHighContrast() {
		a.theme, a.dirty = HighContrastTheme(), true
		return
	}
	d, ok := systemDark()
	if a.theme = a.sysLight; d || !ok {
		a.theme = a.sysDark
	}
	a.dirty = true
}

// Post runs fn on the UI goroutine and wakes the loop. Safe from any
// goroutine.
func (a *App) Post(fn func()) {
	if a.closed.Load() {
		return
	}
	a.posts.push(fn)
	a.win.wake()
}

// Quit ends Run. Safe from any goroutine.
func (a *App) Quit() { a.Post(func() { a.quit = true }) }

// Invalidate asks for a new frame. Safe from any goroutine.
func (a *App) Invalidate() { a.Post(func() {}) }

// Every runs fn on the UI goroutine every d, until stop is called.
// Safe from any goroutine; it draws a frame after each call.
func (a *App) Every(d time.Duration, fn func()) (stop func()) {
	t, done := time.NewTicker(d), make(chan struct{})
	go func() {
		for {
			select {
			case <-t.C:
				a.Post(fn)
			case <-done:
				t.Stop()
				return
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

// Show shows a window started Hidden, and raises it. Safe from any goroutine.
func (a *App) Show() {
	a.Post(a.win.show)
}

// Raise brings the window to the front, restoring it if minimized. Safe
// from any goroutine.
func (a *App) Raise() {
	a.Post(a.win.raise)
}

// Window state; call these on the UI goroutine (see Post).

// SetTitle sets the window's title.
func (a *App) SetTitle(s string) {
	a.assertUI("SetTitle")
	a.cfg.Title = s
	a.win.command(func(d driver) { d.setTitle(s) })
}

// edgeHit is the resize region of a borderless window at x, y: a band
// 4 logical pixels wide inside its edges, with 16-pixel corners.
func (a *App) edgeHit(x, y int32) HitRegion {
	e, c := a.px(4), a.px(16)
	left, right, top, bottom := x < e, x >= a.win.w-e, y < e, y >= a.win.h-e
	nearL, nearR, nearT, nearB := x < c, x >= a.win.w-c, y < c, y >= a.win.h-c
	switch {
	case top && nearL, left && nearT:
		return HitResizeTopLeft
	case top && nearR, right && nearT:
		return HitResizeTopRight
	case bottom && nearL, left && nearB:
		return HitResizeBottomLeft
	case bottom && nearR, right && nearB:
		return HitResizeBottomRight
	case top:
		return HitResizeTop
	case bottom:
		return HitResizeBottom
	case left:
		return HitResizeLeft
	case right:
		return HitResizeRight
	}
	return HitNormal
}

// Maximized reports whether the window is maximized.
func (a *App) Maximized() bool {
	a.assertUI("Maximized")
	return a.win.maximized()
}

// Position reports the window's top-left on the screen, in pixels, for an app
// that saves it (Config.Pos restores it). ok is false where the platform has
// no such position: Wayland's compositor owns placement, and a terminal has
// no window to place. (macOS reports points, untested.) On X11 the window manager may shift a new window by its
// frame, so a restored position can drift a little. While the window is
// maximized or minimized the position is not the restored one: save it only
// when !Maximized.
func (a *App) Position() (p Point, ok bool) {
	a.assertUI("Position")
	return a.win.position()
}

// Maximize maximizes the window.
func (a *App) Maximize() {
	a.assertUI("Maximize")
	a.win.command(driver.maximize)
}

// Restore undoes Maximize or Minimize.
func (a *App) Restore() {
	a.assertUI("Restore")
	a.win.command(driver.restore)
}

// Minimize minimizes the window.
func (a *App) Minimize() {
	a.assertUI("Minimize")
	a.win.command(driver.minimize)
}

// SetFullscreen makes the window cover its whole screen, without a frame, or
// puts it back. A terminal is always full screen; Wayland and macOS animate
// the change, so Fullscreen may report the old state for a moment.
func (a *App) SetFullscreen(on bool) {
	a.assertUI("SetFullscreen")
	a.win.command(func(d driver) {
		if e, ok := d.(windowExtras); ok {
			e.setFullscreen(on)
		}
	})
}

// Fullscreen reports whether the window is full screen. Call it on the UI
// goroutine.
func (a *App) Fullscreen() bool {
	a.assertUI("Fullscreen")
	if e, ok := a.win.drv.(windowExtras); ok {
		return e.fullscreen()
	}
	return false
}

// Center puts the window in the middle of the screen it is on. It does
// nothing on Wayland (the compositor places windows), in a terminal, or while
// the window is maximized or full screen.
func (a *App) Center() {
	a.assertUI("Center")
	a.win.command(func(d driver) {
		if e, ok := d.(windowExtras); ok {
			e.center()
		}
	})
}

// CaptureMouse hides the pointer and keeps it in the window while on: mouse
// moves then arrive with DX, DY, the movement since the last one. Turn it off
// to get the pointer back; also on EventFocusLost. It does nothing in a
// terminal and on macOS for now, and on Wayland only where the compositor
// offers pointer locking.
func (a *App) CaptureMouse(on bool) {
	a.assertUI("CaptureMouse")
	a.win.command(func(d driver) {
		if c, ok := d.(interface{ captureMouse(bool) }); ok {
			c.captureMouse(on)
		}
	})
}

// SetCursorVisible hides (false) or shows (true) the pointer while it is over
// the window, whatever CaptureMouse does: the pointer is hidden if the mouse is
// captured or the cursor is not visible. It does nothing in a terminal.
func (a *App) SetCursorVisible(visible bool) {
	a.assertUI("SetCursorVisible")
	a.win.setCursorVisible(visible)
}

// CanCapture reports whether CaptureMouse works here: on Windows, X11 and
// most Wayland compositors, not on macOS or in a terminal. Call it on the UI goroutine.
func (a *App) CanCapture() bool {
	a.assertUI("CanCapture")
	if c, ok := a.win.drv.(interface{ canCapture() bool }); ok {
		return c.canCapture()
	}
	_, ok := a.win.drv.(interface{ captureMouse(bool) })
	return ok
}

// WorkArea is the part of the screen the window is on that is free of the
// taskbar and panels, in screen pixels. ok is false where it is not known
// (Wayland, a terminal). Call it on the UI goroutine.
func (a *App) WorkArea() (r Rect, ok bool) {
	a.assertUI("WorkArea")
	if w, has := a.win.drv.(interface{ workArea() (Rect, bool) }); has {
		return w.workArea()
	}
	return Rect{}, false
}

// SetIcon replaces the window's icon (the Dock's on macOS). On Wayland it
// needs a compositor with xdg-toplevel-icon-v1 (else the icon comes from
// the app's desktop file); it does nothing in a terminal.
func (a *App) SetIcon(img image.Image) {
	a.assertUI("SetIcon")
	a.cfg.Icon = img
	a.win.command(func(d driver) {
		if e, ok := d.(windowExtras); ok && img != nil {
			e.setIcon(img)
		}
	})
}

// WindowHandle is the window's native handle (its HWND on Windows), or 0.
func (a *App) WindowHandle() uintptr {
	return a.win.handle()
}

// Scale is device pixels per logical pixel: the display's DPI on Windows,
// the renderer's high-DPI ratio elsewhere.
func (a *App) Scale() float64 { return a.win.scale }

// Borderless reports whether the window has no native title bar, so the app
// draws its own: Config.Borderless, except on macOS, where it is always false.
func (a *App) Borderless() bool { return a.cfg.Borderless }

// Clipboard is the clipboard's text. Call it after Run has started, or under
// Sim, which keeps the clipboard in memory. In a terminal the text is the last
// one set here or reported by the terminal, which answers a read request
// later; a copy made elsewhere just now may not show yet.
func (a *App) Clipboard() string { return getClipboard() }

// SetClipboard puts s on the clipboard; empty s clears it. Call it after Run
// has started.
func (a *App) SetClipboard(s string) { putClipboard(s) }

// secretClip is an optional driver method: text kept out of clipboard history
// and cloud sync.
type secretClip interface{ setClipboardSecret(s string) }

// SetClipboardSecret puts s, a password or token, on the clipboard and asks
// the system to keep it out of clipboard history and cloud sync: Windows
// (history, sync and monitoring excluded) and macOS (the concealed-type
// convention password managers use). Other platforms have no such hint and
// this is SetClipboard. Clear it later with SetClipboard("") when Clipboard
// still returns s. Call it after Run has started.
func (a *App) SetClipboardSecret(s string) {
	if c, ok := sys.(secretClip); ok && s != "" {
		c.setClipboardSecret(s)
		return
	}
	putClipboard(s)
}

// Run opens the window and blocks until it is closed, and until every
// window opened with NewWindow has closed too.
func (a *App) Run() error {
	a.grp = &group{apps: map[*App]struct{}{}, root: a}
	return a.serve(nil)
}

// open creates the native window, without the UI lock.
func (a *App) open() (backend, error) {
	if len(a.pages) == 0 && a.cfg.Root == nil {
		return nil, errors.New("ui: no pages")
	}
	ms := a.cfg.MinSize
	if ms.W <= 0 || ms.H <= 0 {
		ms = Size{a.cfg.Size.W / 2, a.cfg.Size.H / 2}
	}
	size := a.cfg.Size
	if k := a.cfg.Scale; k > 0 && k != 1 { // the extra scale grows the window too
		size = Size{int32(float64(size.W)*k + .5), int32(float64(size.H)*k + .5)}
		ms = Size{int32(float64(ms.W)*k + .5), int32(float64(ms.H)*k + .5)}
	}
	b := newBackend()
	if b == nil {
		return nil, errors.New("ui: no window backend on this platform (Windows and Linux, Wayland or X11, only)")
	}
	opts := windowOpts{
		title: a.cfg.Title, size: size, minSize: ms,
		borderless: a.cfg.Borderless, capH: a.csdLogicalH(), maximized: a.cfg.Maximized, pos: a.cfg.Pos, icon: a.cfg.Icon, appID: a.cfg.AppID,
		dark: luminance(a.theme.Background) < 0.5,
		a11y: a.newBridge(), session: a.cfg.SessionID, onSession: a.cfg.OnSession,
		frame: func() { // from the window procedure, inside wait, where the lock is not held
			a.with(func() {
				if a.win.drv != nil && !a.quit {
					a.measure()
					a.draw()
				}
			})
		},
	}
	if a.cfg.Borderless { // edges resize, as a framed window's do; HitTest decides the rest
		f := a.cfg.HitTest
		opts.hitTest = func(x, y int32) HitRegion {
			x, y = int32(float64(x)*a.win.ratio), int32(float64(y)*a.win.ratio)
			if a.win.drv == nil || !a.win.drv.maximized() {
				if v := a.edgeHit(x, y); v != HitNormal {
					return v
				}
			}
			if f == nil {
				return HitNormal
			}
			return f(x, y)
		}
	}
	if _, ok := b.(clientDecorator); ok && !a.cfg.Borderless { // only a driver that may need the bar; others keep their native frame
		opts.hitTest = func(x, y int32) HitRegion {
			return a.chromeHit(int32(float64(x)*a.win.ratio), int32(float64(y)*a.win.ratio))
		}
	}
	if err := b.open(opts); err != nil {
		return nil, err
	}
	if cd, ok := b.(clientDecorator); ok && !a.cfg.Borderless && cd.clientDeco() {
		a.csd.on = true
	}
	a.win.drv, a.rd.pnt = b, b
	if a.win.hideCursor {
		b.setCursorVisible(false) // asked for before the window existed
	}
	if _, ok := b.(textPainter); ok {
		a.rd.square, a.rd.cell = true, true // no rounded corners on a character grid
	}
	return b, nil
}

// serve runs this window's loop on the calling goroutine. ready, if not nil,
// gets the result of opening the window (before any UI-lock work, so a
// caller holding the lock can wait for it).
func (a *App) serve(ready chan<- error) (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	signalled := false
	signal := func(e error) {
		if ready != nil && !signalled {
			signalled = true
			ready <- e
		}
	}
	defer func() { signal(err) }()
	g := a.grp
	b, err := a.open()
	if err != nil {
		return err
	}
	if err := g.add(a); err != nil {
		b.close()
		return err
	}
	root := g.root == a
	if !root {
		defer g.wg.Done()
	}
	// Runs after b.close: the clipboard must not stay on a closed window.
	defer func() {
		uiMu.Lock()
		defer uiMu.Unlock()
		if sys == a.win.drv {
			sys = nil
		}
	}()
	defer b.close()
	defer func() {
		g.remove(a)
		if root {
			g.shutdown()
		}
		a.with(func() {
			a.syncState()
			a.closed.Store(true)
			if f := a.cfg.OnClose; f != nil {
				f()
			}
		})
	}()
	signal(nil)

	a.with(func() {
		a.dirty = true
		a.rd.faces = map[faceKey]font.Face{}
		a.rd.texts = map[textKey]*texture{}
		a.rd.icons = map[string]*texture{}
		a.selText = map[string][]string{}
		a.selSeps = map[string][]string{}
		a.rd.makeCircle()
		a.measure()
		a.draw()
		if !a.cfg.Hidden {
			b.show()
			b.raise() // or the window opens behind the application that started it
		}
		b.startTextInput()
		if f := a.cfg.OnShow; f != nil {
			f()
		}
		a.drain()
	})

	for {
		var wait time.Duration
		var done bool
		a.with(func() {
			wait = 100 * time.Millisecond
			if a.dragArea != nil {
				wait = 20 * time.Millisecond // a drag past the box scrolls it
			}
			done = a.quit
		})
		if done {
			return nil
		}
		b.wait(wait, func(e Event) { a.with(func() { a.event(e) }) })
		a.with(func() {
			a.drain()
			if a.message != "" && !a.msgErr && a.now().Sub(a.msgAt) > 6*time.Second {
				a.message, a.dirty = "", true
			}
			if a.expireToasts() {
				a.dirty = true
			}
			if a.dirty {
				a.draw()
			}
		})
	}
}

// luminance is c's relative brightness, 0 to 1.
func luminance(c RGBA) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
}

// drain runs the posted functions.
func (a *App) drain() {
	a.markUI()
	for _, fn := range a.posts.take() {
		fn()
		a.dirty = true
	}
}

func (a *App) measure() {
	if a.win.drv == nil { // a Sim: the size was set directly
		return
	}
	a.win.measure()
}

// view is the View input goes to: the top modal, else the root or page.
func (a *App) view() View {
	if n := len(a.modals); n > 0 {
		return a.modals[n-1].view
	}
	if a.cfg.Root != nil {
		return a.cfg.Root
	}
	return a.pages[a.page].view
}

// kbKey handles the focus-traversal keys: Tab and Shift+Tab move between
// stops, Enter and Space press a focused button or checkbox, Esc drops the
// keyboard focus. True if it consumed the key.
func (a *App) kbKey(sc int32, ctrl, alt bool) bool {
	moved, fn := a.key(sc, ctrl, alt, shiftHeld)
	if moved {
		a.refocus()
	}
	if fn != nil {
		a.flash()
		fn()
	}
	return moved || fn != nil
}

// refocus redraws without presenting, so widgets that learn whether they
// have the focus while drawing know before the next event of a batch.
func (a *App) refocus() {
	a.render()
	a.dirty = true
}

// give offers e to the current page; true if it handled it.
func (a *App) give(e Event) bool {
	if p := a.active; p != nil && p.Body != nil && len(a.modals) == 0 {
		in := true
		switch e.Kind {
		case EventKey, EventKeyUp, EventText:
		case EventWheel, EventWheelX, EventMouseMove, EventMouseUp:
			in = p.r.has(e.X, e.Y)
		default:
			in = false
		}
		if in && p.Body.Event(e) {
			return true
		}
	}
	return a.view().Event(e)
}

// releaseCovered sends the release to the view that had the press, when a
// modal has opened or closed since, so that no drag is left running in it.
func (a *App) releaseCovered(up Event) {
	if a.pressGen == a.modalGen || a.pressView == nil {
		return
	}
	a.pressGen = a.modalGen
	if p := a.active; p != nil && p.Body != nil {
		p.Body.Event(up)
	}
	a.pressView.Event(up)
}

func (a *App) event(e Event) {
	a.dirty = true
	a.tipEvent(e)
	if e.Kind == EventKey && e.Ctrl && !e.Shift && !e.Alt && e.Key == scZ && a.focus == nil && a.focusArea == nil && a.popup == nil {
		// Ctrl+Z is undo in a text widget; anywhere else a terminal suspends.
		if s, ok := a.win.drv.(interface{ suspend() }); ok {
			s.suspend()
			return
		}
	}
	if a.rd.cell && (e.Kind == EventMouseDown || e.Kind == EventMouseUp || e.Kind == EventMouseMove) {
		// A terminal reports modifiers on the mouse event itself, not as key
		// presses. Terminals keep Shift+click for their own selection, so
		// Alt+click extends a selection too.
		shiftHeld, ctrlHeld = e.Shift || e.Alt, e.Ctrl
	}
	switch e.Kind {
	case eventQuit:
		a.syncState()
		a.quit = true
	case eventCloseRequest:
		if f := a.cfg.OnCloseRequest; f == nil || f() {
			a.syncState()
			a.quit = true
		}
	case eventSettings:
		if a.follow {
			a.applySystem()
		}
	case eventResize:
		a.measure()
		a.syncState()
		if f := a.cfg.OnResize; f != nil {
			f(a.Size())
		}
	case EventFocusLost:
		shiftHeld, ctrlHeld, a.held = false, false, false
		a.give(Event{Kind: EventFocusLost})
	case EventPreedit:
		a.setPreedit(e.Text, int(e.CaretPos))
	case EventText:
		a.ime.pre = preedit{}
		s := e.Text
		if a.pkeys.p != nil && len(a.modals) == 0 {
			break
		}
		if a.give(Event{Kind: EventText, Text: s}) || a.popup != nil {
			break
		}
		if f := a.focus; f != nil {
			if !f.ReadOnly && !f.Disabled {
				typed(f, s)
			}
		} else if t := a.focusArea; t != nil && !t.ReadOnly && !t.Disabled {
			typed(t, s)
		}
	case EventDropFile:
		a.dropData(e.X, e.Y, DragData{Files: e.Files, Text: e.Text})
	case EventDropText:
		a.dropData(e.X, e.Y, DragData{Text: e.Text})
	case eventPastePaths:
		// A terminal has no drag from outside: a dropped file arrives as a
		// paste of its path. A drop zone under the pointer takes it as files,
		// else it is the text pasted.
		a.mx, a.my = e.X, e.Y
		if !a.drag.dropExternal(e.X, e.Y, DragData{Files: e.Files}, a.top()) {
			a.event(Event{Kind: EventText, Text: e.Text})
		}
	case eventDragOver:
		a.dragOver(e.X, e.Y, e.drop, DragData{Files: e.Files, Text: e.Text})
	case eventDragLeave:
		a.drag.cancel()
	case EventKeyUp:
		switch e.Key {
		case 224, 228:
			ctrlHeld = false
		case 225, 229:
			shiftHeld = false
		}
		a.give(Event{Kind: EventKeyUp, Key: e.Key, Alt: e.Alt})
	case EventKey:
		sc, ctrl := e.Key, e.Ctrl
		shiftHeld = e.Shift || sc == 225 || sc == 229
		ctrlHeld = ctrl || sc == 224 || sc == 228
		sc, ctrl, e.Alt = a.editorKey(sc, ctrl, e.Alt)
		ev := Event{Kind: EventKey, Key: sc, Ctrl: ctrl, Shift: shiftHeld, Alt: e.Alt, Repeat: e.Repeat}
		switch {
		case sc == scEscape && a.drag.active && !a.drag.ext:
			a.drag.cancel()
			a.dirty = true
		case a.popup != nil:
			a.popupKey(sc, e.Alt)
		case a.pkeys.p != nil && len(a.modals) == 0:
			a.panelArrow(sc)
		case ctrl && sc == scQ:
			// Quit, unless the view takes Ctrl+Q for itself.
			if !a.give(ev) {
				a.quit = true
			}
		case ctrl && sc == scC && a.tsel.active:
			a.copyText(a.selected_())
		case a.inline != nil && a.inline.editKey(sc, ctrl, e.Alt):
		case sc == scEscape && a.modeEsc && a.give(ev): // Esc ends the mode, not the Tab focus
		case a.kbKey(sc, ctrl, e.Alt):
		case a.give(ev):
		case isMenuKey(ev) && a.contextKey():
		case ctrl && !e.Alt && (sc == scF4 || sc >= scF6 && sc <= scF8) && a.panelKey(sc):
		case sc == scEscape && len(a.modals) > 0:
			a.PopModal()
		case sc == scEscape && a.focusArea != nil: // then Tab moves on
			a.leaveArea()
			a.dirty = true
		case a.focus != nil:
			a.focus.key(sc, ctrl)
		case a.focusArea != nil:
			a.focusArea.key(sc, ctrl, 10)
		}
		a.publishKeySel(sc, ctrl, shiftHeld)
	case EventWheel:
		if p := a.popup; p != nil && p.drop {
			p.first = max(0, p.first-int(e.Wheel)*3)
			a.dirty = true
			break
		}
		if t := a.areaUnderMouse; t != nil && a.popup == nil && shiftHeld && t.maxw > t.gcols {
			t.left = max(0, min(t.left-int(e.Wheel)*3, t.maxw-t.gcols))
			break
		}
		if t := a.areaUnderMouse; t != nil && a.popup == nil && len(t.lines) > int(t.grows) {
			t.top = max(0, min(t.top-int(e.Wheel)*3, len(t.lines)-int(t.grows)))
			break
		}
		a.give(Event{Kind: EventWheel, X: a.mx, Y: a.my, Wheel: e.Wheel})
	case EventWheelX:
		if p := a.popup; p != nil && p.drop {
			break
		}
		if t := a.areaUnderMouse; t != nil && a.popup == nil && t.maxw > t.gcols {
			t.left = max(0, min(t.left+int(e.Wheel)*3, t.maxw-t.gcols))
			break
		}
		a.give(Event{Kind: EventWheelX, X: a.mx, Y: a.my, Wheel: e.Wheel})
	case EventMouseMove:
		a.mx, a.my = int32(float64(e.X)*a.win.ratio), int32(float64(e.Y)*a.win.ratio)
		if a.panelMove() {
			break
		}
		if a.held && a.drag.moveTo(a.mx, a.my) {
			a.dragLeaves()
			a.dirty = true
			break
		}
		a.selDrag()
		a.dragSel()
		if t := a.dragBar; t != nil {
			if t.hbar.on {
				t.left = t.hbar.at(a, t.hx, t.hw, t.gcols, t.maxw, a.mx)
			} else {
				t.top = t.bar.at(a, t.by, t.bh, int(t.grows), len(t.lines), a.my)
			}
		}
		a.give(Event{Kind: EventMouseMove, X: a.mx, Y: a.my, DX: int32(float64(e.DX) * a.win.ratio), DY: int32(float64(e.DY) * a.win.ratio)})
	case EventMouseUp:
		if e.Button == 1 && a.pdrag.p != nil {
			a.pdrag, a.held = panelDrag{}, false
			break
		}
		if e.Button == 1 {
			a.held = false
			if a.pressOn {
				a.pressOn = false
				mx, my := int32(float64(e.X)*a.win.ratio), int32(float64(e.Y)*a.win.ratio)
				if r := a.press; mx >= r.X && mx < r.X+r.W && my >= r.Y && my < r.Y+r.H {
					a.pressFn()
				}
			}
		}
		if t := a.dragBar; t != nil {
			t.hbar.on, t.bar.on = false, false
		}
		a.drag.x, a.drag.y = a.mx, a.my
		if e.Button == 1 {
			a.publishPrimary()
		}
		up := Event{Kind: EventMouseUp, X: a.mx, Y: a.my, Button: e.Button}
		a.releaseCovered(up)
		if a.drag.release(a.top()) {
			a.tsel.drag = false
			a.dragFld, a.dragArea, a.dragBar = nil, nil, nil
			break
		}
		a.tsel.drag = false
		a.dragFld, a.dragArea, a.dragBar = nil, nil, nil
		a.give(up)
	case EventMouseDown:
		a.mx, a.my = int32(float64(e.X)*a.win.ratio), int32(float64(e.Y)*a.win.ratio)
		v := a.view() // a click may close a modal: it still gets the press
		a.pressView, a.pressGen = v, a.modalGen
		if e.Button == 1 {
			a.held = true
		}
		popped := a.popup != nil && (a.mx < a.popup.pass.X || a.mx >= a.popup.pass.X+a.popup.pass.W || a.my < a.popup.pass.Y || a.my >= a.popup.pass.Y+a.popup.pass.H)
		through := popped && a.popup.through
		switch e.Button {
		case 1:
			if a.panelPress() {
				break
			}
			if h := a.selAt(); h != nil && a.popup == nil {
				a.selStart(h, e.Clicks)
				break
			}
			if a.popup == nil {
				a.tsel.active = false
			}
			a.drag.pressAt(a.mx, a.my, a.top())
			a.click(e.Clicks >= 2)
		case 3:
			if h := a.selAt(); h != nil && a.popup == nil {
				a.selMenu(h)
				break
			}
			a.rightClick()
		case 2:
			if a.popup == nil {
				a.middleClick()
			}
		}
		if popped && !through { // a press that used or dismissed a menu is not the page's
			a.pressOn = false
			break
		}
		v.Event(Event{Kind: EventMouseDown, X: a.mx, Y: a.my, Button: e.Button, Clicks: e.Clicks})
	}
}

func (a *App) draw() {
	a.render()
	a.rd.pnt.present()
	a.win.applyCursor()
	if a.rd.frame%300 == 0 {
		a.evict()
	}
}

func (a *App) render() {
	a.rd.frame++
	a.dirty = false
	a.win.beginFrame()
	a.ime.begin()
	a.beginFrame()
	a.beginPointer()
	a.drag.beginDrag()
	a.rowDrag = nil
	a.modeEsc = false
	a.contexts, a.bareAreas = a.contexts[:0], 0
	a.a11yBegin()
	a.beginSelect()
	a.layer = layerPage
	a.onTop = a.onTop[:0]
	a.cover = a.cover[:0]
	for _, p := range a.panels {
		a.cover = append(a.cover, p.r)
	}
	a.rd.pnt.clear(color.NRGBA(a.theme.Background))

	a.csd.h = a.csdHeight()
	oy := a.drawChrome()
	if a.cfg.Root != nil {
		a.cfg.Root.Draw(&Canvas{a}, Rect{0, oy, a.win.w, a.win.h - oy})
	} else {
		// Toolbar: the pages as tabs.
		a.fill(0, oy, a.win.w, a.toolbarH(), a.theme.Bar)
		x := a.padX() + a.ux(a.metrics().PadSmall)
		for i, pg := range a.pages {
			style := ButtonNormal
			if int(a.page) == i {
				style = ButtonOn
			}
			i := page(i)
			x += a.button(pg.name, x, oy+a.uy(2*a.metrics().PadSmall), style, func() { a.page = i }) + a.ux(a.metrics().Gap)
		}

		top := oy + a.toolbarH()
		h := a.win.h - top - a.statusH()
		a.pushClip(0, top, a.win.w, h)
		a.pages[a.page].view.Draw(&Canvas{a}, Rect{0, top, a.win.w, h})
		a.popClip()

		// Status bar: the message, else this frame's Status.
		sy := a.win.h - a.statusH()
		a.fill(0, sy, a.win.w, a.statusH(), a.theme.Bar)
		col, msg := a.theme.Muted, a.message
		if a.msgErr {
			col = a.theme.Error
		}
		if msg == "" {
			msg = a.status
		}
		a.text(msg, a.padX()+a.ux(a.metrics().PadSmall), sy+a.uy(a.metrics().PadSmall)*3/2, 13, false, col)
	}
	a.status = ""
	n := a.contextStops(0)

	a.drawPanels()
	n = a.contextStops(n)

	// Modals over a dim backdrop; only the top one takes input.
	dim := a.theme.Backdrop
	if dim.A == 0 {
		dim = RGBA{0, 0, 0, 140}
	}
	for i, m := range a.modals {
		a.layer = layerPage
		if i == len(a.modals)-1 {
			a.layer = layerModal
		}
		a.fill(0, 0, a.win.w, a.win.h, dim)
		m.view.Draw(&Canvas{a}, Rect{0, 0, a.win.w, a.win.h})
	}
	a.contextStops(n)
	a.layer = layerWindow
	for _, f := range a.onTop {
		f(&Canvas{a})
	}
	a.layer = layerPage

	a.drawPopup()
	a.drawToasts()
	a.drawDrag()
	if a.rowDrag != nil {
		a.rowDrag.drawLifted(&Canvas{a})
	}
	a.drawTooltip()
	a.a11yEnd()
	a.endFrame()
	a.syncIME()
}
