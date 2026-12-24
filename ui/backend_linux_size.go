//go:build linux

package ui

import (
	"os"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"golang.org/x/sys/unix"
)

// osDisplaySize picks the window system as osBackend does.
func osDisplaySize() (int32, int32, bool) {
	switch os.Getenv("DEMIGLASS_BACKEND") {
	case "x11":
		return x11DisplaySize()
	case "wayland":
		return wlDisplaySize()
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		return 0, 0, false // the terminal
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if w, h, ok := wlDisplaySize(); ok {
			return w, h, true
		}
	}
	return x11DisplaySize()
}

// x11DisplaySize asks the default screen over a short-lived connection.
func x11DisplaySize() (int32, int32, bool) {
	c, err := xgb.NewConn()
	if err != nil {
		return 0, 0, false
	}
	defer c.Close()
	s := xproto.Setup(c).DefaultScreen(c)
	return int32(s.WidthInPixels), int32(s.HeightInPixels), s.WidthInPixels > 0 && s.HeightInPixels > 0
}

// wlDisplaySize reads the first output's current mode in a brief roundtrip.
func wlDisplaySize() (int32, int32, bool) {
	c, err := wlDial()
	if err != nil {
		return 0, 0, false
	}
	defer c.close()
	var w, h int32
	registry := uint32(0)
	registry = c.newID(func(op uint16, d *wlDecoder) {
		if op != 0 { // global
			return
		}
		name, iface, ver := d.u32(), d.str(), d.u32()
		if iface != "wl_output" || ver < 1 {
			return
		}
		id := c.newID(func(op uint16, d *wlDecoder) {
			if op == 1 { // mode: flags, width, height, refresh
				flags, mw, mh := d.u32(), d.i32(), d.i32()
				if flags&1 != 0 && w == 0 { // current
					w, h = mw, mh
				}
			}
		})
		c.send(registry, 0, name, wlNewID{iface, 1, id})
	})
	c.send(1, wlDisplayGetRegistry, registry)
	// Two roundtrips: the globals arrive, then the bound outputs' modes.
	for range 2 {
		done := false
		cb := c.newID(func(uint16, *wlDecoder) { done = true })
		c.send(1, wlDisplaySync, cb)
		deadline := time.Now().Add(2 * time.Second)
		for !done {
			left := time.Until(deadline)
			if left <= 0 {
				return 0, 0, false
			}
			c.flush()
			fds := []unix.PollFd{{Fd: int32(c.fd), Events: unix.POLLIN}}
			if _, err := unix.Poll(fds, pollMillis(left)); err == nil && fds[0].Revents != 0 {
				c.fill()
			}
			c.dispatch()
			if c.err != nil {
				return 0, 0, false
			}
		}
	}
	return w, h, w > 0 && h > 0
}
