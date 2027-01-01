//go:build linux

package ui

import (
	"sync/atomic"

	"github.com/godbus/dbus/v5"
)

// startAtspi joins the window to the accessibility bus in the background and
// returns a function that leaves it. Where there is no accessibility bus or no
// screen reader has asked for one, it does nothing. Safe to call with a nil br.
func startAtspi(br *a11yBridge, title string) (stop func()) {
	if br == nil {
		return func() {}
	}
	var cur atomic.Pointer[atspi]
	br.focus = func(i int) {
		if s := cur.Load(); s != nil {
			s.focused(i)
		}
	}
	br.alert = func(text string) {
		if s := cur.Load(); s != nil {
			s.announce(text)
		}
	}
	br.restructure = func(old, now []Node) {
		if s := cur.Load(); s != nil {
			s.restructured(old, now)
		}
	}
	br.changed = func(c []a11yChange) {
		if s := cur.Load(); s != nil {
			s.changed(c)
		}
	}
	go func() {
		conn, err := dialA11yBus()
		if err != nil {
			return
		}
		s, err := newAtspi(conn, br, title)
		if err != nil || s.register() != nil {
			_ = conn.Close()
			return
		}
		cur.Store(s)
		br.post(br.enable)
	}()
	return func() {
		if s := cur.Swap(nil); s != nil {
			s.close()
		}
	}
}

// dialA11yBus connects to the accessibility bus if the session says a screen
// reader stack is enabled (org.a11y.Status IsEnabled).
func dialA11yBus() (*dbus.Conn, error) {
	sess, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	defer func() { _ = sess.Close() }()
	obj := sess.Object("org.a11y.Bus", "/org/a11y/bus")
	var on dbus.Variant
	if obj.Call(dbusProps+".Get", 0, "org.a11y.Status", "IsEnabled").Store(&on) != nil || on.Value() != true {
		return nil, dbus.ErrClosed
	}
	var addr string
	if err := obj.Call("org.a11y.Bus.GetAddress", 0).Store(&addr); err != nil {
		return nil, err
	}
	return dbus.Connect(addr)
}
