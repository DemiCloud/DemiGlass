//go:build linux

package ui

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
)

// The desktop's appearance settings come from the XDG settings portal
// (org.freedesktop.appearance: color-scheme 1 dark, 2 light, 0 no preference;
// contrast 1 more). Without a session bus or a portal the OS says nothing.

const (
	portalName  = "org.freedesktop.portal.Desktop"
	portalPath  = "/org/freedesktop/portal/desktop"
	portalIface = "org.freedesktop.portal.Settings"
	portalNS    = "org.freedesktop.appearance"
)

type portalSettings struct {
	scheme   atomic.Uint32 // color-scheme
	contrast atomic.Uint32
	ok       atomic.Bool // the portal answered
	mu       sync.Mutex
	onChange []func()
	conn     *dbus.Conn
}

// newPortalSettings connects with connect, reads the settings and follows
// their changes. It returns with ok false when there is no portal.
func newPortalSettings(connect func() (*dbus.Conn, error)) *portalSettings {
	p := &portalSettings{}
	conn, err := connect()
	if err != nil {
		return p
	}
	p.conn = conn
	obj := conn.Object(portalName, portalPath)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if v, ok := p.read(ctx, obj, "color-scheme"); ok {
		p.scheme.Store(v)
		p.ok.Store(true)
	} else {
		return p
	}
	if v, ok := p.read(ctx, obj, "contrast"); ok {
		p.contrast.Store(v)
	}
	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(portalPath), dbus.WithMatchInterface(portalIface),
		dbus.WithMatchMember("SettingChanged")); err != nil {
		return p
	}
	ch := make(chan *dbus.Signal, 8)
	conn.Signal(ch)
	go p.watch(ch)
	return p
}

func (p *portalSettings) read(ctx context.Context, obj dbus.BusObject, key string) (uint32, bool) {
	var v dbus.Variant
	if err := obj.CallWithContext(ctx, portalIface+".Read", 0, portalNS, key).Store(&v); err != nil {
		return 0, false
	}
	return portalUint(v)
}

// portalUint unwraps the variant-in-variant that Read returns.
func portalUint(v dbus.Variant) (uint32, bool) {
	if inner, ok := v.Value().(dbus.Variant); ok {
		v = inner
	}
	n, ok := v.Value().(uint32)
	return n, ok
}

func (p *portalSettings) watch(ch <-chan *dbus.Signal) {
	for s := range ch {
		if s.Name != portalIface+".SettingChanged" || len(s.Body) < 3 {
			continue
		}
		ns, _ := s.Body[0].(string)
		key, _ := s.Body[1].(string)
		v, _ := s.Body[2].(dbus.Variant)
		n, ok := portalUint(v)
		if ns != portalNS || !ok {
			continue
		}
		switch key {
		case "color-scheme":
			p.scheme.Store(n)
		case "contrast":
			p.contrast.Store(n)
		default:
			continue
		}
		p.mu.Lock()
		fns := append([]func(){}, p.onChange...)
		p.mu.Unlock()
		for _, f := range fns {
			f()
		}
	}
}

func (p *portalSettings) watchChanges(f func()) {
	p.mu.Lock()
	p.onChange = append(p.onChange, f)
	p.mu.Unlock()
}

func (p *portalSettings) dark() (dark, ok bool) {
	if !p.ok.Load() {
		return false, false
	}
	switch p.scheme.Load() {
	case 1:
		return true, true
	case 2:
		return false, true
	}
	return false, false
}

func (p *portalSettings) highContrast() bool { return p.ok.Load() && p.contrast.Load() == 1 }

var (
	portalOnce sync.Once
	portal     *portalSettings
)

func systemPortal() *portalSettings {
	portalOnce.Do(func() { portal = newPortalSettings(func() (*dbus.Conn, error) { return dbus.ConnectSessionBus() }) })
	return portal
}

func systemDark() (dark, ok bool) { return systemPortal().dark() }

func systemHighContrast() bool { return systemPortal().highContrast() }

// systemTextScale is the OS text size as a multiplier; 1 where there is none.
func systemTextScale() float64 { return 1 }

// watchSystem calls f, on some goroutine, whenever the OS appearance changes.
func watchSystem(f func()) { systemPortal().watchChanges(f) }
