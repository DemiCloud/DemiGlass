package ui

import "image"

// Tray is an icon in the system notification area (the Windows tray, a Linux
// status notifier). It is opt-in: nothing appears unless the app calls
// App.SetTray, and the app picks the icon.
type Tray struct {
	Icon    image.Image // nil removes the icon
	Tooltip string
	Menu    []MenuItem // shown on a right click; Do runs on the UI goroutine
	OnClick func()     // left click; typically toggles the window
}

// trayDriver is implemented by drivers that can show a Tray and hide the
// window from the taskbar.
type trayDriver interface {
	// setTray shows, updates (t again) or removes (nil) the icon; post runs a
	// function on the UI goroutine. It reports whether the icon is shown.
	setTray(t *Tray, post func(func())) bool
	// hide hides the window, off the taskbar; show brings it back.
	hide()
}

// SetTray shows t in the notification area, replaces it if one is shown, or
// removes it for nil. Call it on the UI goroutine (see Post), after the window
// exists, as OnShow does. It reports whether the platform has one (Windows, and
// terminals have none yet): when false, keep a normal window.
func (a *App) SetTray(t *Tray) bool {
	if d, is := trayOf(a.drv); is {
		return d.setTray(t, a.Post)
	}
	return false
}

// Hide hides the window from the screen and the taskbar; Show brings it
// back. Pair it with SetTray, or nothing can show the window again.
func (a *App) Hide() {
	a.Post(func() {
		if d, is := trayOf(a.drv); is {
			d.hide()
		}
	})
}

// trayOf is d's tray support, looking through the soft painter's wrapper.
func trayOf(d any) (trayDriver, bool) {
	if s, ok := d.(*softBackend); ok {
		d = s.driver
	}
	t, ok := d.(trayDriver)
	return t, ok
}
