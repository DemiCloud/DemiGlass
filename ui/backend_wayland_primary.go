//go:build linux

package ui

import "os"

var _ primarySel = (*waylandBackend)(nil)

// The PRIMARY selection on Wayland (zwp_primary_selection_unstable_v1): the
// same shape as the clipboard's data device, with its own requests.
const (
	wlPMgrCreateSource = 0
	wlPMgrGetDevice    = 1
	wlPSourceOffer     = 0
	wlPSourceDestroy   = 1
	wlPDeviceSetSel    = 0
	wlPOfferReceive    = 0
	wlPOfferDestroy    = 1
)

// wlPrimary is the primary selection's state, kept apart from the
// clipboard's.
type wlPrimary struct {
	mgr, dev, source uint32
	text             string
	own              bool
	sel              *wlOffer
}

// initPrimary opens the primary selection's device, once the seat and the
// manager are known.
func (b *waylandBackend) initPrimary() {
	if b.pri.mgr == 0 || b.seat == 0 || b.pri.dev != 0 {
		return
	}
	c := b.conn
	b.pri.dev = c.newID(b.primaryDeviceEvent)
	c.send(b.pri.mgr, wlPMgrGetDevice, b.pri.dev, b.seat)
}

func (b *waylandBackend) primaryDeviceEvent(op uint16, d *wlDecoder) {
	switch op {
	case 0: // data_offer
		o := &wlOffer{id: d.newObject(), primary: true}
		b.offers[o.id] = o
		b.conn.objs[o.id] = func(op uint16, d *wlDecoder) {
			if op == 0 {
				o.mimes = append(o.mimes, d.str())
			}
		}
	case 1: // selection
		id := d.object()
		if b.pri.sel != nil && b.pri.sel.id != id {
			b.dropOffer(b.pri.sel.id)
		}
		b.pri.sel = b.offers[id]
	}
}

func (b *waylandBackend) setPrimary(s string) {
	if b.conn == nil || b.pri.dev == 0 {
		return
	}
	b.pri.text, b.pri.own = s, true
	c := b.conn
	if b.pri.source != 0 {
		c.send(b.pri.source, wlPSourceDestroy)
		delete(c.objs, b.pri.source)
		b.pri.source = 0
	}
	src := c.newID(nil)
	c.objs[src] = func(op uint16, d *wlDecoder) { b.primarySourceEvent(src, op, d) }
	c.send(b.pri.mgr, wlPMgrCreateSource, src)
	for _, m := range wlTextMimes {
		c.send(src, wlPSourceOffer, m)
	}
	c.send(b.pri.dev, wlPDeviceSetSel, src, b.serial)
	b.pri.source = src
	c.flush()
}

func (b *waylandBackend) primarySourceEvent(id uint32, op uint16, d *wlDecoder) {
	switch op {
	case 0: // send
		d.str()
		fd := d.fd()
		if fd < 0 {
			return
		}
		data := []byte(b.pri.text)
		go func() { // the reader may be slow: do not stall the window
			f := os.NewFile(uintptr(fd), "primary")
			_, _ = f.Write(data)
			_ = f.Close()
		}()
	case 1: // cancelled: someone else took the selection
		b.conn.send(id, wlPSourceDestroy)
		delete(b.conn.objs, id)
		if b.pri.source == id {
			b.pri.source, b.pri.own, b.pri.text = 0, false, ""
		}
	}
}

func (b *waylandBackend) primary() string {
	if b.conn == nil {
		return ""
	}
	if b.pri.own {
		return b.pri.text
	}
	if b.pri.sel == nil {
		return ""
	}
	for _, want := range wlTextMimes[:3] {
		if b.pri.sel.has(want) {
			return b.readOffer(b.pri.sel, want)
		}
	}
	return ""
}
