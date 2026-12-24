package ui

// Notification is a message the operating system shows outside the window: a
// toast on Windows, a desktop notification on Linux.
type Notification struct {
	Title   string
	Body    string
	Urgent  bool   // a warning rather than plain information
	OnClick func() // the user clicked the notification; runs on the UI goroutine
}

// notifier is implemented by drivers that can raise an OS notification.
type notifier interface {
	// notify shows n and reports whether the platform took it; post runs a
	// function on the UI goroutine. A driver that delivers in the background
	// calls failed (through post) if delivery then fails.
	notify(n Notification, post func(func()), failed func()) bool
}

// Notify shows n as an OS notification: a toast on Windows (with or without a
// tray icon), a desktop notification on Linux. It never blocks the UI. Where
// the platform has none (macOS, terminals), or the OS refuses it, Notify shows
// the title and body as a Toast instead. It reports whether the OS notification
// was sent; on Linux that is "a session bus is there", and a daemon that then
// fails still gets the Toast. Call it on the UI goroutine (see Post).
func (a *App) Notify(n Notification) bool {
	a.assertUI("Notify")
	failed := func() { a.Toast(notifyText(n)) }
	if a.win.notify(n, failed) {
		return true
	}
	failed()
	return false
}

// notifyText is n as one line of toast text.
func notifyText(n Notification) string {
	if n.Title == "" {
		return n.Body
	}
	if n.Body == "" {
		return n.Title
	}
	return n.Title + ": " + n.Body
}

// notifierOf is d's notification support, looking through the soft painter's
// wrapper.
func notifierOf(d any) (notifier, bool) {
	if s, ok := d.(*softBackend); ok {
		d = s.driver
	}
	n, ok := d.(notifier)
	return n, ok
}
