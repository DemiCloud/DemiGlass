//go:build linux

package ui

import (
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

// The notification-area icon on Linux is a StatusNotifierItem on the session
// bus, with its menu served as com.canonical.dbusmenu. Where no
// StatusNotifierWatcher is running (GNOME without its extension) newSNI
// returns nil and nothing is left on the bus.

const (
	sniPath   = "/StatusNotifierItem"
	menuPath  = "/MenuBar"
	sniIface  = "org.kde.StatusNotifierItem"
	menuIface = "com.canonical.dbusmenu"
	watchName = "org.kde.StatusNotifierWatcher"
	watchPath = "/StatusNotifierWatcher"
)

// sniPixmap is one a(iiay) entry: ARGB32, network byte order.
type sniPixmap struct {
	W, H int32
	Pix  []byte
}

// sniTip is the (sa(iiay)ss) tooltip.
type sniTip struct {
	Icon   string
	Pixmap []sniPixmap
	Title  string
	Text   string
}

// dmLayout is the (ia{sv}av) node of dbusmenu's GetLayout; its children are
// variants holding dmLayout.
type dmLayout struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

// dmProps is one a(ia{sv}) entry of GetGroupProperties.
type dmProps struct {
	ID    int32
	Props map[string]dbus.Variant
}

// sni is the one icon of an app; it owns the connection.
type sni struct {
	conn  *dbus.Conn
	props *prop.Properties
	name  string
	post  func(func())

	mu   sync.Mutex
	t    *Tray
	flat []*MenuItem // item i is id i+1; id 0 is the root
	rev  uint32
}

// newSNI connects with connect and finds the watcher; it returns nil where
// there is none.
func newSNI(connect func() (*dbus.Conn, error), post func(func())) *sni {
	conn, err := connect()
	if err != nil {
		return nil
	}
	if ok, err := hasOwner(conn, watchName); err != nil || !ok {
		_ = conn.Close()
		return nil
	}
	s := &sni{conn: conn, post: post, name: fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())}
	if r, err := conn.RequestName(s.name, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		_ = conn.Close()
		return nil
	}
	return s
}

func hasOwner(c *dbus.Conn, name string) (bool, error) {
	var ok bool
	err := c.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, name).Store(&ok)
	return ok, err
}

// set shows t, or updates the icon already shown. It reports whether the
// watcher took it.
func (s *sni) set(t *Tray) bool {
	s.mu.Lock()
	first := s.t == nil
	s.t = t
	s.rev++
	rev := s.rev
	s.mu.Unlock()

	tip := sniTip{Title: t.Tooltip, Pixmap: []sniPixmap{}}
	pm := sniPixmaps(t.Icon)
	if first {
		m := map[string]map[string]*prop.Prop{sniIface: {
			"Category":   {Value: "ApplicationStatus"},
			"Id":         {Value: fmt.Sprintf("%s-%d", filepath.Base(os.Args[0]), os.Getpid())},
			"Title":      {Value: t.Tooltip},
			"Status":     {Value: "Active"},
			"IconName":   {Value: ""},
			"IconPixmap": {Value: pm},
			"ToolTip":    {Value: tip},
			"Menu":       {Value: dbus.ObjectPath(menuPath)},
			"ItemIsMenu": {Value: false},
		}}
		var err error
		if s.props, err = prop.Export(s.conn, sniPath, m); err != nil {
			return false
		}
		mm := map[string]map[string]*prop.Prop{menuIface: {
			"Version":       {Value: uint32(3)},
			"TextDirection": {Value: "ltr"},
			"Status":        {Value: "normal"},
			"IconThemePath": {Value: []string{}},
		}}
		if _, err := prop.Export(s.conn, menuPath, mm); err != nil {
			return false
		}
		if s.conn.Export(sniItem{s}, sniPath, sniIface) != nil || s.conn.Export(dbusMenu{s}, menuPath, menuIface) != nil {
			return false
		}
		call := s.conn.Object(watchName, watchPath).Call(watchName+".RegisterStatusNotifierItem", 0, s.name)
		return call.Err == nil
	}
	s.props.SetMust(sniIface, "IconPixmap", pm)
	s.props.SetMust(sniIface, "ToolTip", tip)
	s.props.SetMust(sniIface, "Title", t.Tooltip)
	_ = s.conn.Emit(sniPath, sniIface+".NewIcon")
	_ = s.conn.Emit(sniPath, sniIface+".NewToolTip")
	_ = s.conn.Emit(menuPath, menuIface+".LayoutUpdated", rev, int32(0))
	return true
}

func (s *sni) close() { _ = s.conn.Close() }

// sniPixmaps converts src to the one pixmap SNI takes: ARGB bytes.
func sniPixmaps(src image.Image) []sniPixmap {
	r := src.Bounds()
	if r.Empty() {
		return []sniPixmap{}
	}
	n := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(n, n.Bounds(), src, r.Min, draw.Src)
	out := make([]byte, len(n.Pix))
	for i := 0; i < len(out); i += 4 {
		out[i], out[i+1], out[i+2], out[i+3] = n.Pix[i+3], n.Pix[i], n.Pix[i+1], n.Pix[i+2]
	}
	return []sniPixmap{{int32(r.Dx()), int32(r.Dy()), out}}
}

// sniItem answers the item's methods.
type sniItem struct{ s *sni }

func (i sniItem) Activate(x, y int32) *dbus.Error {
	i.s.mu.Lock()
	var f func()
	if i.s.t != nil {
		f = i.s.t.OnClick
	}
	i.s.mu.Unlock()
	if f != nil {
		i.s.post(f)
	}
	return nil
}
func (i sniItem) SecondaryActivate(x, y int32) *dbus.Error { return nil }
func (i sniItem) ContextMenu(x, y int32) *dbus.Error       { return nil }
func (i sniItem) Scroll(d int32, o string) *dbus.Error     { return nil }

// layout builds the dbusmenu nodes of items, numbering them in s.flat.
func (s *sni) layout(items []MenuItem) []dbus.Variant {
	out := []dbus.Variant{}
	for i := range items {
		it := &items[i]
		s.flat = append(s.flat, it)
		n := dmLayout{ID: int32(len(s.flat)), Props: map[string]dbus.Variant{}, Children: []dbus.Variant{}}
		if it.Separator {
			n.Props["type"] = dbus.MakeVariant("separator")
		} else {
			n.Props["label"] = dbus.MakeVariant(it.Label)
			n.Props["enabled"] = dbus.MakeVariant(!it.Disabled)
			if it.Checked || (it.CheckedFn != nil && it.CheckedFn()) {
				kind := "checkmark"
				if it.Radio {
					kind = "radio"
				}
				n.Props["toggle-type"] = dbus.MakeVariant(kind)
				n.Props["toggle-state"] = dbus.MakeVariant(int32(1))
			}
			if len(it.Sub) > 0 {
				n.Props["children-display"] = dbus.MakeVariant("submenu")
				n.Children = s.layout(it.Sub)
			}
		}
		out = append(out, dbus.MakeVariant(n))
	}
	return out
}

// dbusMenu answers com.canonical.dbusmenu for the tray's items.
type dbusMenu struct{ s *sni }

func (m dbusMenu) GetLayout(parent, depth int32, names []string) (uint32, dmLayout, *dbus.Error) {
	s := m.s
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flat = s.flat[:0]
	root := dmLayout{Props: map[string]dbus.Variant{"children-display": dbus.MakeVariant("submenu")}, Children: []dbus.Variant{}}
	if s.t != nil {
		root.Children = s.layout(s.t.Menu)
	}
	return s.rev, root, nil
}

func (m dbusMenu) Event(id int32, event string, data dbus.Variant, ts uint32) *dbus.Error {
	if event != "clicked" {
		return nil
	}
	s := m.s
	s.mu.Lock()
	var do func()
	if id >= 1 && int(id) <= len(s.flat) {
		do = s.flat[id-1].Do
	}
	s.mu.Unlock()
	if do != nil {
		s.post(do)
	}
	return nil
}

func (m dbusMenu) AboutToShow(id int32) (bool, *dbus.Error) { return false, nil }

func (m dbusMenu) GetGroupProperties(ids []int32, names []string) ([]dmProps, *dbus.Error) {
	return []dmProps{}, nil
}

func (m dbusMenu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	return dbus.Variant{}, dbus.MakeFailedError(fmt.Errorf("no property %q", name))
}

// sniSet shows, updates or removes the icon held in *cur, connecting the first
// time; it reports whether an icon is shown.
func sniSet(cur **sni, t *Tray, post func(func())) bool {
	if t == nil || t.Icon == nil {
		if *cur != nil {
			(*cur).close()
			*cur = nil
		}
		return false
	}
	if *cur == nil {
		if *cur = newSNI(func() (*dbus.Conn, error) { return dbus.ConnectSessionBus() }, post); *cur == nil {
			return false
		}
	}
	if !(*cur).set(t) {
		(*cur).close()
		*cur = nil
		return false
	}
	return true
}
