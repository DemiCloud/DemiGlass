//go:build linux

package ui

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestAtspiTree(t *testing.T) {
	srv, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Skip("no session bus:", err)
	}
	defer func() { _ = srv.Close() }()
	cli, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Skip("no session bus:", err)
	}
	defer func() { _ = cli.Close() }()

	clicked := make(chan func(), 1)
	nodes := []Node{
		{Role: RoleButton, Name: "OK", R: Rect{10, 10, 50, 20}, Focused: true, Invoke: func() {}},
		{Role: RoleEdit, Name: "Name", Value: "héllo", R: Rect{10, 40, 80, 20}},
		{Role: RoleCheckBox, Name: "Agree", Checked: true, Disabled: true, R: Rect{10, 70, 20, 20}},
	}
	// The D-Bus handlers read on their own goroutine: publish a copy.
	var live atomic.Pointer[[]Node]
	show := func() { c := slices.Clone(nodes); live.Store(&c) }
	show()
	br := &a11yBridge{
		nodes: func() ([]Node, int) { return *live.Load(), 0 },
		post:  func(fn func()) { clicked <- fn },
	}
	s, err := newAtspi(srv, br, "Test")
	if err != nil {
		t.Fatal(err)
	}
	name := s.name()
	obj := func(p dbus.ObjectPath) dbus.BusObject { return cli.Object(name, p) }

	var kids []atRef
	if err := obj(atRootPath).Call(atAccessible+".GetChildren", 0).Store(&kids); err != nil || len(kids) != 1 || kids[0].Path != atWinPath {
		t.Fatalf("root children %v %v", kids, err)
	}
	if err := obj(atWinPath).Call(atAccessible+".GetChildren", 0).Store(&kids); err != nil || len(kids) != 3 {
		t.Fatalf("window children %v %v", kids, err)
	}
	var role uint32
	must(t, obj(kids[0].Path).Call(atAccessible+".GetRole", 0).Store(&role))
	if role != atRolePushButton {
		t.Fatalf("role %d", role)
	}
	var nm dbus.Variant
	if err := obj(kids[1].Path).Call(dbusProps+".Get", 0, atAccessible, "Name").Store(&nm); err != nil || nm.Value() != "Name" {
		t.Fatalf("name %v %v", nm, err)
	}
	var st []uint32
	must(t, obj(kids[0].Path).Call(atAccessible+".GetState", 0).Store(&st))
	if st[0]&(1<<atStateFocused) == 0 || st[0]&(1<<atStateEnabled) == 0 {
		t.Fatalf("button state %x", st)
	}
	must(t, obj(kids[2].Path).Call(atAccessible+".GetState", 0).Store(&st))
	if st[0]&(1<<atStateChecked) == 0 || st[0]&(1<<atStateEnabled) != 0 {
		t.Fatalf("checkbox state %x", st)
	}
	var txt string
	if err := obj(kids[1].Path).Call(atText+".GetText", 0, int32(0), int32(-1)).Store(&txt); err != nil || txt != "héllo" {
		t.Fatalf("text %q %v", txt, err)
	}
	var x, y, w, h int32
	must(t, obj(kids[0].Path).Call(atComponent+".GetExtents", 0, uint32(0)).Store(&x, &y, &w, &h))
	if x != 10 || w != 50 || h != 20 {
		t.Fatalf("extents %d %d %d %d", x, y, w, h)
	}
	var at atRef
	must(t, obj(atWinPath).Call(atComponent+".GetAccessibleAtPoint", 0, int32(15), int32(45), uint32(0)).Store(&at))
	if at.Path != kids[1].Path {
		t.Fatalf("at point %v", at)
	}
	var ok bool
	if err := obj(kids[0].Path).Call(atAction+".DoAction", 0, int32(0)).Store(&ok); err != nil || !ok {
		t.Fatalf("do action %v %v", ok, err)
	}
	if fn := <-clicked; fn == nil {
		t.Fatal("no invoke posted")
	}
	if err := cli.AddMatchSignal(dbus.WithMatchSender(name), dbus.WithMatchInterface(atEventObject)); err != nil {
		t.Fatal(err)
	}
	signals := make(chan *dbus.Signal, 16)
	cli.Signal(signals)
	slider := Node{Role: RoleSlider, Value: "20", Max: 100, R: Rect{10, 100, 80, 20}}
	was := append(nodes, slider)
	nodes = append([]Node(nil), was...)
	nodes[1].Value, nodes[3].Value = "hello", "30"
	show()
	s.changed(diffNodes(was, nodes))
	for _, want := range []struct {
		node   int
		signal string
	}{{1, "TextChanged delete"}, {1, "TextChanged insert"}, {3, "PropertyChange accessible-value"}} {
		select {
		case sig := <-signals:
			got := sig.Name[len(atEventObject)+1:] + " " + sig.Body[0].(string)
			if sig.Path != nodePath(want.node) || got != want.signal {
				t.Fatalf("signal %v %q, want %v", sig.Path, got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no signal", want)
		}
	}
	var cur dbus.Variant
	if err := obj(nodePath(3)).Call(dbusProps+".Get", 0, atValue, "CurrentValue").Store(&cur); err != nil || cur.Value() != 30.0 {
		t.Fatalf("slider value %v %v", cur, err)
	}
	// A caret and selection, asked for and announced.
	was = append([]Node(nil), nodes...)
	nodes = append([]Node(nil), was...)
	was[1].text = true
	nodes[1].text, nodes[1].caret, nodes[1].from, nodes[1].to = true, 4, 1, 4
	show()
	s.changed(diffNodes(was, nodes))
	for _, want := range []string{"TextCaretMoved", "TextSelectionChanged"} {
		select {
		case sig := <-signals:
			if got := sig.Name[len(atEventObject)+1:]; sig.Path != nodePath(1) || got != want {
				t.Fatalf("signal %v %q, want %v", sig.Path, got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no signal", want)
		}
	}
	var n, from, to int32
	must(t, obj(nodePath(1)).Call(atText+".GetNSelections", 0).Store(&n))
	must(t, obj(nodePath(1)).Call(atText+".GetSelection", 0, int32(0)).Store(&from, &to))
	if n != 1 || from != 1 || to != 4 {
		t.Fatalf("selection %d: %d-%d", n, from, to)
	}
	if err := obj(nodePath(1)).Call(dbusProps+".Get", 0, atText, "CaretOffset").Store(&cur); err != nil || cur.Value() != int32(4) {
		t.Fatalf("caret %v %v", cur, err)
	}
	must(t, obj(nodePath(1)).Call(atText+".GetStringAtOffset", 0, int32(2), uint32(1)).Store(&txt, &from, &to))
	if txt != "hello" || from != 0 || to != 5 {
		t.Fatalf("word %q %d-%d", txt, from, to)
	}
	// A control that appears is announced to its container.
	was = append([]Node(nil), nodes...)
	nodes = append(append([]Node(nil), was...), Node{Role: RoleButton, Name: "New", R: Rect{10, 130, 80, 20}})
	show()
	s.restructured(was, nodes)
	select {
	case sig := <-signals:
		got := sig.Name[len(atEventObject)+1:] + " " + sig.Body[0].(string)
		if sig.Path != atWinPath || got != "ChildrenChanged add" {
			t.Fatalf("signal %v %q", sig.Path, got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no ChildrenChanged")
	}
	if call := obj(dbus.ObjectPath(atPrefix+"/n99")).Call(atAccessible+".GetRole", 0); call.Err == nil {
		t.Fatal("stale path answered")
	}
}
