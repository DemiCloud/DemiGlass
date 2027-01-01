package ui

import (
	"errors"
	"sync"
)

// uiMu serializes every app callback across windows. It is held while a
// window handles events, drains posts and draws, and not while it waits
// for the OS. uiHolder is the window holding it.
var (
	uiMu     sync.Mutex
	uiHolder *App
)

// with runs fn holding the UI lock, as this window.
func (a *App) with(fn func()) {
	uiMu.Lock()
	uiHolder = a
	sys, shiftHeld, ctrlHeld = a.win.drv, a.shiftDn, a.ctrlDn
	defer func() {
		a.shiftDn, a.ctrlDn = shiftHeld, ctrlHeld
		uiHolder = nil
		uiMu.Unlock()
	}()
	fn()
}

// onUI reports whether the caller is inside a's own callback, where native
// calls on a's window are safe; from another window's callback they would
// block on a thread that waits for the lock.
func (a *App) onUI() bool { return uiHolder == nil || uiHolder == a }

// group is the windows of one Run.
type group struct {
	mu      sync.Mutex
	apps    map[*App]struct{}
	root    *App
	closing bool
	wg      sync.WaitGroup // the child windows' loops
}

func (g *group) add(a *App) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closing {
		return errors.New("ui: the app is closing")
	}
	g.apps[a] = struct{}{}
	if a != g.root {
		g.wg.Add(1)
	}
	return nil
}

func (g *group) remove(a *App) {
	g.mu.Lock()
	delete(g.apps, a)
	g.mu.Unlock()
}

func (g *group) list() []*App {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]*App, 0, len(g.apps))
	for a := range g.apps {
		out = append(out, a)
	}
	return out
}

// shutdown closes every child window and waits for their loops to end.
func (g *group) shutdown() {
	g.mu.Lock()
	g.closing = true
	g.mu.Unlock()
	for _, a := range g.list() {
		a.Quit()
	}
	g.wg.Wait()
}

// NewWindow opens another top-level window, with its own widget tree, focus
// and modals, running its own loop. The child shares the UI lock, so all
// callbacks stay serialized, and starts from this window's theme, scale and
// icon unless cfg sets them. It returns once the window is open, and may be
// called from any callback. Child.Quit closes only the child; the child's
// Config.OnClose runs when it is gone. When Run returns every child is closed.
// Call it on the UI goroutine (see Post), after Run has started.
func (a *App) NewWindow(cfg Config) (*App, error) {
	a.assertUI("NewWindow")
	g := a.grp
	if g == nil {
		return nil, errors.New("ui: NewWindow before Run")
	}
	if cfg.Icon == nil {
		cfg.Icon = a.cfg.Icon
	}
	inherit := cfg.Theme == nil && cfg.Settings == nil
	if inherit && cfg.Scale == 0 {
		cfg.Scale = a.cfg.Scale
	}
	c := New(cfg)
	c.grp = g
	if inherit {
		c.theme, c.follow, c.sysDark, c.sysLight = a.theme, a.follow, a.sysDark, a.sysLight
		if c.follow {
			c.watchOS()
		}
		c.rd.square, c.rd.fontRegular, c.rd.fontBold = a.rd.square, a.rd.fontRegular, a.rd.fontBold
	}
	ready := make(chan error, 1)
	go func() { _ = c.serve(ready) }()
	if err := <-ready; err != nil {
		return nil, err
	}
	return c, nil
}

// PostAll runs fn on a UI goroutine, under the UI lock, then redraws every
// window. Safe from any goroutine.
func (a *App) PostAll(fn func()) {
	g := a.grp
	if g == nil {
		a.Post(fn)
		return
	}
	apps := g.list()
	if len(apps) == 0 {
		return
	}
	t := apps[0]
	for _, w := range apps {
		if w == a {
			t = a
		}
	}
	t.Post(func() {
		fn()
		for _, w := range g.list() {
			w.Invalidate()
		}
	})
}

// Size is the window's size in logical pixels.
func (a *App) Size() Size {
	if a.win.scale <= 0 {
		return Size{}
	}
	return Size{int32(float64(a.win.w)/a.win.scale + .5), int32(float64(a.win.h)/a.win.scale + .5)}
}
