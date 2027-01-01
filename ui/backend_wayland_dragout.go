//go:build linux

package ui

import (
	"image"
	"os"
)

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
	c.send(b.dataDev, wlDeviceStartDrag, src, b.surface, b.makeDragIcon(d.Image), b.btnSer)
	c.flush()
	return true
}

// makeDragIcon builds the icon surface of a drag from img, 48 logical pixels
// at the buffer scale. It returns 0 (no icon) for a nil image or on failure.
func (b *waylandBackend) makeDragIcon(img image.Image) uint32 {
	scale := int(b.bufScale())
	pix, w, h := dragIconBGRA(img, 48*scale)
	if pix == nil {
		return 0
	}
	bf, err := b.newBuffer(w, h, wlShmFormatARGB8888)
	if err != nil {
		return 0
	}
	copy(bf.data, pix)
	c := b.conn
	surf := c.newID(nil)
	c.send(b.compositor, 0, surf)
	if b.compVer >= 3 {
		c.send(surf, wlSurfaceSetScale, int32(scale))
	}
	c.send(surf, wlSurfaceAttach, bf.id, int32(0), int32(0))
	c.send(surf, wlSurfaceDamage, int32(0), int32(0), int32(w), int32(h))
	c.send(surf, wlSurfaceCommit)
	b.dragIcon, b.dragIconBuf = surf, bf
	return surf
}

// endDragOut forgets the drag from this window, if any.
func (b *waylandBackend) endDragOut() {
	if b.dragSrc == 0 {
		return
	}
	b.conn.send(b.dragSrc, wlSourceDestroy)
	delete(b.conn.objs, b.dragSrc)
	b.dragSrc, b.dragData = 0, DragData{}
	if b.dragIcon != 0 {
		b.conn.send(b.dragIcon, 0) // wl_surface.destroy
		delete(b.conn.objs, b.dragIcon)
		b.destroyBuffer(b.dragIconBuf)
		delete(b.conn.objs, b.dragIconBuf.id)
		b.dragIcon, b.dragIconBuf = 0, nil
	}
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
			_, _ = f.Write(data)
			_ = f.Close()
		}()
	case 2, 4: // cancelled, or the target has the data
		if b.dragSrc == id {
			b.endDragOut()
			b.conn.flush()
		}
	}
}
