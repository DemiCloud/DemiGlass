//go:build linux

package ui

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"

	"github.com/godbus/dbus/v5"
)

// The XDG desktop portal's FileChooser is the native file dialog on Wayland
// and X11 alike, and the only one a sandboxed app may use. It is tried before
// zenity and kdialog. Without a session bus, or a portal that implements
// FileChooser, the call reports ok false and the caller falls back.

const (
	fileChooserIface = "org.freedesktop.portal.FileChooser"
	requestIface     = "org.freedesktop.portal.Request"
)

type portalGlob struct {
	Kind uint32 // 0 glob pattern
	Glob string
}

type portalFilter struct {
	Name  string
	Globs []portalGlob
}

// portalFilters is the dialog's filter list as the portal wants it
// (a(sa(us))); an entry that matches everything is the glob "*".
func portalFilters(fs []FileFilter) []portalFilter {
	var out []portalFilter
	for _, f := range fs {
		pf := portalFilter{Name: f.Name}
		for _, g := range strings.Fields(globs(f)) {
			pf.Globs = append(pf.Globs, portalGlob{Glob: g})
		}
		out = append(out, pf)
	}
	return out
}

// portalOptions is the a{sv} argument of OpenFile and SaveFile.
func portalOptions(d FileDialog, save bool, token string) map[string]dbus.Variant {
	o := map[string]dbus.Variant{"handle_token": dbus.MakeVariant(token)}
	if f := portalFilters(d.Filters); len(f) > 0 {
		o["filters"] = dbus.MakeVariant(f)
	}
	if d.Dir != "" {
		o["current_folder"] = dbus.MakeVariant(append([]byte(d.Dir), 0)) // a NUL-terminated byte string
	}
	if save && d.Name != "" {
		o["current_name"] = dbus.MakeVariant(d.Name)
	}
	return o
}

// portalChosen is the first chosen file in a Response's results, as a path.
func portalChosen(results map[string]dbus.Variant) (string, error) {
	uris, _ := results["uris"].Value().([]string)
	if len(uris) == 0 {
		return "", errors.New("ui: the file chooser returned no file")
	}
	u, err := url.Parse(uris[0])
	if err != nil || u.Scheme != "file" {
		return "", errors.New("ui: the file chooser returned " + uris[0])
	}
	return u.Path, nil
}

// portalFileDialog shows the portal's dialog and waits for the answer. ok is
// false when there is no portal to ask. A cancel is "", true, nil.
func portalFileDialog(connect func() (*dbus.Conn, error), d FileDialog, save bool) (path string, ok bool, err error) {
	conn, err := connect()
	if err != nil {
		return "", false, nil
	}
	defer func() { _ = conn.Close() }()
	var b [8]byte
	rand.Read(b[:])
	token := "demiglass" + hex.EncodeToString(b[:])
	method, title := "OpenFile", d.Title
	if save {
		method = "SaveFile"
	}
	if title == "" {
		title = map[bool]string{false: lang.OpenFile, true: lang.SaveFile}[save]
	}
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(requestIface), dbus.WithMatchMember("Response")); err != nil {
		return "", false, nil
	}
	ch := make(chan *dbus.Signal, 8)
	conn.Signal(ch)
	var handle dbus.ObjectPath
	call := conn.Object(portalName, portalPath).Call(fileChooserIface+"."+method, 0, "", title, portalOptions(d, save, token))
	if call.Err != nil || call.Store(&handle) != nil {
		return "", false, nil
	}
	for sig := range ch {
		if sig.Path != handle || sig.Name != requestIface+".Response" || len(sig.Body) < 2 {
			continue
		}
		code, _ := sig.Body[0].(uint32)
		results, _ := sig.Body[1].(map[string]dbus.Variant)
		switch code {
		case 0:
			p, err := portalChosen(results)
			return p, true, err
		case 1:
			return "", true, nil // cancelled
		}
		return "", false, nil // the portal could not show it: try the others
	}
	return "", false, nil
}
