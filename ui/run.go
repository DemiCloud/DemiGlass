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
	Theme *Theme  // nil is DefaultTheme
	Scale float64 // extra UI scale on top of the display's (Settings.Scale); 0 is 1

	// Settings is the app's decoded [gui] table. It sets Theme (when Theme is
	// nil; empty or "system" follows the OS, with the colour overrides applied
	// to both dark and light) and Scale (when Scale is 0). Bad entries are
	// logged and skipped.
	Settings *Settings

	// Root is one View owning the whole window: no pages, toolbar or
	// status bar (Say and Status then show nothing). AddPage is not needed.
	Root       View
	Borderless bool                 // no title bar or frame: draw your own and set HitTest
	HitTest    func(x, y int32) int // a borderless window's regions at x, y in pixels, inside the resize edges the toolkit adds: HitDrag, HitResize*; nil is HitNormal
	Icon       image.Image
	MinSize    Size       // logical pixels; zero is half of Size
	Hidden     bool       // stay hidden until App.Show
	Log        io.Writer  // diagnostics, one line per decision; nil is off (or the file named by $DEMIGLASS_LOG)
	MenuKey    int32      // key that opens a MenuBar's first menu; 0 is F10 (some terminals keep F10 for themselves)
	Maximized  bool       // start maximized; with Size, for restoring state the app saved (Size is the restored size, so save it only while !App.Maximized)
	Pos        *Point     // screen pixels of the window's top-left; nil, or a spot off every screen (a changed monitor layout), lets the OS place it (see App.Position for where it is honoured)
	OnShow     func()     // called once, under the UI lock, after the first frame is drawn: widgets exist, so App.Focus works here
	OnClose    func()     // called once, under the UI lock, when the window has closed
	OnResize   func(Size) // called after the window's size changed, with its logical size
}

// Results for Config.HitTest.
const (
	HitNormal = iota
	HitDrag   // moves the window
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
	Alt, Repeat bool   // EventKey, EventKeyUp
	Text        string // EventText; the file's path for EventDropFile
	Wheel       int32  // EventWheel
	Cursor      int32  // EventPreedit: the IME cursor's byte offset in Text
}

// EventKind is what an Event is.
type EventKind int

const (
	EventKey EventKind = iota
	EventText
	EventWheel
	EventMouseDown
	EventMouseUp
	EventMouseMove
	EventKeyUp
	EventDropFile // a file dropped on the window: Text is its path
	EventPreedit  // an input method is composing Text, its cursor at byte offset Cursor; empty Text ends it
)

// Scancodes for Event.Key.
const (
	KeyReturn    = scReturn
	KeyEscape    = scEscape
	KeyBackspace = scBackspace
	KeyTab       = scTab
	KeyF5        = scF5
	KeyF10       = scF10
	KeyLAlt      = scLAlt
	KeyRAlt      = scRAlt
	KeyDelete    = scDelete
	KeyHome      = scHome
	KeyEnd       = scEnd
	KeyPageUp    = scPageUp
	KeyPageDown  = scPageDown
	KeyRight     = scRight
	KeyLeft      = scLeft
	KeyDown      = scDown
	KeyUp        = scUp
)

type pageEntry struct {
	name string
	view View
}

const (
	scF10  = 67
	scLAlt = 226
	scRAlt = 230
)

// New returns an app; Run opens its window.
func New(cfg Config) *App {
	if cfg.Size.W <= 0 || cfg.Size.H <= 0 {
		cfg.Size = Size{900, 680}
	}
	if cfg.Log == nil {
		cfg.Log = envLog()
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
	a := &App{cfg: cfg, theme: DefaultTheme(), dirty: true, ratio: 1}
	if s := cfg.Settings; s != nil && s.Rounded != nil && !*s.Rounded {
		a.square = true
	}
	if s := cfg.Settings; s != nil {
		var err error
		if a.fontRegular, err = loadFont(s.Font); err != nil {
			warn = append(warn, err)
		}
		if a.fontBold, err = loadFont(s.FontBold); err != nil {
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
func (a *App) SetTheme(t Theme) { a.theme, a.dirty, a.follow = t, true, false }

// FollowSystem uses dark or light as the OS is set to, now and whenever it
// changes. Where the OS doesn't say, it uses dark. It also follows the OS's
// text size where there is one (Windows: Settings > Accessibility > Text
// size), scaling text and the row and control heights drawn from it,
// but not padding or window chrome. Call it on the UI goroutine; SetTheme
// stops it.
func (a *App) FollowSystem(dark, light Theme) {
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
	a.postMu.Lock()
	a.posts = append(a.posts, fn)
	a.postMu.Unlock()
	if a.drv != nil {
		a.drv.wake()
	}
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
	a.Post(func() {
		if a.drv != nil {
			a.drv.show()
			a.drv.raise()
		}
	})
}

// Raise brings the window to the front, restoring it if minimized. Safe
// from any goroutine.
func (a *App) Raise() {
	a.Post(func() {
		if a.drv != nil {
			a.drv.raise()
		}
	})
}

// Window state; call these on the UI goroutine (see Post).

// SetTitle sets the window's title.
func (a *App) SetTitle(s string) {
	a.cfg.Title = s
	if !a.onUI() {
		a.Post(func() { a.SetTitle(s) })
	} else if a.drv != nil {
		a.drv.setTitle(s)
	}
}

// edgeHit is the resize region of a borderless window at x, y: a band
// 4 logical pixels wide inside its edges, with 16-pixel corners.
func (a *App) edgeHit(x, y int32) int {
	e, c := a.px(4), a.px(16)
	left, right, top, bottom := x < e, x >= a.w-e, y < e, y >= a.h-e
	nearL, nearR, nearT, nearB := x < c, x >= a.w-c, y < c, y >= a.h-c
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
	return a.drv != nil && a.drv.maximized()
}

// Position reports the window's top-left on the screen, in pixels, for an app
// that saves it (Config.Pos restores it). ok is false where the platform has
// no such position: Wayland's compositor owns placement, and a terminal has
// no window to place. (macOS reports points, untested.) On X11 the window manager may shift a new window by its
// frame, so a restored position can drift a little. While the window is
// maximized or minimized the position is not the restored one: save it only
// when !Maximized.
func (a *App) Position() (p Point, ok bool) {
	if a.drv == nil {
		return Point{}, false
	}
	return a.drv.position()
}

// Maximize maximizes the window.
func (a *App) Maximize() {
	if !a.onUI() {
		a.Post(a.Maximize)
	} else if a.drv != nil {
		a.drv.maximize()
	}
}

// Restore undoes Maximize or Minimize.
func (a *App) Restore() {
	if !a.onUI() {
		a.Post(a.Restore)
	} else if a.drv != nil {
		a.drv.restore()
	}
}

// Minimize minimizes the window.
func (a *App) Minimize() {
	if !a.onUI() {
		a.Post(a.Minimize)
	} else if a.drv != nil {
		a.drv.minimize()
	}
}

// WindowHandle is the window's native handle (its HWND on Windows), or 0.
func (a *App) WindowHandle() uintptr {
	if a.drv == nil {
		return 0
	}
	return a.drv.windowHandle()
}

// Scale is device pixels per logical pixel: the display's DPI on Windows,
// the renderer's high-DPI ratio elsewhere.
func (a *App) Scale() float64 { return a.scale }

// Clipboard is the clipboard's text. Call it after Run has started.
func (a *App) Clipboard() string { return getClipboard() }

// SetClipboard puts s on the clipboard. Call it after Run has started.
func (a *App) SetClipboard(s string) { clipboard(s) }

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
		borderless: a.cfg.Borderless, maximized: a.cfg.Maximized, pos: a.cfg.Pos, icon: a.cfg.Icon,
		dark: luminance(a.theme.Background) < 0.5,
		a11y: a.newBridge(),
		frame: func() { // from the window procedure, inside wait, where the lock is not held
			a.with(func() {
				if a.drv != nil && !a.quit {
					a.measure()
					a.draw()
				}
			})
		},
	}
	if a.cfg.Borderless { // edges resize, as a framed window's do; HitTest decides the rest
		f := a.cfg.HitTest
		opts.hitTest = func(x, y int32) int {
			x, y = int32(float64(x)*a.ratio), int32(float64(y)*a.ratio)
			if a.drv == nil || !a.drv.maximized() {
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
	if err := b.open(opts); err != nil {
		return nil, err
	}
	a.drv, a.pnt = b, b
	if _, ok := b.(textPainter); ok {
		a.square, a.cell = true, true // no rounded corners on a character grid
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
	defer b.close()
	defer func() {
		g.remove(a)
		if root {
			g.shutdown()
		}
		a.with(func() {
			a.closed.Store(true)
			if f := a.cfg.OnClose; f != nil {
				f()
			}
		})
	}()
	signal(nil)

	a.with(func() {
		a.dirty = true
		a.faces = map[faceKey]font.Face{}
		a.texts = map[textKey]*texture{}
		a.icons = map[string]*texture{}
		a.selText = map[string][]string{}
		a.selSeps = map[string][]string{}
		a.makeCircle()
		a.measure()
		a.draw()
		if !a.cfg.Hidden {
			b.show()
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
	a.postMu.Lock()
	fns := a.posts
	a.posts = nil
	a.postMu.Unlock()
	for _, fn := range fns {
		fn()
		a.dirty = true
	}
}

func (a *App) measure() {
	ww, _, pw, ph, dpi := a.drv.size()
	a.w, a.h = pw, ph
	ratio := 1.0
	if ww > 0 {
		ratio = float64(a.w) / float64(ww)
	}
	scale := ratio * dpi
	if a.cfg.Scale > 0 {
		scale *= a.cfg.Scale
	}
	a.ratio = ratio
	if scale != a.scale {
		a.scale = scale
		a.clearCaches()
	}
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
	if ctrl || alt || a.focusArea != nil {
		return false
	}
	switch {
	case sc == scTab && shiftHeld:
		return a.tabMove(-1)
	case sc == scTab:
		return a.tabMove(1)
	case a.focusKey != nil && sc == scEscape:
		a.focusKey = nil
		a.refocus()
		return true
	case a.focusKey != nil && (sc == scReturn || sc == scKPEnter || sc == scSpace):
		if i := a.stopIndex(); i >= 0 {
			if s := a.stops[i]; s.fld == nil && s.fn != nil {
				s.fn()
				return true
			}
		}
	}
	return false
}

// stopIndex is the place in stops of the keyboard-focused stop, or -1.
func (a *App) stopIndex() int {
	if a.focusKey == nil {
		return -1
	}
	for i, s := range a.stops {
		if s.key == a.focusKey {
			return i
		}
	}
	return -1
}

// refocus redraws without presenting, so widgets that learn whether they
// have the focus while drawing know before the next event of a batch.
func (a *App) refocus() {
	a.render()
	a.dirty = true
}

// tabMove moves the keyboard focus d stops, wrapping; a Field stop gets
// the text focus, any other blurs it. It walks the stops of the last frame
// by key, so it is right however many events came since.
func (a *App) tabMove(d int) bool {
	n := len(a.stops)
	if n == 0 {
		return false
	}
	i := a.stopIndex()
	if i < 0 {
		i = -1
		if d < 0 {
			i = n
		}
		if a.focus != nil {
			for j, s := range a.stops {
				if s.fld == a.focus {
					i = j
				}
			}
		}
	}
	i = (i + d + n) % n
	a.focusKey = a.stops[i].key
	a.focus, a.focusArea = a.stops[i].fld, nil
	a.refocus()
	return true
}

// give offers e to the current page; true if it handled it.
func (a *App) give(e Event) bool { return a.view().Event(e) }

func (a *App) event(e Event) {
	a.dirty = true
	a.tipEvent(e)
	if e.Kind == EventKey && e.Ctrl && !e.Shift && !e.Alt && e.Key == scZ && a.focus == nil && a.focusArea == nil && a.popup == nil {
		// Ctrl+Z is undo in a text widget; anywhere else a terminal suspends.
		if s, ok := a.drv.(interface{ suspend() }); ok {
			s.suspend()
			return
		}
	}
	if a.cell && (e.Kind == EventMouseDown || e.Kind == EventMouseUp || e.Kind == EventMouseMove) {
		// A terminal reports modifiers on the mouse event itself, not as key
		// presses. Terminals keep Shift+click for their own selection, so
		// Alt+click extends a selection too.
		shiftHeld, ctrlHeld = e.Shift || e.Alt, e.Ctrl
	}
	switch e.Kind {
	case eventQuit:
		a.quit = true
	case eventSettings:
		if a.follow {
			a.applySystem()
		}
	case eventResize:
		a.measure()
		if f := a.cfg.OnResize; f != nil {
			f(a.Size())
		}
	case EventPreedit:
		a.setPreedit(e.Text, int(e.Cursor))
	case EventText:
		a.pre = preedit{}
		s := e.Text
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
		a.give(Event{Kind: EventDropFile, Text: e.Text})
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
		ev := Event{Kind: EventKey, Key: sc, Ctrl: ctrl, Shift: shiftHeld, Alt: e.Alt, Repeat: e.Repeat}
		switch {
		case a.popup != nil:
			a.popupKey(sc, e.Alt)
		case ctrl && sc == scQ:
			a.quit = true
		case ctrl && sc == scC && a.tsel.active:
			a.copyText(a.selected_())
		case a.kbKey(sc, ctrl, e.Alt):
		case a.give(ev):
		case sc == scEscape && len(a.modals) > 0:
			a.PopModal()
		case a.focus != nil:
			a.focus.key(sc, ctrl)
		case a.focusArea != nil:
			a.focusArea.key(sc, ctrl, 10)
		}
	case EventWheel:
		if t := a.areaUnderMouse; t != nil && a.popup == nil && len(t.lines) > int(t.grows) {
			t.top = max(0, min(t.top-int(e.Wheel)*3, len(t.lines)-int(t.grows)))
			break
		}
		a.give(Event{Kind: EventWheel, X: a.mx, Y: a.my, Wheel: e.Wheel})
	case EventMouseMove:
		a.mx, a.my = int32(float64(e.X)*a.ratio), int32(float64(e.Y)*a.ratio)
		a.selDrag()
		a.dragSel()
		if t := a.dragBar; t != nil {
			t.top = t.bar.at(a, t.by, t.bh, int(t.grows), len(t.lines), a.my)
		}
		a.give(Event{Kind: EventMouseMove, X: a.mx, Y: a.my})
	case EventMouseUp:
		a.tsel.drag = false
		a.dragFld, a.dragArea, a.dragBar = nil, nil, nil
		a.give(Event{Kind: EventMouseUp, X: a.mx, Y: a.my, Button: e.Button})
	case EventMouseDown:
		a.mx, a.my = int32(float64(e.X)*a.ratio), int32(float64(e.Y)*a.ratio)
		v := a.view() // a click may close a modal: it still gets the press
		popped := a.popup != nil
		switch e.Button {
		case 1:
			if h := a.selAt(); h != nil && a.popup == nil {
				a.selStart(h, e.Clicks)
				break
			}
			if a.popup == nil {
				a.tsel.active = false
			}
			a.click(e.Clicks >= 2)
		case 3:
			if h := a.selAt(); h != nil && a.popup == nil {
				a.selMenu(h)
				break
			}
			a.rightClick()
		}
		if popped { // a press that used or dismissed a menu is not the page's
			break
		}
		v.Event(Event{Kind: EventMouseDown, X: a.mx, Y: a.my, Button: e.Button, Clicks: e.Clicks})
	}
}

func (a *App) draw() {
	a.render()
	a.pnt.present()
	if a.drv != nil && a.cursor != a.curSet {
		a.drv.setCursor(a.cursor)
		a.curSet = a.cursor
	}
	if a.frame%300 == 0 {
		a.evict()
	}
}

func (a *App) render() {
	a.frame++
	a.dirty = false
	a.cursor = CursorArrow
	a.imeOn = false
	a.focusSeen = false
	a.hits = a.hits[:0]
	a.stops = a.stops[:0]
	a.a11yBegin()
	clear(a.stopN)
	a.selHits = a.selHits[:0]
	a.areaUnderMouse = nil
	clear(a.selText)
	clear(a.selSeps)
	a.layer = layerPage
	a.pnt.clear(color.NRGBA(a.theme.Background))

	if a.cfg.Root != nil {
		a.cfg.Root.Draw(&Canvas{a}, Rect{0, 0, a.w, a.h})
	} else {
		// Toolbar: the pages as tabs.
		a.fill(0, 0, a.w, a.toolbarH(), a.theme.Bar)
		x := a.padX() + a.ux(a.metrics().PadSmall)
		for i, pg := range a.pages {
			style := btnNormal
			if int(a.page) == i {
				style = btnOn
			}
			i := page(i)
			x += a.button(pg.name, x, a.uy(2*a.metrics().PadSmall), style, func() { a.page = i }) + a.ux(a.metrics().Gap)
		}

		top := a.toolbarH()
		h := a.h - top - a.statusH()
		a.pushClip(0, top, a.w, h)
		a.pages[a.page].view.Draw(&Canvas{a}, Rect{0, top, a.w, h})
		a.popClip()

		// Status bar: the message, else this frame's Status.
		sy := a.h - a.statusH()
		a.fill(0, sy, a.w, a.statusH(), a.theme.Bar)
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
		a.fill(0, 0, a.w, a.h, dim)
		m.view.Draw(&Canvas{a}, Rect{0, 0, a.w, a.h})
	}
	a.layer = layerPage

	a.drawPopup()
	a.drawToasts()
	a.drawTooltip()
	a.a11yEnd()
	if !a.focusSeen {
		// The focused editor left the tree: drop the pointer, don't keep typing into it.
		a.focus, a.focusArea = nil, nil
	}
	a.syncIME()
}
