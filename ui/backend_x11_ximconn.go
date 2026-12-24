//go:build linux

package ui

// The X transport of the XIM protocol: the server is found through the
// selection "@server=NAME" (NAME from XMODIFIERS=@im=NAME), a connection is
// two windows that send each other client messages, and a message longer than
// a client message holds (20 bytes) goes in a property of the receiver.

import (
	"fmt"
	"os"
	"strings"

	"github.com/jezek/xgb/xproto"
)

// ximServerName is the input method XMODIFIERS names, or "" for none.
func ximServerName(mods string) string {
	i := strings.Index(mods, "@im=")
	if i < 0 {
		return ""
	}
	name := mods[i+4:]
	if j := strings.IndexByte(name, '@'); j >= 0 {
		name = name[:j]
	}
	if name == "none" {
		return ""
	}
	return name
}

// ximLocale is the locale name to open the input method with.
func ximLocale() string {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			v, _, _ = strings.Cut(v, ".")
			v, _, _ = strings.Cut(v, "@")
			if v != "C" && v != "POSIX" {
				return v
			}
			break
		}
	}
	return "en_US"
}

// ximStart looks for the input method server and, if there is one, starts
// connecting. The connection finishes as the server's messages arrive.
func (b *x11Backend) ximStart() {
	name := ximServerName(os.Getenv("XMODIFIERS"))
	if name == "" {
		return
	}
	sel, err := xproto.InternAtom(b.c, false, uint16(len("@server="+name)), "@server="+name).Reply()
	if err != nil {
		return
	}
	own, err := xproto.GetSelectionOwner(b.c, sel.Atom).Reply()
	if err != nil || own.Owner == 0 {
		return
	}
	id, err := xproto.NewWindowId(b.c)
	if err != nil {
		return
	}
	if xproto.CreateWindowChecked(b.c, 0, id, b.root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly, 0, 0, nil).Check() != nil {
		return
	}
	b.ximWin, b.ximSrv = id, own.Owner
	b.xim = newXIM(ximLocale(), uint32(b.win), b.ximSend)
	b.xim.preedit = func(s string, cur int) {
		b.out = append(b.out, Event{Kind: EventPreedit, Text: s, CaretPos: int32(cur)})
	}
	b.xim.commit = func(s string) { b.out = append(b.out, Event{Kind: EventText, Text: s}) }
	b.xim.passed = b.keyText
	b.xim.focus = b.winFocus && b.imOn
	b.sendTo(own.Owner, b.a.ximXConnect, uint32(id), 0, 0, 0)
}

// ximSend sends a message to the server.
func (b *x11Backend) ximSend(m []byte) {
	if len(m) <= 20 {
		var d [20]byte
		copy(d[:], m)
		ev := xproto.ClientMessageEvent{Format: 8, Window: b.ximSrv, Type: b.a.ximProtocol,
			Data: xproto.ClientMessageDataUnionData8New(d[:])}
		xproto.SendEvent(b.c, false, b.ximSrv, 0, string(ev.Bytes()))
		return
	}
	b.ximProp = (b.ximProp + 1) % 16
	name := fmt.Sprintf("_DEMIGLASS_XIM%d", b.ximProp)
	r, err := xproto.InternAtom(b.c, false, uint16(len(name)), name).Reply()
	if err != nil {
		return
	}
	b.setPropOn(b.ximSrv, r.Atom, xproto.AtomString, 8, m)
	b.sendTo(b.ximSrv, b.a.ximProtocol, uint32(len(m)), uint32(r.Atom))
}

// ximMessage handles a client message of the XIM transport.
func (b *x11Backend) ximMessage(ev xproto.ClientMessageEvent) {
	if b.xim == nil || ev.Window != b.ximWin {
		return
	}
	d := ev.Data.Data32
	switch ev.Type {
	case b.a.ximXConnect:
		b.ximSrv = xproto.Window(d[0])
		b.xim.start()
	case b.a.ximMoreData:
		if ev.Format == 8 {
			b.ximBuf = append(b.ximBuf, ev.Data.Data8[:]...)
		}
	case b.a.ximProtocol:
		var m []byte
		if ev.Format == 8 {
			m = append(b.ximBuf, ev.Data.Data8[:]...)
		} else {
			r, err := xproto.GetProperty(b.c, true, ev.Window, xproto.Atom(d[1]), xproto.GetPropertyTypeAny, 0, (d[0]+3)/4).Reply()
			if err != nil {
				return
			}
			m = append(b.ximBuf, r.Value...)
		}
		b.ximBuf = nil
		if len(m) >= 4 {
			n := 4 + 4*(int(m[2])|int(m[3])<<8)
			if n < len(m) {
				m = m[:n]
			}
		}
		b.xim.recv(m)
	}
}

// ximFocus tells the input method whether the window and a text widget have
// the focus.
func (b *x11Backend) ximFocus() {
	if b.xim != nil {
		b.xim.setFocus(b.winFocus && b.imOn)
	}
}

func (b *x11Backend) ximClose() {
	if b.xim != nil {
		b.xim.close()
		b.xim = nil
		xproto.DestroyWindow(b.c, b.ximWin)
	}
}
