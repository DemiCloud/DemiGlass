//go:build linux

package ui

import (
	"net/url"
	"strings"

	"github.com/jezek/xgb/xproto"
)

// Dragging out of the window: this window is the XDND source. It owns
// XdndSelection, tells the XDND-aware window under the pointer about the drag
// (Enter, Position, Leave, Drop) and serves the data when that window asks.

var _ dragOuter = (*x11Backend)(nil)

type xdndOut struct {
	data    DragData
	live    bool          // the button is held: pointer events belong to the drag
	target  xproto.Window // the window the drag is over, or 0
	ver     uint32        // the XDND version both sides speak
	waiting bool          // a Position is sent and its Status not yet back
	accept  bool          // the target said a drop would be taken
	pendX   int32         // the latest pointer, root coordinates, held while waiting
	pendY   int32
	pend    bool
	types   []xproto.Atom
	icon    *xdndIcon // the drag image window, or nil
}

// dragOut starts the drag. The button is held, so pointer events keep coming
// to this window; they are followed until the button goes up.
func (b *x11Backend) dragOut(d DragData) bool {
	if b.win == 0 || (len(d.Files) == 0 && d.Text == "") {
		return false
	}
	x := &xdndOut{data: d, live: true}
	if len(d.Files) > 0 {
		x.types = append(x.types, b.a.uriList)
	}
	if d.Text != "" {
		x.types = append(x.types, b.a.utf8, b.a.plainUTF8, b.a.plainText)
	}
	b.xout = x
	b.dragIconOpen(d)
	xproto.SetSelectionOwner(b.c, b.win, b.a.xdndSelection, b.lastTime)
	return true
}

// dragOutting reports whether pointer events are going to a drag out.
func (b *x11Backend) dragOutting() bool { return b.xout != nil && b.xout.live }

// xdndTarget is the XDND-aware window under the root point x, y and the
// version it speaks; 0 if there is none.
func (b *x11Backend) xdndTarget(x, y int16) (xproto.Window, uint32) {
	var found xproto.Window
	var ver uint32
	for w := b.root; w != 0; {
		r, err := xproto.TranslateCoordinates(b.c, b.root, w, x, y).Reply()
		if err != nil || r.Child == 0 {
			break
		}
		w = r.Child
		if w == b.win {
			return 0, 0 // back over this window
		}
		if p, err := xproto.GetProperty(b.c, false, w, b.a.xdndAware, xproto.AtomAtom, 0, 1).Reply(); err == nil && p.ValueLen > 0 && len(p.Value) >= 4 {
			found, ver = w, uint32(p.Value[0])|uint32(p.Value[1])<<8
		}
	}
	return found, min(ver, 5)
}

// dragMotion follows the pointer at root coordinates x, y.
func (b *x11Backend) dragMotion(x, y int16) {
	d := b.xout
	b.dragIconMove(x, y)
	if t, ver := b.xdndTarget(x, y); t != d.target {
		b.dragLeave()
		if t != 0 {
			d.target, d.ver = t, ver
			b.dragEnter()
		}
	}
	if d.target == 0 {
		return
	}
	d.pendX, d.pendY, d.pend = int32(x), int32(y), true
	b.dragPosition()
}

func (b *x11Backend) dragEnter() {
	d := b.xout
	flags := d.ver << 24
	var t [3]uint32
	if len(d.types) > 3 { // the rest are in a property of this window
		flags |= 1
		buf := make([]uint32, len(d.types))
		for i, a := range d.types {
			buf[i] = uint32(a)
		}
		b.setProp(b.a.xdndTypeList, xproto.AtomAtom, 32, u32s(buf...))
	} else {
		for i, a := range d.types {
			t[i] = uint32(a)
		}
	}
	d.waiting, d.accept = false, false
	b.sendTo(d.target, b.a.xdndEnter, uint32(b.win), flags, t[0], t[1], t[2])
}

// dragPosition sends the pending pointer position, if the target has answered
// the last one.
func (b *x11Backend) dragPosition() {
	d := b.xout
	if d.target == 0 || d.waiting || !d.pend {
		return
	}
	d.waiting, d.pend = true, false
	b.sendTo(d.target, b.a.xdndPosition, uint32(b.win), 0, uint32(uint16(d.pendX))<<16|uint32(uint16(d.pendY)),
		uint32(b.lastTime), uint32(b.a.xdndActionCopy))
}

func (b *x11Backend) dragLeave() {
	d := b.xout
	if d.target != 0 {
		b.sendTo(d.target, b.a.xdndLeave, uint32(b.win))
	}
	d.target, d.waiting, d.accept, d.pend = 0, false, false, false
}

// dragStatus is the target's answer to a Position.
func (b *x11Backend) dragStatus(d []uint32) {
	x := b.xout
	if x == nil || xproto.Window(d[0]) != x.target {
		return
	}
	x.waiting, x.accept = false, d[1]&1 != 0
	b.dragPosition()
}

// dragFinished is the target saying it has the data.
func (b *x11Backend) dragFinished(d []uint32) {
	if x := b.xout; x != nil && !x.live && xproto.Window(d[0]) == x.target {
		b.xout = nil
	}
}

// dragRelease ends the drag: a drop on a target that said it would take it,
// else a leave.
func (b *x11Backend) dragRelease() {
	d := b.xout
	d.live = false
	b.dragIconClose()
	if d.target != 0 && d.accept {
		b.sendTo(d.target, b.a.xdndDrop, uint32(b.win), 0, uint32(b.lastTime))
		if d.ver < 2 { // no Finished comes
			d.target = 0
		}
		return
	}
	b.dragLeave()
	b.xout = nil
	xproto.SetSelectionOwner(b.c, 0, b.a.xdndSelection, b.lastTime)
}

// dragCancel abandons the drag (Esc).
func (b *x11Backend) dragCancel() {
	b.dragLeave()
	b.dragIconClose()
	b.xout.live = false
	b.xout = nil
	xproto.SetSelectionOwner(b.c, 0, b.a.xdndSelection, b.lastTime)
}

// serveDrag answers a request for the dragged data.
func (b *x11Backend) serveDrag(ev xproto.SelectionRequestEvent) {
	prop := ev.Property
	if prop == 0 {
		prop = ev.Target
	}
	d, ok := b.xout, b.xout != nil
	if ok {
		switch ev.Target {
		case b.a.targets:
			var t []uint32
			for _, a := range d.types {
				t = append(t, uint32(a))
			}
			b.setPropOn(ev.Requestor, prop, xproto.AtomAtom, 32, u32s(append(t, uint32(b.a.targets), uint32(b.a.timestamp))...))
		case b.a.timestamp:
			b.setPropOn(ev.Requestor, prop, xproto.AtomInteger, 32, u32s(uint32(b.lastTime)))
		case b.a.uriList:
			if len(d.data.Files) == 0 {
				ok = false
				break
			}
			b.setPropOn(ev.Requestor, prop, b.a.uriList, 8, []byte(fileURIList(d.data.Files)))
		case b.a.utf8, b.a.plainUTF8, b.a.plainText:
			if d.data.Text == "" {
				ok = false
				break
			}
			b.setPropOn(ev.Requestor, prop, b.a.utf8, 8, []byte(d.data.Text))
		default:
			ok = false
		}
	}
	n := xproto.SelectionNotifyEvent{Time: ev.Time, Requestor: ev.Requestor, Selection: ev.Selection, Target: ev.Target}
	if ok {
		n.Property = prop
	}
	xproto.SendEvent(b.c, false, ev.Requestor, 0, string(n.Bytes()))
}

// fileURIList is files as a text/uri-list: one file:// URI per line.
func fileURIList(files []string) string {
	var sb strings.Builder
	for _, f := range files {
		sb.WriteString((&url.URL{Scheme: "file", Path: f}).String())
		sb.WriteString("\r\n")
	}
	return sb.String()
}
