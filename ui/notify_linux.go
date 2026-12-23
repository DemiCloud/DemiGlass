//go:build linux

package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// A notification on Linux is a call to org.freedesktop.Notifications on the
// session bus. The connection stays open so the daemon's ActionInvoked signal
// (the click) can come back to the app.

const (
	notifyName  = "org.freedesktop.Notifications"
	notifyPath  = "/org/freedesktop/Notifications"
	notifyIface = "org.freedesktop.Notifications"
)

var notifyState struct {
	sync.Mutex
	conn    *dbus.Conn
	click   map[uint32]func() // click handlers by notification id
	post    func(func())
	started bool
}

// notifyArgs is the actions, hints and timeout (ms; -1 the daemon's default,
// 0 never) Notify takes for n.
func notifyArgs(n Notification) (actions []string, hints map[string]dbus.Variant, timeout int32) {
	actions = []string{}
	if n.OnClick != nil {
		actions = []string{"default", "Open"}
	}
	urgency, timeout := byte(1), int32(-1)
	if n.Urgent {
		urgency, timeout = 2, 0
	}
	// sound-name asks the daemon for the theme's notification sound.
	return actions, map[string]dbus.Variant{"urgency": dbus.MakeVariant(urgency), "sound-name": dbus.MakeVariant("message-new-instant")}, timeout
}

// notifyWait is how long a daemon gets to answer before the notification is
// given up on.
const notifyWait = 3 * time.Second

// sessionBusHere reports whether a session bus can be expected, without
// touching it.
func sessionBusHere() bool {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		return true
	}
	_, err := os.Stat(fmt.Sprintf("/run/user/%d/bus", os.Getuid()))
	return err == nil
}

// dbusNotify queues n for a background goroutine, so a slow or stuck bus or
// daemon never holds the UI, and reports whether a session bus is there. If
// delivery fails, failed runs on the UI goroutine through post.
func dbusNotify(n Notification, post func(func()), failed func()) bool {
	if !sessionBusHere() {
		return false
	}
	go func() {
		if !notifySend(n, post) && failed != nil {
			post(failed)
		}
	}()
	return true
}

// notifySend connects (once), sends n and records its click handler.
func notifySend(n Notification, post func(func())) bool {
	s := &notifyState
	s.Lock()
	defer s.Unlock()
	if s.conn == nil {
		c, err := dbus.ConnectSessionBus()
		if err != nil {
			return false
		}
		s.conn, s.click = c, map[uint32]func(){}
	}
	s.post = post
	if !s.started {
		if err := s.conn.AddMatchSignal(dbus.WithMatchObjectPath(notifyPath), dbus.WithMatchInterface(notifyIface)); err != nil {
			return false
		}
		ch := make(chan *dbus.Signal, 16)
		s.conn.Signal(ch)
		go notifySignals(ch)
		s.started = true
	}
	actions, hints, timeout := notifyArgs(n)
	ctx, cancel := context.WithTimeout(context.Background(), notifyWait)
	defer cancel()
	var id uint32
	err := s.conn.Object(notifyName, notifyPath).CallWithContext(ctx, notifyIface+".Notify", 0,
		filepath.Base(os.Args[0]), uint32(0), "", n.Title, n.Body, actions, hints, timeout).Store(&id)
	if err != nil {
		return false
	}
	if n.OnClick != nil {
		s.click[id] = n.OnClick
	}
	return true
}

func notifySignals(ch chan *dbus.Signal) {
	for sig := range ch {
		switch sig.Name {
		case notifyIface + ".ActionInvoked":
			if len(sig.Body) == 2 {
				id, _ := sig.Body[0].(uint32)
				notifyAction(id)
			}
		case notifyIface + ".NotificationClosed":
			if len(sig.Body) >= 1 {
				id, _ := sig.Body[0].(uint32)
				notifyForget(id)
			}
		}
	}
}

// notifyAction runs the click handler of notification id, once.
func notifyAction(id uint32) {
	s := &notifyState
	s.Lock()
	f, post := s.click[id], s.post
	delete(s.click, id)
	s.Unlock()
	if f != nil && post != nil {
		post(f)
	}
}

func notifyForget(id uint32) {
	s := &notifyState
	s.Lock()
	delete(s.click, id)
	s.Unlock()
}
