//go:build linux

package ui

import (
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// ximView has a text field and publishes what it holds.
type ximView struct {
	f    Field
	text atomic.Value
}

func (v *ximView) Draw(c *Canvas, r Rect) {
	v.f.Draw(c, 10, 10, 200)
	v.text.Store(v.f.Text)
}

func (v *ximView) Event(e Event) bool { return false }

// ximServer is an input method server on its own X connection.
type ximServer struct {
	c              *xgb.Conn
	srv, comm      xproto.Window
	client         xproto.Window
	connect, proto xproto.Atom
	mu             sync.Mutex
	fake           *fakeXIM
	props          int
}

func (s *ximServer) atom(name string) xproto.Atom {
	r, err := xproto.InternAtom(s.c, false, uint16(len(name)), name).Reply()
	if err != nil {
		panic(err)
	}
	return r.Atom
}

// send delivers a message to the client over the X transport.
func (s *ximServer) send(m []byte) {
	if len(m) <= 20 {
		var d [20]byte
		copy(d[:], m)
		ev := xproto.ClientMessageEvent{Format: 8, Window: s.client, Type: s.proto, Data: xproto.ClientMessageDataUnionData8New(d[:])}
		xproto.SendEvent(s.c, false, s.client, 0, string(ev.Bytes()))
		return
	}
	s.props++
	p := s.atom("_SERVER_PROP" + string(rune('A'+s.props%20)))
	xproto.ChangeProperty(s.c, xproto.PropModeReplace, s.client, p, xproto.AtomString, 8, uint32(len(m)), m)
	ev := xproto.ClientMessageEvent{Format: 32, Window: s.client, Type: s.proto, Data: xproto.ClientMessageDataUnionData32New([]uint32{uint32(len(m)), uint32(p), 0, 0, 0})}
	xproto.SendEvent(s.c, false, s.client, 0, string(ev.Bytes()))
}

func (s *ximServer) loop() {
	for {
		ev, err := s.c.WaitForEvent()
		if ev == nil && err == nil {
			return
		}
		cm, ok := ev.(xproto.ClientMessageEvent)
		if !ok {
			continue
		}
		switch cm.Type {
		case s.connect:
			s.client = xproto.Window(cm.Data.Data32[0])
			ev := xproto.ClientMessageEvent{Format: 32, Window: s.client, Type: s.connect,
				Data: xproto.ClientMessageDataUnionData32New([]uint32{uint32(s.comm), 0, 0, 0, 0})}
			xproto.SendEvent(s.c, false, s.client, 0, string(ev.Bytes()))
		case s.proto:
			var m []byte
			if cm.Format == 8 {
				m = cm.Data.Data8[:]
			} else {
				r, err := xproto.GetProperty(s.c, true, s.comm, xproto.Atom(cm.Data.Data32[1]), xproto.GetPropertyTypeAny, 0, (cm.Data.Data32[0]+3)/4).Reply()
				if err != nil {
					continue
				}
				m = r.Value
			}
			m = m[:4+4*(int(m[2])|int(m[3])<<8)]
			s.mu.Lock()
			s.fake.send(m)
			s.mu.Unlock()
		}
	}
}

func (s *ximServer) got() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.fake.got...)
}

// TestX11XIM runs the real backend against a private Xvfb and a fake input
// method server on the X transport: connect, focus a text field, take a
// preedit and committed text.
func TestX11XIM(t *testing.T) {
	disp := startXvfb(t)
	t.Setenv("DISPLAY", disp)
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XMODIFIERS", "@im=fake")
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv("LC_ALL", "")

	conn, err := xgb.NewConnDisplay(disp)
	if err != nil {
		t.Skipf("cannot connect to Xvfb: %v", err)
	}
	defer conn.Close()
	if err := xtest.Init(conn); err != nil {
		t.Skipf("no XTEST: %v", err)
	}
	root := xproto.Setup(conn).DefaultScreen(conn).Root

	s := &ximServer{c: conn}
	s.connect, s.proto = s.atom("_XIM_XCONNECT"), s.atom("_XIM_PROTOCOL")
	for _, w := range []*xproto.Window{&s.srv, &s.comm} {
		*w, _ = xproto.NewWindowId(conn)
		xproto.CreateWindow(conn, 0, *w, root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly, 0, 0, nil)
	}
	xproto.SetSelectionOwner(conn, s.srv, s.atom("@server=fake"), 0)
	s.fake = newFake(t, ximPreeditCallbacks|ximStatusNothing)
	s.fake.deliver = s.send
	conn.Sync()
	go s.loop()

	v := &ximView{}
	a := New(Config{Title: "xim", Size: Size{300, 200}, Root: v})
	done := make(chan error, 1)
	go func() { done <- a.Run() }()
	defer func() {
		a.Quit()
		select {
		case err := <-done:
			t.Log("run:", err)
		case <-time.After(2 * time.Second):
		}
	}()
	wait := func(cond func() bool) bool {
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if cond() {
				return true
			}
		}
		return false
	}
	has := func(op byte) bool {
		for _, o := range s.got() {
			if o == op {
				return true
			}
		}
		return false
	}
	if !wait(func() bool { return has(ximOpCreateIC) }) {
		select {
		case err := <-done:
			t.Skipf("window did not open: %v", err)
		default:
		}
		t.Fatalf("no input context created; the server saw %v", s.got())
	}
	want := []byte{ximOpConnect, ximOpOpen, ximOpEncNeg, ximOpGetIMValues, ximOpCreateIC}
	if got := s.got(); !reflect.DeepEqual(got, want) {
		t.Fatalf("server saw %v, want %v", got, want)
	}

	// Click the field: it takes the focus, so the context does too.
	var ox, oy int16
	if tr, err := xproto.QueryTree(conn, root).Reply(); err == nil {
		for _, ch := range tr.Children {
			if ch == s.srv || ch == s.comm {
				continue
			}
			if g, err := xproto.GetGeometry(conn, xproto.Drawable(ch)).Reply(); err == nil && g.Width == 300 {
				ox, oy = g.X, g.Y
			}
		}
	}
	fake := func(typ, detail byte, x, y int16) {
		xtest.FakeInput(conn, typ, detail, 0, root, x, y, 0)
		conn.Sync()
	}
	fake(xproto.MotionNotify, 0, ox+50, oy+20)
	time.Sleep(50 * time.Millisecond)
	fake(xproto.ButtonPress, 1, ox+50, oy+20)
	fake(xproto.ButtonRelease, 1, ox+50, oy+20)
	if !wait(func() bool { return has(ximOpSetICFocus) }) {
		t.Fatalf("the context was not focused; the server saw %v", s.got())
	}

	s.send(srvMsg(ximOpPreeditStart, u16le(7, 9)))
	str := "ni"
	s.send(srvMsg(ximOpPreeditDraw, u16le(7, 9), u32le(2), u32le(0), u32le(0), u32le(0),
		u16le(uint16(len(str))), []byte(str), make([]byte, ximPad(2+len(str))), u16le(0, 0)))
	if !wait(func() bool {
		ch := make(chan string, 1)
		a.Post(func() { ch <- a.ime.pre.text })
		select {
		case p := <-ch:
			return p == "ni"
		case <-time.After(200 * time.Millisecond):
			return false
		}
	}) {
		t.Fatal("the preedit did not arrive")
	}
	str = "你好" // long enough to go in a property
	s.send(srvMsg(ximOpCommit, u16le(7, 9, 2, uint16(len(str))), []byte(str)))
	if !wait(func() bool { x, _ := v.text.Load().(string); return x == "你好" }) {
		x, _ := v.text.Load().(string)
		t.Fatalf("field holds %q, want the committed text", x)
	}
}
