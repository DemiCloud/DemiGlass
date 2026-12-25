//go:build linux

package ui

import "os"

// Dragging out of the window: a wl_data_source started with start_drag, using
// the serial of the button press. The compositor runs the drag from then on
// and asks for the data with send.

var _ dragOuter = (*waylandBackend)(nil)

const (
	wlDeviceStartDrag  = 0
	wlSourceSetActions = 2
)

func (b *waylandBackend) dragOut(d DragData) bool {
	if b.conn == nil || b.ddm == 0 || b.dataDev == 0 || b.btnSer == 0 || (len(d.Files) == 0 && d.Text == "") {
		return false
	}
	c := b.conn
	b.endDragOut()
	src := c.newID(nil)
	b.dragSrc, b.dragData = src, d
	c.objs[src] = func(op uint16, dec *wlDecoder) { b.dragSourceEvent(src, op, dec) }
	c.send(b.ddm, wlDDMCreateSource, src)
	if len(d.Files) > 0 {
		c.send(src, wlSourceOffer, wlURIList)
	}
	if d.Text != "" {
		for _, m := range wlTextMimes {
			c.send(src, wlSourceOffer, m)
		}
	}
	if b.ddmVer >= 3 {
		c.send(src, wlSourceSetActions, uint32(1)) // copy
	}
	c.send(b.dataDev, wlDeviceStartDrag, src, b.surface, uint32(0), b.btnSer)
	c.flush()
	return true
}

// endDragOut forgets the drag from this window, if any.
func (b *waylandBackend) endDragOut() {
	if b.dragSrc == 0 {
		return
	}
	b.conn.send(b.dragSrc, wlSourceDestroy)
	delete(b.conn.objs, b.dragSrc)
	b.dragSrc, b.dragData = 0, DragData{}
}

func (b *waylandBackend) dragSourceEvent(id uint32, op uint16, d *wlDecoder) {
	switch op {
	case 1: // send
		mime := d.str()
		fd := d.fd()
		if fd < 0 {
			return
		}
		data := []byte(b.dragData.Text)
		if mime == wlURIList {
			data = []byte(fileURIList(b.dragData.Files))
		}
		go func() { // the reader may be slow: do not stall the window
			f := os.NewFile(uintptr(fd), "drag")
			f.Write(data)
			f.Close()
		}()
	case 2, 4: // cancelled, or the target has the data
		if b.dragSrc == id {
			b.endDragOut()
			b.conn.flush()
		}
	}
}
