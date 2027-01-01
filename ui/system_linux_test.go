//go:build linux

package ui

import (
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

type fakePortal struct{ scheme, contrast uint32 }

// Read is org.freedesktop.portal.Settings.Read.
func (f *fakePortal) Read(ns, key string) (dbus.Variant, *dbus.Error) {
	if ns != portalNS {
		return dbus.Variant{}, dbus.MakeFailedError(nil)
	}
	switch key {
	case "color-scheme":
		return dbus.MakeVariant(dbus.MakeVariant(f.scheme)), nil
	case "contrast":
		return dbus.MakeVariant(dbus.MakeVariant(f.contrast)), nil
	}
	return dbus.Variant{}, dbus.MakeFailedError(nil)
}

// With a portal on the session bus the settings are read, and changes
// arrive as signals. The test takes the portal's name itself, so it skips
// when a real portal (or no bus) is there.
func TestPortalSettings(t *testing.T) {
	srv, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Skip("no session bus:", err)
	}
	defer func() { _ = srv.Close() }()
	fp := &fakePortal{scheme: 1}
	if err := srv.Export(fp, portalPath, portalIface); err != nil {
		t.Fatal(err)
	}
	if r, err := srv.RequestName(portalName, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Skip("the portal's name is taken")
	}
	p := newPortalSettings(func() (*dbus.Conn, error) { return dbus.ConnectSessionBus() })
	if d, ok := p.dark(); !d || !ok || p.highContrast() {
		t.Fatalf("dark %v ok %v highContrast %v, want dark, ok, no high contrast", d, ok, p.highContrast())
	}
	changed := make(chan struct{}, 4)
	p.watchChanges(func() { changed <- struct{}{} })
	emit := func(key string, v uint32) {
		t.Helper()
		if err := srv.Emit(portalPath, portalIface+".SettingChanged", portalNS, key, dbus.MakeVariant(v)); err != nil {
			t.Fatal(err)
		}
		select {
		case <-changed:
		case <-time.After(2 * time.Second):
			t.Fatalf("no change callback for %s", key)
		}
	}
	emit("color-scheme", 2)
	if d, ok := p.dark(); d || !ok {
		t.Errorf("after light: dark %v ok %v", d, ok)
	}
	emit("contrast", 1)
	if !p.highContrast() {
		t.Error("high contrast not seen")
	}
	emit("color-scheme", 0) // no preference
	if _, ok := p.dark(); ok {
		t.Error("no preference should say nothing")
	}
}

// Without a portal the OS says nothing.
func TestPortalAbsent(t *testing.T) {
	p := newPortalSettings(func() (*dbus.Conn, error) { return nil, dbus.ErrClosed })
	if _, ok := p.dark(); ok || p.highContrast() {
		t.Error("an absent portal reported settings")
	}
}

// An app following the system picks up a portal change on its own.
func TestFollowPortal(t *testing.T) {
	srv, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Skip("no session bus:", err)
	}
	defer func() { _ = srv.Close() }()
	fp := &fakePortal{scheme: 1}
	if err := srv.Export(fp, portalPath, portalIface); err != nil {
		t.Fatal(err)
	}
	if r, err := srv.RequestName(portalName, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Skip("the portal's name is taken")
	}
	old := portal
	portalOnce.Do(func() {})
	portal = newPortalSettings(func() (*dbus.Conn, error) { return dbus.ConnectSessionBus() })
	defer func() { portal = old }()
	s := NewSim(Config{Root: &a11yView{}}, 400, 300)
	a := s.App()
	a.FollowSystem(DarkTheme(), LightTheme())
	if !a.Dark() {
		t.Fatal("not dark at first")
	}
	_ = srv.Emit(portalPath, portalIface+".SettingChanged", portalNS, "color-scheme", dbus.MakeVariant(uint32(2)))
	for i := 0; i < 100 && a.Dark(); i++ {
		time.Sleep(20 * time.Millisecond)
		s.Frame()
	}
	if a.Dark() {
		t.Error("still dark after the portal said light")
	}
	_ = srv.Emit(portalPath, portalIface+".SettingChanged", portalNS, "contrast", dbus.MakeVariant(uint32(1)))
	for i := 0; i < 100 && !a.HighContrast(); i++ {
		time.Sleep(20 * time.Millisecond)
		s.Frame()
	}
	if !a.HighContrast() {
		t.Error("no high-contrast theme after the portal asked for more contrast")
	}
}
