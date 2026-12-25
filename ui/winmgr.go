package ui

// windowManager owns the native window: the driver, its size and scale, the
// cursor shape and the window commands. It holds no *App; what it must tell
// the app (a new scale) goes through callbacks, and what it needs (posting,
// the UI-goroutine check) comes in as functions.
type windowManager struct {
	drv   driver // nil until Run opens the window
	w, h  int32  // size in device pixels
	ratio float64
	scale float64
	extra float64 // Config.Scale: an extra factor on the display's scale

	cursor, curSet Cursor // the shape the page asked for this frame, and the one applied
	hideCursor     bool   // App.SetCursorVisible(false)

	post     func(func()) // runs on the UI goroutine
	onUI     func() bool  // the caller is on the UI goroutine
	rescaled func()       // the scale changed
}

// measure reads the window's size and scale from the driver.
func (m *windowManager) measure() {
	ww, _, pw, ph, dpi := m.drv.size()
	m.w, m.h = pw, ph
	ratio := 1.0
	if ww > 0 {
		ratio = float64(m.w) / float64(ww)
	}
	scale := ratio * dpi
	if m.extra > 0 {
		scale *= m.extra
	}
	m.ratio = ratio
	if scale != m.scale {
		m.scale = scale
		if m.rescaled != nil {
			m.rescaled()
		}
	}
}

// applyCursor sends the cursor shape asked for this frame to the window, if
// it changed.
func (m *windowManager) applyCursor() {
	if m.drv != nil && m.cursor != m.curSet {
		m.drv.setCursor(m.cursor)
		m.curSet = m.cursor
	}
}

// setCursorVisible hides or shows the pointer over the window; it runs on the
// UI goroutine and is kept for a window not yet open.
func (m *windowManager) setCursorVisible(v bool) {
	var run func()
	run = func() {
		if !m.onUI() {
			m.post(run)
			return
		}
		m.hideCursor = !v
		if m.drv != nil {
			m.drv.setCursorVisible(v)
		}
	}
	run()
}

// beginFrame drops last frame's cursor request: the arrow unless a widget asks.
func (m *windowManager) beginFrame() { m.cursor = CursorArrow }

// wake makes the driver's loop return; a no-op before the window exists.
func (m *windowManager) wake() {
	if m.drv != nil {
		m.drv.wake()
	}
}

func (m *windowManager) show() {
	if m.drv != nil {
		m.drv.show()
		m.drv.raise()
	}
}

func (m *windowManager) raise() {
	if m.drv != nil {
		m.drv.raise()
	}
}

func (m *windowManager) setTitle(s string) {
	if m.drv != nil {
		m.drv.setTitle(s)
	}
}

func (m *windowManager) maximized() bool { return m.drv != nil && m.drv.maximized() }

func (m *windowManager) position() (Point, bool) {
	if m.drv == nil {
		return Point{}, false
	}
	return m.drv.position()
}

func (m *windowManager) handle() uintptr {
	if m.drv == nil {
		return 0
	}
	return m.drv.windowHandle()
}

// command runs fn on the window, now on the UI goroutine or posted to it.
func (m *windowManager) command(fn func(driver)) {
	var run func()
	run = func() {
		if !m.onUI() {
			m.post(run)
		} else if m.drv != nil {
			fn(m.drv)
		}
	}
	run()
}

func (m *windowManager) setTray(t *Tray) bool {
	if d, is := trayOf(m.drv); is {
		return d.setTray(t, m.post)
	}
	return false
}

func (m *windowManager) notify(n Notification, failed func()) bool {
	if d, is := notifierOf(m.drv); is {
		return d.notify(n, m.post, failed)
	}
	return false
}

func (m *windowManager) hide() {
	m.post(func() {
		if d, is := trayOf(m.drv); is {
			d.hide()
		}
	})
}

// dropEffect tells a drag from another application what dropping would do.
func (m *windowManager) dropEffect(e DropEffect) {
	if d, ok := m.drv.(dropEffector); ok {
		d.setDropEffect(e)
	}
}

// dragOut hands a drag that left the window to the OS, if the driver can.
func (m *windowManager) dragOut(d DragData) bool {
	o, ok := m.drv.(dragOuter)
	return ok && o.dragOut(d)
}
