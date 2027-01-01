//go:build linux

package ui

import (
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestPortalOptions(t *testing.T) {
	d := FileDialog{Dir: "/home/alice", Name: "a.csv", Filters: []FileFilter{{Name: "CSV", Exts: []string{"csv", ".txt"}}, {Name: "All"}}}
	o := portalOptions(d, true, "tok")
	if o["handle_token"].Value() != "tok" || o["current_name"].Value() != "a.csv" {
		t.Errorf("options %v", o)
	}
	if got := o["current_folder"].Value().([]byte); string(got) != "/home/alice\x00" {
		t.Errorf("current_folder %q", got)
	}
	want := []portalFilter{{"CSV", []portalGlob{{0, "*.csv"}, {0, "*.txt"}}}, {"All", []portalGlob{{0, "*"}}}}
	if got := o["filters"].Value().([]portalFilter); !reflect.DeepEqual(got, want) {
		t.Errorf("filters %v, want %v", got, want)
	}
	if _, ok := portalOptions(d, false, "tok")["current_name"]; ok {
		t.Error("an open dialog got a current_name")
	}
}

func TestPortalChosen(t *testing.T) {
	r := map[string]dbus.Variant{"uris": dbus.MakeVariant([]string{"file:///tmp/a%20b.txt"})}
	if p, err := portalChosen(r); err != nil || p != "/tmp/a b.txt" {
		t.Errorf("got %q, %v", p, err)
	}
	if _, err := portalChosen(map[string]dbus.Variant{}); err == nil {
		t.Error("no uris was not an error")
	}
}

type fakeChooser struct {
	mu       sync.Mutex // the bus calls the handler on its own goroutines
	conn     *dbus.Conn
	code     uint32
	uri      string
	gotTitle string
}

func (f *fakeChooser) OpenFile(parent, title string, opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	f.gotTitle = title
	code, uri := f.code, f.uri
	f.mu.Unlock()
	h := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/fake/" + opts["handle_token"].Value().(string))
	go func() {
		time.Sleep(50 * time.Millisecond)
		res := map[string]dbus.Variant{}
		if uri != "" {
			res["uris"] = dbus.MakeVariant([]string{uri})
		}
		_ = f.conn.Emit(h, requestIface+".Response", code, res)
	}()
	return h, nil
}

// With a portal on the bus the dialog's answer comes back as a path, a cancel
// as "", and no portal as ok false. The test takes the portal's name itself,
// so it skips when a real portal (or no bus) is there.
func TestPortalFileDialog(t *testing.T) {
	connect := func() (*dbus.Conn, error) { return dbus.ConnectSessionBus() }
	if _, ok, _ := portalFileDialog(connect, FileDialog{}, false); ok {
		t.Skip("a real portal answers")
	}
	srv, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Skip("no session bus:", err)
	}
	defer func() { _ = srv.Close() }()
	fc := &fakeChooser{conn: srv, uri: "file:///tmp/x.txt"}
	if err := srv.Export(fc, portalPath, fileChooserIface); err != nil {
		t.Fatal(err)
	}
	if r, err := srv.RequestName(portalName, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Skip("the portal's name is taken")
	}
	p, ok, err := portalFileDialog(connect, FileDialog{Title: "Pick"}, false)
	fc.mu.Lock()
	title := fc.gotTitle
	fc.code, fc.uri = 1, ""
	fc.mu.Unlock()
	if p != "/tmp/x.txt" || !ok || err != nil || title != "Pick" {
		t.Errorf("got %q ok %v err %v title %q", p, ok, err, title)
	}
	if p, ok, err := portalFileDialog(connect, FileDialog{}, false); p != "" || !ok || err != nil {
		t.Errorf("cancel: got %q ok %v err %v", p, ok, err)
	}
	fc.mu.Lock()
	fc.code = 2
	fc.mu.Unlock()
	if _, ok, _ := portalFileDialog(connect, FileDialog{}, false); ok {
		t.Error("a portal failure did not fall back")
	}
}
