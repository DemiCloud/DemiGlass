//go:build linux

package ui

import (
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/jezek/xgb/xproto"
)

// fakeXIM plays an input method server: it answers the client's messages and
// records what it was sent.
type fakeXIM struct {
	t       *testing.T
	x       *xim
	got     []byte // the opcodes received, in order
	msgs    [][]byte
	styles  []uint32
	utf8    bool
	sync    uint32       // the synchronous event mask to announce
	deliver func([]byte) // sends a message to the client
}

func attrEntry(id, typ uint16, name string) []byte {
	b := append(u16le(id, typ, uint16(len(name))), name...)
	return append(b, make([]byte, ximPad(2+len(name)))...)
}

func srvMsg(op byte, body ...[]byte) []byte {
	var b []byte
	for _, p := range body {
		b = append(b, p...)
	}
	b = append(b, make([]byte, ximPad(len(b)))...)
	return append([]byte{op, 0, byte(len(b) / 4), byte(len(b) / 1024)}, b...)
}

func (f *fakeXIM) send(m []byte) {
	f.got = append(f.got, m[0])
	f.msgs = append(f.msgs, m)
	switch m[0] {
	case ximOpConnect:
		f.deliver(srvMsg(ximOpConnectReply, u16le(1, 0)))
	case ximOpOpen:
		im := attrEntry(1, 10, "queryInputStyle")
		ic := append(attrEntry(1, 3, "inputStyle"), attrEntry(2, 5, "clientWindow")...)
		ic = append(ic, attrEntry(3, 5, "focusWindow")...)
		ic = append(ic, attrEntry(4, 0x7fff, "preeditAttributes")...)
		ic = append(ic, attrEntry(5, 12, "spotLocation")...)
		f.deliver(srvMsg(ximOpOpenReply, u16le(7, uint16(len(im))), im, u16le(uint16(len(ic)), 0), ic))
	case ximOpEncNeg:
		idx := int16(0)
		if !f.utf8 {
			idx = -1
		}
		f.deliver(srvMsg(ximOpEncNegReply, u16le(7, 0, uint16(idx), 0)))
	case ximOpGetIMValues:
		v := u16le(uint16(len(f.styles)), 0)
		for _, s := range f.styles {
			v = append(v, u32le(s)...)
		}
		val := append(u16le(1, uint16(len(v))), v...)
		f.deliver(srvMsg(ximOpGetIMReply, u16le(7, uint16(len(val))), val))
	case ximOpCreateIC:
		f.deliver(srvMsg(ximOpCreateICReply, u16le(7, 9)))
		f.deliver(srvMsg(ximOpSetEventMask, u16le(7, 9), u32le(3), u32le(f.sync)))
	}
}

func newFake(t *testing.T, styles ...uint32) *fakeXIM {
	f := &fakeXIM{t: t, styles: styles, utf8: true}
	f.x = newXIM("en_US", 0x1234, f.send)
	f.deliver = f.x.recv
	return f
}

func TestXIMHandshake(t *testing.T) {
	f := newFake(t, ximPreeditNothing|ximStatusNothing, ximPreeditCallbacks|ximStatusNothing, 0x0810)
	f.x.setFocus(true)
	f.x.start()
	want := []byte{ximOpConnect, ximOpOpen, ximOpEncNeg, ximOpGetIMValues, ximOpCreateIC, ximOpSetICFocus}
	if !reflect.DeepEqual(f.got, want) {
		t.Fatalf("messages %v, want %v", f.got, want)
	}
	if f.x.style != ximPreeditCallbacks|ximStatusNothing || !f.x.utf8 || !f.x.active() {
		t.Fatalf("style %#x utf8 %v active %v", f.x.style, f.x.utf8, f.x.active())
	}
	ic := f.msgs[4][4:] // im, length, then inputStyle, clientWindow
	if binary.LittleEndian.Uint32(ic[8:]) != ximPreeditCallbacks|ximStatusNothing || binary.LittleEndian.Uint32(ic[16:]) != 0x1234 {
		t.Fatalf("create IC body %x", ic)
	}
}

func TestXIMNoUsableStyle(t *testing.T) {
	f := newFake(t, 0x0810)
	f.x.start()
	if f.x.stage != ximDead {
		t.Fatalf("stage %d, want dead", f.x.stage)
	}
}

func TestXIMPreeditAndCommit(t *testing.T) {
	f := newFake(t, ximPreeditCallbacks|ximStatusNothing)
	var pre []string
	var cur []int
	var text []string
	f.x.preedit = func(s string, c int) { pre = append(pre, s); cur = append(cur, c) }
	f.x.commit = func(s string) { text = append(text, s) }
	f.x.setFocus(true)
	f.x.start()

	draw := func(caret, first, n int, s string) []byte {
		return srvMsg(ximOpPreeditDraw, u16le(7, 9), u32le(uint32(caret)), u32le(uint32(first)), u32le(uint32(n)), u32le(0),
			u16le(uint16(len(s))), []byte(s), make([]byte, ximPad(2+len(s))), u16le(0, 0))
	}
	f.deliver(srvMsg(ximOpPreeditStart, u16le(7, 9)))
	if last := f.msgs[len(f.msgs)-1]; last[0] != ximOpPreeditStartRep || binary.LittleEndian.Uint32(last[8:]) != 0xffffffff {
		t.Fatalf("preedit start reply %x", last)
	}
	f.x.recv(draw(2, 0, 0, "ni"))
	f.x.recv(draw(3, 2, 0, "好"))
	f.x.recv(draw(1, 0, 3, "你")) // replace all three characters
	f.deliver(srvMsg(ximOpPreeditDone, u16le(7, 9)))
	if want := []string{"ni", "ni好", "你", ""}; !reflect.DeepEqual(pre, want) {
		t.Fatalf("preedit %q, want %q", pre, want)
	}
	if want := []int{2, 5, 3, 0}; !reflect.DeepEqual(cur, want) {
		t.Fatalf("cursor %v, want %v", cur, want)
	}
	str := "你好"
	f.deliver(srvMsg(ximOpCommit, u16le(7, 9, 2, uint16(len(str))), []byte(str)))
	f.deliver(srvMsg(ximOpCommit, u16le(7, 9, 4, 0), u32le(0x78))) // the keysym x
	if want := []string{"你好", "x"}; !reflect.DeepEqual(text, want) {
		t.Fatalf("commit %q, want %q", text, want)
	}
}

func TestXIMCompoundTextCommit(t *testing.T) {
	f := newFake(t, ximPreeditCallbacks|ximStatusNothing)
	f.utf8 = false
	var text []string
	f.x.commit = func(s string) { text = append(text, s) }
	f.x.start()
	if f.x.utf8 {
		t.Fatal("UTF-8 negotiated though the server refused it")
	}
	s := "\x1b$)A\xc4\xe3\xba\xc3 caf\x1b-A\xe9"
	f.deliver(srvMsg(ximOpCommit, u16le(7, 9, 2, uint16(len(s))), []byte(s)))
	if want := []string{"你好 café"}; !reflect.DeepEqual(text, want) {
		t.Fatalf("commit %q, want %q", text, want)
	}
}

func TestXIMKeys(t *testing.T) {
	f := newFake(t, ximPreeditCallbacks|ximStatusNothing)
	f.sync = 1 // key presses are answered
	var passed []xproto.Keycode
	f.x.passed = func(ev xproto.KeyPressEvent) { passed = append(passed, ev.Detail) }
	f.x.setFocus(true)
	f.x.start()
	press := func(code xproto.Keycode) bool { return f.x.key(xproto.KeyPressEvent{Detail: code, State: 1}, true) }
	count := func() (n int) {
		for _, op := range f.got {
			if op == ximOpForwardEvent {
				n++
			}
		}
		return
	}
	if !press(38) || !press(39) || !press(40) {
		t.Fatal("key not taken")
	}
	if count() != 1 {
		t.Fatalf("%d keys sent while the first is unanswered, want 1", count())
	}
	fwd := f.msgs[len(f.msgs)-1]
	if fwd[4+8] != 2 || fwd[4+9] != 38 || binary.LittleEndian.Uint16(fwd[4+4:])&1 == 0 {
		t.Fatalf("forwarded event %x", fwd)
	}
	// The server gives the first key back, unused, and the second goes out.
	ev := xproto.KeyPressEvent{Detail: 38}
	f.deliver(srvMsg(ximOpForwardEvent, u16le(7, 9, 0, 1), ev.Bytes()))
	if !reflect.DeepEqual(passed, []xproto.Keycode{38}) || count() != 2 {
		t.Fatalf("passed %v, sent %d", passed, count())
	}
	f.deliver(srvMsg(ximOpSyncReply, u16le(7, 9)))
	if count() != 3 {
		t.Fatalf("sent %d, want 3", count())
	}
	// A release goes out only if the server asked for them.
	f.x.fwdMask = 1
	if f.x.key(xproto.KeyPressEvent{Detail: 38}, false) {
		t.Fatal("release forwarded though not wanted")
	}
	f.x.setFocus(false)
	if press(38) {
		t.Fatal("key forwarded without focus")
	}
}

func TestXIMSpot(t *testing.T) {
	f := newFake(t, ximPreeditCallbacks|ximStatusNothing)
	f.x.setFocus(true)
	f.x.start()
	f.x.setSpot(10, 20)
	last := f.msgs[len(f.msgs)-1]
	if last[0] != ximOpSetICValues {
		t.Fatalf("last message %d, want SET_IC_VALUES", last[0])
	}
	n := len(f.msgs)
	f.x.setSpot(10, 20)
	if len(f.msgs) != n {
		t.Fatal("an unchanged spot was sent again")
	}
}

func TestXIMClose(t *testing.T) {
	f := newFake(t, ximPreeditCallbacks|ximStatusNothing)
	f.x.start()
	f.got = nil
	f.x.close()
	if want := []byte{ximOpDestroyIC, ximOpClose, ximOpDisconnect}; !reflect.DeepEqual(f.got, want) {
		t.Fatalf("close sent %v, want %v", f.got, want)
	}
}

func TestCtextDecode(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"plain", "plain"},
		{"\x1b-A\xe9t\xe9", "été"},
		{"\x1b-L\xd0\xd1", "аб"},
		{"\x1b%G\xe4\xbd\xa0\xe5\xa5\xbd\x1b%@ ok", "你好 ok"},
		{"\x1b$)A\xc4\xe3\xba\xc3", "你好"},
		{"\x1b$)C\xc7\xd1\xb1\xdb", "한글"},
		{"\x1b$)B\xa4\xab\xa4\xca", "かな"},
		{"\x1b)I\xb1\xb2", "ｱｲ"},
		{"\x1b$(B\x24\x2b\x24\x4a", "かな"},
		{"\x1b$)A\xc4", ""},
	} {
		if got := ctextDecode([]byte(c.in)); got != c.want && c.want != "" {
			t.Errorf("ctextDecode(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestXIMServerName(t *testing.T) {
	for in, want := range map[string]string{"": "", "@im=ibus": "ibus", "@im=fcitx@foo=1": "fcitx", "@im=none": "", "foo": ""} {
		if got := ximServerName(in); got != want {
			t.Errorf("ximServerName(%q) = %q, want %q", in, got, want)
		}
	}
}
