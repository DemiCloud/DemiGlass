//go:build linux

package ui

// The X Input Method protocol (XIM), as a client. An XIM server (ibus, fcitx,
// scim, uim) turns keys into text: dead keys, pinyin, kana, hangul. The
// protocol is a message stream; xim here is only the stream's logic, with
// send and the callbacks as its edges, so a test can play the server. The
// X transport (client messages and properties) is in backend_x11_ximconn.go.
//
// The client asks for the on-the-spot style (preedit callbacks, no status
// area) so the pending text arrives as EventPreedit and the widget draws it.
// Servers that only offer over-the-spot or root-window styles get those.
// The server's dynamic event flow (trigger keys) is not supported; ibus and
// fcitx both use the static flow.

import (
	"encoding/binary"
	"time"

	"github.com/jezek/xgb/xproto"
)

// XIM major opcodes.
const (
	ximOpConnect         = 1
	ximOpConnectReply    = 2
	ximOpDisconnect      = 3
	ximOpDisconnectReply = 4
	ximOpError           = 20
	ximOpOpen            = 30
	ximOpOpenReply       = 31
	ximOpClose           = 32
	ximOpSetEventMask    = 37
	ximOpEncNeg          = 38
	ximOpEncNegReply     = 39
	ximOpGetIMValues     = 44
	ximOpGetIMReply      = 45
	ximOpCreateIC        = 50
	ximOpCreateICReply   = 51
	ximOpDestroyIC       = 52
	ximOpSetICValues     = 54
	ximOpSetICFocus      = 58
	ximOpUnsetICFocus    = 59
	ximOpForwardEvent    = 60
	ximOpSync            = 61
	ximOpSyncReply       = 62
	ximOpCommit          = 63
	ximOpPreeditStart    = 73
	ximOpPreeditStartRep = 74
	ximOpPreeditDraw     = 75
	ximOpPreeditCaret    = 76
	ximOpPreeditCaretRep = 77
	ximOpPreeditDone     = 78
)

// Input styles (XIMStyle bits).
const (
	ximPreeditCallbacks = 0x0002
	ximPreeditPosition  = 0x0004
	ximPreeditNothing   = 0x0008
	ximStatusNothing    = 0x0400
)

// The stages of the connection.
const (
	ximIdle = iota
	ximConnecting
	ximOpening
	ximNegotiating
	ximQuerying
	ximCreating
	ximReady
	ximDead
)

// ximSyncTimeout is how long a forwarded key may wait for the server's answer
// before the keys behind it stop waiting.
const ximSyncTimeout = time.Second

type ximKey struct {
	ev    xproto.KeyPressEvent
	press bool
}

type xim struct {
	send func(msg []byte) // sends one whole message, header included

	preedit func(text string, cur int)    // the pending text changed; cur is a byte offset
	commit  func(text string)             // text to insert
	passed  func(ev xproto.KeyPressEvent) // a key the server did not use

	locale string
	win    uint32 // the client window

	stage      int
	imID, icID uint16
	imAttr     map[string]uint16
	icAttr     map[string]uint16
	style      uint32
	utf8       bool // the server sends UTF-8; otherwise COMPOUND_TEXT

	focus    bool
	fwdMask  uint32
	syncMask uint32
	serial   uint16
	pending  bool
	sentAt   time.Time
	queue    []ximKey

	pre   []rune
	caret int // in characters

	spot     [2]int16
	spotSent bool
	spotSet  bool
}

func newXIM(locale string, win uint32, send func([]byte)) *xim {
	return &xim{send: send, locale: locale, win: win, fwdMask: 1,
		preedit: func(string, int) {}, commit: func(string) {}, passed: func(xproto.KeyPressEvent) {}}
}

func ximPad(n int) int { return (4 - n&3) & 3 }

func (x *xim) msg(op byte, body ...[]byte) {
	var b []byte
	for _, p := range body {
		b = append(b, p...)
	}
	b = append(b, make([]byte, ximPad(len(b)))...)
	m := make([]byte, 4, 4+len(b))
	m[0] = op
	binary.LittleEndian.PutUint16(m[2:], uint16(len(b)/4))
	x.send(append(m, b...))
}

func u16le(v ...uint16) []byte {
	b := make([]byte, 2*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint16(b[2*i:], x)
	}
	return b
}

func u32le(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

// active reports whether keys can go through the server: it is connected, has
// an input context, and the context has the focus.
func (x *xim) active() bool { return x.stage == ximReady && x.focus }

// start begins the protocol once the transport is up.
func (x *xim) start() {
	x.stage = ximConnecting
	x.msg(ximOpConnect, []byte{'l', 0}, u16le(1, 0, 0)) // little endian, version 1.0, no authentication
}

// close ends the session politely; the server's replies are not waited for.
func (x *xim) close() {
	if x.stage == ximReady {
		x.msg(ximOpDestroyIC, u16le(x.imID, x.icID))
	}
	if x.stage >= ximNegotiating && x.stage != ximDead {
		x.msg(ximOpClose, u16le(x.imID, 0))
	}
	if x.stage != ximIdle && x.stage != ximDead {
		x.msg(ximOpDisconnect)
	}
	x.stage = ximDead
}

// setFocus gives or takes the focus of the input context.
func (x *xim) setFocus(on bool) {
	if on == x.focus {
		return
	}
	x.focus = on
	if x.stage != ximReady {
		return
	}
	if on {
		x.msg(ximOpSetICFocus, u16le(x.imID, x.icID))
		x.sendSpot()
	} else {
		x.msg(ximOpUnsetICFocus, u16le(x.imID, x.icID))
	}
}

// setSpot says where the caret is, in window pixels; the server puts its
// candidate window there.
func (x *xim) setSpot(px, py int16) {
	if x.spotSet && x.spot == [2]int16{px, py} {
		return
	}
	x.spot, x.spotSet, x.spotSent = [2]int16{px, py}, true, false
	x.sendSpot()
}

func (x *xim) sendSpot() {
	pa, sl := x.icAttr["preeditAttributes"], x.icAttr["spotLocation"]
	if x.stage != ximReady || x.spotSent || !x.spotSet || !x.focus || pa == 0 || sl == 0 {
		return
	}
	x.spotSent = true
	inner := append(u16le(sl, 4), u16le(uint16(x.spot[0]), uint16(x.spot[1]))...)
	x.msg(ximOpSetICValues, u16le(x.imID, x.icID, uint16(4+len(inner)), 0), u16le(pa, uint16(len(inner))), inner)
}

// key sends a key event to the server, and reports whether it did (or will,
// when the keys ahead of it are answered). If not, the caller handles it.
func (x *xim) key(ev xproto.KeyPressEvent, press bool) bool {
	if !x.active() {
		return false
	}
	if press && x.fwdMask&1 == 0 || !press && x.fwdMask&2 == 0 {
		return false
	}
	if x.pending && time.Since(x.sentAt) > ximSyncTimeout {
		x.pending = false
	}
	if x.pending {
		x.queue = append(x.queue, ximKey{ev, press})
		return true
	}
	x.forward(ev, press)
	return true
}

func (x *xim) forward(ev xproto.KeyPressEvent, press bool) {
	raw := ev.Bytes()
	bit := uint32(1)
	if !press {
		raw[0] = 3 // KeyRelease
		bit = 2
	}
	var flag uint16
	if x.syncMask&bit != 0 {
		flag = 1
		x.pending, x.sentAt = true, time.Now()
	}
	x.serial++
	x.msg(ximOpForwardEvent, u16le(x.imID, x.icID, flag, x.serial), raw)
}

// unpend lets the keys that waited go on.
func (x *xim) unpend() {
	x.pending = false
	for !x.pending && len(x.queue) > 0 && x.active() {
		k := x.queue[0]
		x.queue = x.queue[1:]
		x.forward(k.ev, k.press)
	}
}

// recv handles one message from the server.
func (x *xim) recv(m []byte) {
	if len(m) < 4 || x.stage == ximDead {
		return
	}
	op, body := m[0], m[4:]
	le := binary.LittleEndian
	switch op {
	case ximOpConnectReply:
		if x.stage != ximConnecting {
			return
		}
		x.stage = ximOpening
		l := len(x.locale)
		x.msg(ximOpOpen, append([]byte{byte(l)}, x.locale...))
	case ximOpOpenReply:
		if x.stage != ximOpening || len(body) < 4 {
			return
		}
		x.imID = le.Uint16(body)
		n := int(le.Uint16(body[2:]))
		if 4+n+4 > len(body) {
			x.stage = ximDead
			return
		}
		x.imAttr = ximAttrNames(body[4 : 4+n])
		ic := int(le.Uint16(body[4+n:]))
		if 4+n+4+ic > len(body) {
			x.stage = ximDead
			return
		}
		x.icAttr = ximAttrNames(body[4+n+4 : 4+n+4+ic])
		x.stage = ximNegotiating
		var names []byte
		for _, s := range []string{"UTF-8", "COMPOUND_TEXT"} {
			names = append(names, byte(len(s)))
			names = append(names, s...)
		}
		names = append(names, make([]byte, ximPad(len(names)))...)
		x.msg(ximOpEncNeg, u16le(x.imID, uint16(len(names))), names, u16le(0, 0))
	case ximOpEncNegReply:
		if x.stage != ximNegotiating {
			return
		}
		if len(body) >= 6 {
			x.utf8 = le.Uint16(body[2:]) == 0 && le.Uint16(body[4:]) == 0 // name list, the first: UTF-8
		}
		x.query()
	case ximOpError:
		if x.stage == ximNegotiating { // a server without encoding negotiation sends COMPOUND_TEXT
			x.query()
		} else if x.stage == ximQuerying || x.stage == ximCreating {
			x.stage = ximDead
		}
		x.unpend()
	case ximOpGetIMReply:
		if x.stage != ximQuerying {
			return
		}
		x.create(ximStyles(body, x.imAttr["queryInputStyle"]))
	case ximOpCreateICReply:
		if x.stage != ximCreating || len(body) < 4 {
			return
		}
		x.icID = le.Uint16(body[2:])
		x.stage = ximReady
		if x.focus {
			x.msg(ximOpSetICFocus, u16le(x.imID, x.icID))
			x.sendSpot()
		}
	case ximOpSetEventMask:
		if len(body) >= 12 {
			x.fwdMask, x.syncMask = le.Uint32(body[4:]), le.Uint32(body[8:])
		}
	case ximOpForwardEvent:
		if len(body) < 40 {
			return
		}
		if le.Uint16(body[4:])&1 != 0 {
			x.msg(ximOpSyncReply, u16le(x.imID, x.icID))
		}
		if body[8]&0x7f == 2 {
			if ev, ok := xproto.KeyPressEventNew(body[8:40]).(xproto.KeyPressEvent); ok {
				x.passed(ev)
			}
		}
		x.unpend()
	case ximOpSync:
		x.msg(ximOpSyncReply, u16le(x.imID, x.icID))
	case ximOpSyncReply:
		x.unpend()
	case ximOpCommit:
		x.commitMsg(body)
	case ximOpPreeditStart:
		x.msg(ximOpPreeditStartRep, u16le(x.imID, x.icID), u32le(0xffffffff)) // no limit on the length
	case ximOpPreeditDraw:
		x.draw(body)
	case ximOpPreeditCaret:
		if len(body) >= 8 {
			x.caret = int(int32(le.Uint32(body[4:])))
			x.msg(ximOpPreeditCaretRep, u16le(x.imID, x.icID), body[4:8])
		}
	case ximOpPreeditDone:
		x.pre, x.caret = nil, 0
		x.preedit("", 0)
	case ximOpDisconnect:
		x.msg(ximOpDisconnectReply)
		x.stage = ximDead
	}
}

func (x *xim) query() {
	x.stage = ximQuerying
	id := x.imAttr["queryInputStyle"]
	if id == 0 {
		x.stage = ximDead
		return
	}
	x.msg(ximOpGetIMValues, u16le(x.imID, 2, id))
}

// create makes the input context in the best style the server offers.
func (x *xim) create(styles []uint32) {
	x.style = ximPickStyle(styles)
	cw, in := x.icAttr["clientWindow"], x.icAttr["inputStyle"]
	if x.style == 0 || cw == 0 || in == 0 {
		x.stage = ximDead
		return
	}
	attr := func(id uint16, v []byte) []byte { return append(u16le(id, uint16(len(v))), v...) }
	list := attr(in, u32le(x.style))
	list = append(list, attr(cw, u32le(x.win))...)
	if fw := x.icAttr["focusWindow"]; fw != 0 {
		list = append(list, attr(fw, u32le(x.win))...)
	}
	x.stage = ximCreating
	x.msg(ximOpCreateIC, u16le(x.imID, uint16(len(list))), list)
}

// ximPickStyle chooses the style: composing in the application first.
func ximPickStyle(styles []uint32) uint32 {
	for _, want := range []uint32{ximPreeditCallbacks | ximStatusNothing, ximPreeditPosition | ximStatusNothing, ximPreeditNothing | ximStatusNothing} {
		for _, s := range styles {
			if s == want {
				return s
			}
		}
	}
	return 0
}

// ximAttrNames reads a list of attribute definitions (id, type, name).
func ximAttrNames(b []byte) map[string]uint16 {
	m := map[string]uint16{}
	for len(b) >= 6 {
		id := binary.LittleEndian.Uint16(b)
		n := int(binary.LittleEndian.Uint16(b[4:]))
		if 6+n > len(b) {
			break
		}
		m[string(b[6:6+n])] = id
		skip := 6 + n + ximPad(2+n)
		if skip > len(b) {
			break
		}
		b = b[skip:]
	}
	return m
}

// ximStyles reads the input styles out of a GET_IM_VALUES reply.
func ximStyles(body []byte, want uint16) []uint32 {
	if len(body) < 4 {
		return nil
	}
	le := binary.LittleEndian
	n := min(int(le.Uint16(body[2:])), len(body)-4)
	b := body[4 : 4+n]
	for len(b) >= 4 {
		id, l := le.Uint16(b), int(le.Uint16(b[2:]))
		if 4+l > len(b) {
			return nil
		}
		v := b[4 : 4+l]
		if id == want && len(v) >= 4 {
			count := int(le.Uint16(v))
			var out []uint32
			for i := 0; i < count && 4+4*i+4 <= len(v); i++ {
				out = append(out, le.Uint32(v[4+4*i:]))
			}
			return out
		}
		skip := 4 + l + ximPad(l)
		if skip > len(b) {
			break
		}
		b = b[skip:]
	}
	return nil
}

// commitMsg handles committed text, and a committed keysym.
func (x *xim) commitMsg(b []byte) {
	if len(b) < 6 {
		return
	}
	le := binary.LittleEndian
	flag := le.Uint16(b[4:])
	b = b[6:]
	var text string
	if flag&4 != 0 { // a keysym, after two unused bytes
		if len(b) < 6 {
			return
		}
		if r := keysymRune(le.Uint32(b[2:])); r >= 0x20 && r != 0x7f {
			text = string(r)
		}
		b = b[6:]
	}
	if flag&2 != 0 && len(b) >= 2 {
		n := int(le.Uint16(b))
		if 2+n <= len(b) {
			text = ximString(b[2:2+n], x.utf8)
		}
	}
	if text != "" {
		x.commit(text)
	}
}

// draw applies a change to the pending text.
func (x *xim) draw(b []byte) {
	if len(b) < 20 {
		return
	}
	le := binary.LittleEndian
	caret := int(int32(le.Uint32(b[4:])))
	first, n := int(le.Uint32(b[8:])), int(le.Uint32(b[12:]))
	status := le.Uint32(b[16:])
	var repl []rune
	if status&1 == 0 && len(b) >= 22 { // 1: no string
		l := int(le.Uint16(b[20:]))
		if 22+l <= len(b) {
			repl = []rune(ximString(b[22:22+l], x.utf8))
		}
	}
	first = max(0, min(first, len(x.pre)))
	end := max(first, min(first+n, len(x.pre)))
	pre := append(append(append([]rune(nil), x.pre[:first]...), repl...), x.pre[end:]...)
	x.pre = pre
	x.caret = max(0, min(caret, len(pre)))
	x.preedit(string(pre), len(string(pre[:x.caret])))
}
