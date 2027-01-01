//go:build linux

package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestWlEncodeDecode(t *testing.T) {
	msg, fds := wlEncode(7, 3, uint32(1), int32(-2), wlFixed(0x180), "hi", []byte{1, 2, 3}, wlNewID{"wl_seat", 5, 9})
	if len(fds) != 0 {
		t.Fatalf("fds = %v", fds)
	}
	if len(msg)%4 != 0 || int(msg[4])|int(msg[5])<<8 != 3 || int(msg[6])|int(msg[7])<<8 != len(msg) {
		t.Fatalf("header = % x (len %d)", msg[:8], len(msg))
	}
	d := &wlDecoder{b: msg[8:], fds: new([]int)}
	if d.u32() != 1 || d.i32() != -2 || d.fixed().float() != 1.5 || d.str() != "hi" || !bytes.Equal(d.array(), []byte{1, 2, 3}) {
		t.Error("round trip mismatch")
	}
	if d.str() != "wl_seat" || d.u32() != 5 || d.u32() != 9 || d.bad {
		t.Error("new_id mismatch")
	}
	short := &wlDecoder{b: []byte{1, 2}, fds: new([]int)}
	short.u32()
	if !short.bad {
		t.Error("short read not flagged")
	}
}

func TestWlFDPassing(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	a, b := newWlConn(sv[0]), newWlConn(sv[1])
	defer a.close()
	defer b.close()
	p := make([]int, 2)
	if err := unix.Pipe2(p, unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(p[0]) }()
	var got string
	b.objs[5] = func(op uint16, d *wlDecoder) {
		got = d.str()
		fd := d.fd()
		_, _ = unix.Write(fd, []byte("ok"))
		_ = unix.Close(fd)
	}
	a.send(5, 1, "name", wlFD(p[1]))
	_ = unix.Close(p[1])
	a.flush()
	for i := 0; i < 100 && !b.fill(); i++ {
		time.Sleep(time.Millisecond)
	}
	b.dispatch()
	buf := make([]byte, 8)
	n, _ := unix.Read(p[0], buf)
	if got != "name" || string(buf[:n]) != "ok" {
		t.Errorf("got %q, pipe %q", got, buf[:n])
	}
}

func TestWlKeymap(t *testing.T) {
	const km = `xkb_keymap {
xkb_keycodes "evdev" { <ESC> = 9; <AE01> = 10; <AD01> = 24; <AC01> = 38; <SPCE> = 65; };
xkb_symbols "pc" {
	key <AE01> { [ 1, exclam ] };
	key <AD01> { [ q, Q ], [ eacute, Eacute ] };
	key <AC01> { type= "ALPHABETIC", [ a, A ] };
	key <SPCE> { [ space ] };
};
};`
	m := parseXKBKeymap(km)
	if m == nil {
		t.Fatal("keymap did not parse")
	}
	if r := keyRune(m[2], 0); r != '1' {
		t.Errorf("1 = %q", r)
	}
	if r := keyRune(m[2], xShift); r != '!' {
		t.Errorf("! = %q", r)
	}
	if r := keyRune(m[30], xShift); r != 'A' {
		t.Errorf("A = %q", r)
	}
	if r := keyRune(m[16], 0); r != 'q' {
		t.Errorf("q = %q", r)
	}
	if r := keyRune(m[57], 0); r != ' ' {
		t.Errorf("space = %q", r)
	}
	for name, want := range map[string]uint32{"eacute": 0xE9, "ydiaeresis": 0xFF, "nobreakspace": 0xA0, "ssharp": 0xDF, "U20AC": 0x10020AC, "a": 'a'} {
		if got := keysymByName(name); got != want {
			t.Errorf("keysym %s = %#x, want %#x", name, got, want)
		}
	}
	if keysymByName("no_such_keysym") != 0 {
		t.Error("unknown name has a keysym")
	}
	if r := keyRune(usLayout[30], 0); r != 'a' {
		t.Errorf("fallback a = %q", r)
	}
}

func TestWlClickCounter(t *testing.T) {
	var c clickCounter
	t0 := time.Now()
	for i, want := range []uint8{1, 2, 3} {
		if got := c.count(1, 10, 10, t0.Add(time.Duration(i)*100*time.Millisecond)); got != want {
			t.Errorf("click %d = %d, want %d", i, got, want)
		}
	}
	if got := c.count(1, 10, 10, t0.Add(2*time.Second)); got != 1 {
		t.Errorf("late click = %d", got)
	}
	if got := c.count(1, 50, 10, t0.Add(2100*time.Millisecond)); got != 1 {
		t.Errorf("far click = %d", got)
	}
	if got := c.count(3, 50, 10, t0.Add(2200*time.Millisecond)); got != 1 {
		t.Errorf("other button = %d", got)
	}
}

func TestWlConvertXRGB(t *testing.T) {
	src := []byte{1, 2, 3, 255, 10, 20, 30, 128, 0, 0, 0, 0, 0, 0, 0, 0}
	for _, name := range []string{"aligned", "offset"} {
		in := src
		if name == "offset" { // an odd start takes the byte loop
			in = append([]byte{9}, src...)[1:]
		}
		dst := make([]byte, 16)
		convertXRGB(dst, in, 2, 2, 8)
		if !bytes.Equal(dst[:8], []byte{3, 2, 1, 255, 30, 20, 10, 255}) {
			t.Errorf("%s: dst = %v", name, dst[:8])
		}
	}
}

// fakeCompositor is just enough of a compositor to open a window against: it
// advertises the globals, configures the toplevel, takes shm buffers and
// reports the pixels of each committed frame.
type fakeCompositor struct {
	c      *wlConn
	frames chan []byte
	mu     sync.Mutex
	conf   [2]int32
	done   chan struct{}
	pools  map[uint32][]byte
	bufs   map[uint32][]byte
	surf   uint32
	attach uint32
	titles []string
	extra  []string // more globals, by interface name
	dest   [2]int32 // the last wp_viewport.set_destination
	reqs   []string // wl_data_offer requests, in order
}

func startFakeCompositor(t *testing.T, fd int, w, h int32, extra ...string) *fakeCompositor {
	f := &fakeCompositor{extra: extra, c: newWlConn(fd), frames: make(chan []byte, 8), conf: [2]int32{w, h},
		done: make(chan struct{}), pools: map[uint32][]byte{}, bufs: map[uint32][]byte{}}
	f.c.objs[1] = f.display
	go f.serve()
	return f
}

func (f *fakeCompositor) serve() {
	defer close(f.done)
	for {
		f.c.flush()
		fds := []unix.PollFd{{Fd: int32(f.c.fd), Events: unix.POLLIN}}
		if _, err := unix.Poll(fds, 100); err != nil && err != unix.EINTR {
			return
		}
		if fds[0].Revents != 0 {
			f.c.fill()
		}
		f.c.dispatch()
		if f.c.err != nil {
			return
		}
	}
}

func (f *fakeCompositor) display(op uint16, d *wlDecoder) {
	id := d.newObject()
	switch op {
	case 0: // sync
		f.c.send(id, 0, uint32(0))
	case 1: // get_registry
		for i, g := range []struct {
			name string
			ver  uint32
		}{{"wl_compositor", 4}, {"wl_shm", 1}, {"xdg_wm_base", 2}, {"wl_seat", 5}, {"wl_output", 3},
			{"wl_data_device_manager", 3}, {"wp_viewporter", 1}, {"wp_fractional_scale_manager_v1", 1}, {"xdg_session_manager_v1", 1}, {"zxdg_decoration_manager_v1", 1}, {"zwp_text_input_manager_v3", 1},
			{"zwp_relative_pointer_manager_v1", 1}, {"zwp_pointer_constraints_v1", 1}, {"xdg_activation_v1", 1}, {"xdg_toplevel_icon_manager_v1", 1}} {
			if i >= 5 && !slices.Contains(f.extra, g.name) {
				continue
			}
			f.c.send(id, 0, uint32(i+1), g.name, g.ver)
		}
		f.c.objs[id] = f.registry
	}
}

func (f *fakeCompositor) registry(op uint16, d *wlDecoder) {
	d.u32()
	iface, _, id := d.str(), d.u32(), d.newObject()
	switch iface {
	case "wl_compositor":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			sid := d.newObject()
			if f.surf == 0 { // the first is the window; the rest are cursors
				f.surf = sid
				f.c.objs[sid] = f.surface
			}
		}
	case "wl_shm":
		f.c.objs[id] = f.shm
	case "wp_viewporter":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			vid := d.newObject()
			f.c.objs[vid] = func(op uint16, d *wlDecoder) {
				if op == 2 {
					f.mu.Lock()
					f.dest = [2]int32{d.i32(), d.i32()}
					f.mu.Unlock()
				}
			}
		}
	case "zxdg_decoration_manager_v1":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			if op == 1 { // get_toplevel_decoration
				f.c.objs[d.newObject()] = func(uint16, *wlDecoder) {}
			}
		}
	case "wp_fractional_scale_manager_v1":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			fid := d.newObject()
			f.c.send(fid, 0, uint32(180)) // 1.5x
		}
	case "zwp_text_input_manager_v3":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			if op == 1 {
				f.textInput(d.newObject())
			}
		}
	case "wl_data_device_manager":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			switch op {
			case 0: // create_data_source
				f.source(d.newObject())
			case 1:
				f.drags(d.newObject())
			}
		}
	case "xdg_wm_base":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			if op != 2 {
				return
			}
			xid := d.newObject()
			f.c.objs[xid] = func(op uint16, d *wlDecoder) {
				if op == 1 { // get_toplevel
					tid := d.newObject()
					f.c.objs[tid] = func(op uint16, d *wlDecoder) {
						if op == 2 {
							f.mu.Lock()
							f.titles = append(f.titles, d.str())
							f.mu.Unlock()
						}
					}
					f.c.send(tid, 0, f.conf[0], f.conf[1], []byte{})
					f.c.send(xid, 0, uint32(42))
				}
			}
		}
	case "xdg_toplevel_icon_manager_v1":
		f.c.send(id, 0, int32(48)) // icon_size
		f.c.send(id, 1)            // done
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			switch op {
			case 1: // create_icon
				iid := d.newObject()
				f.c.objs[iid] = func(op uint16, d *wlDecoder) {
					if op == 2 { // add_buffer
						d.u32()
						f.mu.Lock()
						f.reqs = append(f.reqs, fmt.Sprintf("icon buffer scale %d", d.i32()))
						f.mu.Unlock()
					}
				}
			case 2: // set_icon
				f.mu.Lock()
				f.reqs = append(f.reqs, "set_icon")
				f.mu.Unlock()
			}
		}
	case "xdg_activation_v1":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			switch op {
			case 1: // get_activation_token
				tid := d.newObject()
				f.c.objs[tid] = func(op uint16, d *wlDecoder) {
					switch op {
					case 0: // set_serial
						f.mu.Lock()
						f.reqs = append(f.reqs, fmt.Sprintf("token serial %d", d.u32()))
						f.mu.Unlock()
					case 3: // commit
						f.c.send(tid, 0, "tok-1")
					}
				}
			case 2: // activate
				f.mu.Lock()
				f.reqs = append(f.reqs, "activate "+d.str())
				f.mu.Unlock()
			}
		}
	case "xdg_session_manager_v1":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			if op != 1 {
				return
			}
			sid, reason, name := d.newObject(), d.u32(), d.str()
			f.mu.Lock()
			f.reqs = append(f.reqs, fmt.Sprintf("get_session %d %q", reason, name))
			f.mu.Unlock()
			f.c.objs[sid] = func(op uint16, d *wlDecoder) {
				if op == 3 {
					d.newObject()
					d.object()
					f.mu.Lock()
					f.reqs = append(f.reqs, "restore "+d.str())
					f.mu.Unlock()
				}
			}
			if name == "" {
				f.c.send(sid, 0, "new-session")
			}
		}
	case "zwp_relative_pointer_manager_v1":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			if op == 1 { // get_relative_pointer: report one move at once
				rid := d.newObject()
				f.c.objs[rid] = func(uint16, *wlDecoder) {}
				f.c.send(rid, 0, uint32(0), uint32(0), wlFixed(0), wlFixed(0), wlFixed(4*256), wlFixed(-2*256))
			}
		}
	case "zwp_pointer_constraints_v1":
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			if op == 1 { // lock_pointer
				lid := d.newObject()
				f.c.objs[lid] = func(op uint16, d *wlDecoder) {
					f.mu.Lock()
					f.reqs = append(f.reqs, "unlock")
					f.mu.Unlock()
				}
				f.mu.Lock()
				f.reqs = append(f.reqs, "lock_pointer")
				f.mu.Unlock()
			}
		}
	case "wl_output":
		f.c.send(id, 3, int32(2)) // scale 2
		f.c.send(id, 2)
	case "wl_seat":
		f.c.send(id, 0, uint32(3))
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			pid := d.newObject()
			f.c.objs[pid] = func(uint16, *wlDecoder) {}
			if op == 0 { // pointer: enter, move, two quick presses
				f.c.send(pid, 0, uint32(1), f.surf, wlFixed(10*256), wlFixed(20*256))
				f.c.send(pid, 2, uint32(0), wlFixed(12*256), wlFixed(21*256))
				for range 2 {
					f.c.send(pid, 3, uint32(2), uint32(0), uint32(0x110), uint32(1))
					f.c.send(pid, 3, uint32(3), uint32(0), uint32(0x110), uint32(0))
				}
			} else { // keyboard: press and release "a"
				f.c.send(pid, 3, uint32(4), uint32(0), uint32(30), uint32(1))
				f.c.send(pid, 3, uint32(5), uint32(0), uint32(30), uint32(0))
			}
		}
	}
}

// drags runs two drags over the window as soon as the data device exists: a
// file list that is dropped, then a plain one that leaves.
func (f *fakeCompositor) drags(dev uint32) {
	note := func(s string) {
		f.mu.Lock()
		f.reqs = append(f.reqs, s)
		f.mu.Unlock()
	}
	offer := func(id uint32, mime string) {
		f.c.objs[id] = func(op uint16, d *wlDecoder) {
			switch op {
			case 0:
				note("accept " + mimeOf(d))
			case 1:
				m := d.str()
				note("receive " + m)
				fd := d.fd()
				if m != "text/uri-list" {
					_, _ = unix.Write(fd, []byte("dropped \u00e9text"))
					_ = unix.Close(fd)
					return
				}
				_, _ = unix.Write(fd, []byte("# c\r\nfile:///tmp/a%20b.txt\r\nhttp://example.org/x\r\nfile://host/tmp/\u00e9\r\n"))
				_ = unix.Close(fd)
			case 2:
				note("destroy")
			case 3:
				note("finish")
			case 4:
				note("actions")
			}
		}
		f.c.send(dev, 0, id)
		f.c.send(id, 0, mime)
	}
	f.c.objs[dev] = func(op uint16, d *wlDecoder) {
		if op == 0 { // start_drag
			src, _, icon, serial := d.u32(), d.u32(), d.u32(), d.u32()
			note(fmt.Sprintf("start_drag serial=%d icon=%v", serial, icon != 0))
			f.sendDrag(src)
		}
	}
	offer(0xFF000001, "text/uri-list")
	f.c.send(dev, 1, uint32(7), f.surf, wlFixed(5*256), wlFixed(5*256), uint32(0xFF000001))
	f.c.send(dev, 4)
	offer(0xFF000002, "text/uri-list")
	f.c.send(dev, 1, uint32(8), f.surf, wlFixed(5*256), wlFixed(5*256), uint32(0xFF000002))
	f.c.send(dev, 2)
	offer(0xFF000003, "text/plain;charset=utf-8")
	f.c.send(dev, 1, uint32(9), f.surf, wlFixed(5*256), wlFixed(5*256), uint32(0xFF000003))
	f.c.send(dev, 4)
}

// source records a drag source's requests.
func (f *fakeCompositor) source(id uint32) {
	f.c.objs[id] = func(op uint16, d *wlDecoder) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch op {
		case 0:
			f.reqs = append(f.reqs, "source offer "+d.str())
		case 1:
			f.reqs = append(f.reqs, "source destroy")
		case 2:
			f.reqs = append(f.reqs, fmt.Sprintf("source actions %d", d.u32()))
		}
	}
}

// sendDrag asks the drag source for its file list, then finishes the drag.
func (f *fakeCompositor) sendDrag(src uint32) {
	p := make([]int, 2)
	if unix.Pipe2(p, unix.O_CLOEXEC) != nil {
		return
	}
	f.c.send(src, 1, "text/uri-list", wlFD(p[1]))
	_ = unix.Close(p[1])
	f.c.send(src, 4)
	go func() {
		buf := make([]byte, 256)
		n, _ := unix.Read(p[0], buf)
		_ = unix.Close(p[0])
		f.mu.Lock()
		f.reqs = append(f.reqs, "data "+strings.TrimSpace(string(buf[:n])))
		f.mu.Unlock()
	}()
}

func mimeOf(d *wlDecoder) string { d.u32(); return d.str() }

func (f *fakeCompositor) shm(op uint16, d *wlDecoder) {
	pid, fd, size := d.newObject(), d.fd(), d.u32()
	data, err := unix.Mmap(fd, 0, int(size), unix.PROT_READ, unix.MAP_SHARED)
	_ = unix.Close(fd)
	if err != nil {
		return
	}
	f.c.objs[pid] = func(op uint16, d *wlDecoder) {
		if op != 0 {
			return
		}
		id, off, w, h := d.newObject(), d.i32(), d.i32(), d.i32()
		f.bufs[id] = data[off : off+w*h*4]
	}
}

func (f *fakeCompositor) surface(op uint16, d *wlDecoder) {
	switch op {
	case 1:
		f.attach = d.object()
	case 6: // commit
		if buf := f.bufs[f.attach]; buf != nil {
			f.frames <- append([]byte(nil), buf...)
			f.c.send(f.attach, 0) // release
			f.attach = 0
		}
	}
}

func TestWaylandFake(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40) // 2x scale: 160x80 pixels
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	if err := b.open(windowOpts{title: "fake", size: Size{200, 100}, minSize: Size{50, 50}}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		b.close()
		<-f.done
	}()
	ww, wh, pw, ph, dpi := b.size()
	if ww != 160 || wh != 80 || pw != ww || ph != wh || dpi != 2 {
		t.Fatalf("size = %d %d %d %d %v", ww, wh, pw, ph, dpi)
	}
	frame := make([]byte, 160*80*4)
	for i := 0; i < len(frame); i += 4 {
		copy(frame[i:], []byte{1, 2, 3, 255})
	}
	copy(frame[4:], []byte{10, 20, 30, 255})
	b.presentRGBA(frame, 160, 80, 160*4) // hidden: dropped
	b.show()
	var got []Event
	b.wait(time.Second, func(e Event) { got = append(got, e) })
	b.presentRGBA(frame, 160, 80, 160*4)
	select {
	case px := <-f.frames:
		if len(px) != len(frame) || !bytes.Equal(px[:8], []byte{3, 2, 1, 255, 30, 20, 10, 255}) {
			t.Errorf("pixels = %v", px[:8])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no frame reached the compositor")
	}
	select {
	case <-f.frames:
		t.Error("the hidden frame was sent")
	default:
	}
	b.wait(50*time.Millisecond, func(e Event) { got = append(got, e) })
	var move, downs, text, keys int
	for _, e := range got {
		switch e.Kind {
		case EventMouseMove:
			move++
			if e.X != 24 || e.Y != 42 {
				t.Errorf("move at %d,%d", e.X, e.Y)
			}
		case EventMouseDown:
			downs++
			if e.Clicks != uint8(downs) || e.Button != 1 {
				t.Errorf("press %d: clicks %d button %d", downs, e.Clicks, e.Button)
			}
		case EventText:
			text++
			if e.Text != "a" {
				t.Errorf("text %q", e.Text)
			}
		case EventKey:
			keys++
		}
	}
	if move != 1 || downs != 2 || text != 1 || keys != 1 {
		t.Errorf("events: %d moves, %d presses, %d text, %d keys", move, downs, text, keys)
	}
	b.setClipboard("clip") // no data device manager: kept locally
	if s := b.clipboard(); s != "clip" {
		t.Errorf("clipboard = %q", s)
	}
	b.setClipboard("") // clearing
	if s := b.clipboard(); s != "" {
		t.Errorf("cleared clipboard = %q", s)
	}
	b.setPrimary("sel") // no primary selection manager: nothing to send to
	if s := b.primary(); s != "" {
		t.Errorf("primary = %q", s)
	}
	b.setTitle("renamed")
	b.maximize()
	b.restore()
	b.minimize()
	b.wait(50*time.Millisecond, func(Event) {})
	var titles []string // the fake reads on its own goroutine, so give it time
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(time.Millisecond) {
		f.mu.Lock()
		titles = f.titles
		f.mu.Unlock()
		if len(titles) >= 2 || time.Now().After(end) {
			break
		}
	}
	if len(titles) != 2 || titles[0] != "fake" || titles[1] != "renamed" {
		t.Errorf("titles = %q", titles)
	}
}

func TestWaylandOpenFails(t *testing.T) {
	b := &waylandBackend{dial: func() (*wlConn, error) { return nil, os.ErrNotExist }}
	if err := b.open(windowOpts{size: Size{10, 10}}); err == nil {
		t.Error("open succeeded without a compositor")
	}
	b.close() // after a failed open
	b.close()
	b.wake()
}

func TestWaylandPresent(t *testing.T) {
	if os.Getenv("DEMIGLASS_TEST_WINDOWS") == "" { // it shows a real window and takes focus
		t.Skip("set DEMIGLASS_TEST_WINDOWS=1 to open a real window")
	}
	if wlProbe() == false {
		t.Skip("no Wayland compositor")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	b := newSoftBackend(&waylandBackend{})
	if err := b.open(windowOpts{title: "test \u00e9", size: Size{200, 100}, minSize: Size{100, 50}}); err != nil {
		t.Skipf("cannot open a Wayland window: %v", err)
	}
	defer b.close()
	ww, wh, pw, ph, dpi := b.size()
	if ww <= 0 || wh <= 0 || pw != ww || ph != wh || dpi < 1 {
		t.Fatalf("size = %d %d %d %d %v", ww, wh, pw, ph, dpi)
	}
	b.clear(color.NRGBA{255, 0, 0, 255})
	b.show()
	end := time.Now().Add(time.Second)
	quit := false
	for time.Now().Before(end) {
		b.present()
		b.wait(100*time.Millisecond, func(e Event) { quit = quit || e.Kind == eventQuit })
	}
	if quit {
		t.Error("the compositor closed the window or the connection")
	}
	b.setClipboard("h\u00e9llo")
	if s := b.clipboard(); s != "h\u00e9llo" {
		t.Errorf("clipboard = %q", s)
	}
	b.wake()
	b.wait(time.Second, func(Event) {})
}

func TestWaylandDrop(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40, "wl_data_device_manager")
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	if err := b.open(windowOpts{title: "fake", size: Size{200, 100}, minSize: Size{50, 50}}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		b.close()
		<-f.done
	}()
	var drops []string
	var text string
	var kinds []DropKind
	b.wait(100*time.Millisecond, func(e Event) {
		switch e.Kind {
		case EventDropFile:
			drops = append(drops, e.Files...)
		case EventDropText:
			text = e.Text
		case eventDragOver:
			kinds = append(kinds, e.drop)
		}
	})
	if text != "dropped \u00e9text" {
		t.Errorf("dropped text = %q", text)
	}
	if want := []DropKind{DropFiles | DropText, DropFiles | DropText, DropText}; !slices.Equal(kinds, want) {
		t.Errorf("hover kinds = %v, want %v", kinds, want)
	}
	if want := []string{"/tmp/a b.txt", "/tmp/\u00e9"}; !slices.Equal(drops, want) {
		t.Errorf("drops = %q, want %q", drops, want)
	}
	f.mu.Lock()
	reqs := f.reqs
	f.mu.Unlock()
	want := []string{"accept text/uri-list", "actions", "receive text/uri-list", "finish", "destroy",
		"accept text/uri-list", "actions", "destroy",
		"accept text/plain;charset=utf-8", "actions", "receive text/plain;charset=utf-8", "finish", "destroy"}
	if !slices.Equal(reqs, want) {
		t.Errorf("offer requests = %q, want %q", reqs, want)
	}
}

func TestWaylandFractional(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40, "wp_viewporter", "wp_fractional_scale_manager_v1")
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	if err := b.open(windowOpts{title: "fake", size: Size{200, 100}, minSize: Size{50, 50}}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		b.close()
		<-f.done
	}()
	ww, wh, pw, ph, dpi := b.size()
	if ww != 120 || wh != 60 || pw != ww || ph != wh || dpi != 1.5 {
		t.Fatalf("size = %d %d %d %d %v", ww, wh, pw, ph, dpi)
	}
	b.show()
	var got []Event
	b.wait(time.Second, func(e Event) { got = append(got, e) })
	for _, e := range got {
		if e.Kind == EventMouseMove && (e.X != 18 || e.Y != 32) {
			t.Errorf("move at %d,%d", e.X, e.Y)
		}
	}
	if b.edgeAt(60, 30) != HitNormal || b.edgeAt(60, 0) != HitResizeTop || b.edgeAt(119, 59) != HitResizeBottomRight {
		t.Error("edges")
	}
	b.presentRGBA(make([]byte, 120*60*4), 120, 60, 120*4)
	select {
	case px := <-f.frames:
		if len(px) != 120*60*4 {
			t.Errorf("frame of %d bytes", len(px))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no frame reached the compositor")
	}
	f.mu.Lock()
	dest := f.dest
	f.mu.Unlock()
	if dest != [2]int32{80, 40} {
		t.Errorf("destination = %v", dest)
	}
}

// A new preferred_scale while the window is open (the user changed the
// display scale) resizes: an event, and size() reports the new scale.
func TestWaylandScaleChange(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40, "wp_viewporter", "wp_fractional_scale_manager_v1")
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	if err := b.open(windowOpts{title: "fake", size: Size{200, 100}, minSize: Size{50, 50}}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		b.close()
		<-f.done
	}()
	b.show()
	b.wait(100*time.Millisecond, func(Event) {})
	if _, _, _, _, dpi := b.size(); dpi != 1.5 {
		t.Fatalf("dpi = %v, want 1.5", dpi)
	}
	b.fracScaleEvent(0, &wlDecoder{b: []byte{240, 0, 0, 0}}) // 240/120 = 2x
	resized := false
	b.wait(100*time.Millisecond, func(e Event) { resized = resized || e.Kind == eventResize })
	if !resized {
		t.Error("no resize event")
	}
	if ww, wh, pw, ph, dpi := b.size(); dpi != 2 || ww != 160 || wh != 80 || pw != ww || ph != wh {
		t.Errorf("size = %d %d %d %d %v, want 160x80 at 2", ww, wh, pw, ph, dpi)
	}
}

func TestWlDeadKeys(t *testing.T) {
	useCompose(t, nil)
	m := parseXKBKeymap(`xkb_keycodes "e" { <AD01> = 24; <AC01> = 38; <AC02> = 39; <AD02> = 25; <AD03> = 26; };
xkb_symbols "p" { key <AD01> { [ dead_acute, dead_diaeresis ] }; key <AC01> { [ a, A ] };
key <AC02> { [ Multi_key, Multi_key ] }; key <AD02> { [ dead_caron, dead_cedilla ] }; key <AD03> { [ e, E ] }; };`)
	if m == nil || keySym(m[16], 0) != 0xFE51 || keySym(m[16], xShift) != 0xFE57 || keySym(m[31], 0) != keysymMultiKey {
		t.Fatal("dead keysyms not read")
	}
	b := &waylandBackend{syms: m}
	press := func(code uint32) {
		b.key(code, true, false)
		b.key(code, false, false)
	}
	press(16) // dead acute, a
	press(30)
	press(17) // dead caron, e
	press(18)
	press(31) // Compose, a, e
	press(30)
	press(18)
	b.mods = xShift // dead cedilla (shift), then e
	press(17)
	b.mods = 0
	press(18)
	var text []string
	for _, e := range b.out {
		if e.Kind == EventText {
			text = append(text, e.Text)
		}
	}
	if !slices.Equal(text, []string{"\u00e1", "\u011b", "\u00e6", "\u0229"}) {
		t.Errorf("text = %q", text)
	}
}

func TestWaylandSession(t *testing.T) {
	for _, saved := range []string{"", "old-id"} {
		sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
		if err != nil {
			t.Fatal(err)
		}
		f := startFakeCompositor(t, sv[1], 80, 40, "xdg_session_manager_v1")
		b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
		var got string
		o := windowOpts{title: "s", size: Size{200, 100}, minSize: Size{50, 50}, session: saved, onSession: func(id string) { got = id }}
		if err := b.open(o); err != nil {
			t.Fatal(err)
		}
		b.wait(50*time.Millisecond, func(Event) {})
		f.mu.Lock()
		reqs := strings.Join(f.reqs, "|")
		f.mu.Unlock()
		want := `get_session 1 ""|restore main`
		wantID := "new-session"
		if saved != "" {
			want, wantID = `get_session 1 "old-id"|restore main`, ""
		}
		if !strings.Contains(reqs, want) || got != wantID {
			t.Errorf("saved %q: reqs %q, saved id %q; want %q, %q", saved, reqs, got, want, wantID)
		}
		b.close()
		<-f.done
	}
}

func TestWaylandClientDeco(t *testing.T) {
	for _, tc := range []struct {
		name     string
		o        windowOpts
		extra    []string
		wantDeco bool
	}{
		{"none offered", windowOpts{capH: 30}, nil, true},
		{"borderless", windowOpts{capH: 30, borderless: true}, nil, false},
		{"no bar asked", windowOpts{}, nil, false},
		{"server decorations", windowOpts{capH: 30}, []string{"zxdg_decoration_manager_v1"}, false},
	} {
		sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
		if err != nil {
			t.Fatal(err)
		}
		f := startFakeCompositor(t, sv[1], 0, 0, tc.extra...)
		b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
		tc.o.title, tc.o.size, tc.o.minSize = "x", Size{200, 100}, Size{50, 50}
		if err := b.open(tc.o); err != nil {
			t.Fatal(tc.name, err)
		}
		if got := b.clientDeco(); got != tc.wantDeco {
			t.Errorf("%s: clientDeco = %v", tc.name, got)
		}
		if tc.wantDeco && b.lh != 130 {
			t.Errorf("%s: height = %d, want the bar added", tc.name, b.lh)
		}
		b.close()
		<-f.done
	}
}

// textInput plays an input method: it enters the window, composes "ab" after
// the first commit and commits "X" after the second.
func (f *fakeCompositor) textInput(id uint32) {
	commits := 0
	f.c.send(id, 0, f.surf)
	f.c.objs[id] = func(op uint16, d *wlDecoder) {
		f.mu.Lock()
		f.reqs = append(f.reqs, fmt.Sprintf("ti %d", op))
		f.mu.Unlock()
		if op != wlTICommit {
			return
		}
		commits++
		switch commits {
		case 1:
			f.c.send(id, 2, "ab", int32(1), int32(1))
			f.c.send(id, 5, uint32(1))
		case 2:
			f.c.send(id, 3, "X")
			f.c.send(id, 5, uint32(2))
		}
	}
}

func TestWaylandTextInput(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40, "zwp_text_input_manager_v3")
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	if err := b.open(windowOpts{title: "ti", size: Size{200, 100}, minSize: Size{50, 50}}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		b.close()
		<-f.done
	}()
	var got []Event
	b.wait(100*time.Millisecond, func(e Event) { got = append(got, e) })
	b.setIME(true, Rect{10, 20, 2, 16})
	b.wait(200*time.Millisecond, func(e Event) { got = append(got, e) })
	b.setIME(false, Rect{})
	b.wait(200*time.Millisecond, func(e Event) { got = append(got, e) })
	var kinds []string
	for _, e := range got {
		switch e.Kind {
		case EventPreedit:
			kinds = append(kinds, fmt.Sprintf("preedit %q %d", e.Text, e.CaretPos))
		case EventText:
			if e.Text != "a" { // the fake seat's own key press
				kinds = append(kinds, "text "+e.Text)
			}
		}
	}
	want := []string{"preedit \"ab\" 1", "preedit \"\" 0", "text X"}
	if fmt.Sprint(kinds) != fmt.Sprint(want) {
		t.Errorf("events = %q, want %q", kinds, want)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reqs) == 0 || f.reqs[0] != "ti 1" {
		t.Errorf("requests = %q", f.reqs)
	}
}

func TestWlScrollLock(t *testing.T) {
	mod := func(s string) uint32 { return xkbScrollMask(s) }
	if got := mod(`xkb_keycodes { <SCLK> = 78; }; xkb_symbols { modifier_map Mod5 { <SCLK> }; };`); got != 1<<7 {
		t.Errorf("Mod5: %#x", got)
	}
	if got := mod(`xkb_keycodes { <FK14> = 78; alias <SCLK> = <FK14>; }; xkb_symbols { modifier_map Mod2 { Num_Lock }; modifier_map Mod4 { <SCLK> }; };`); got != 1<<6 {
		t.Errorf("alias, Mod4: %#x", got)
	}
	if got := mod(`xkb_symbols { modifier_map Mod3 { Scroll_Lock }; };`); got != 1<<5 {
		t.Errorf("Scroll_Lock keysym: %#x", got)
	}
	if got := mod(""); got != 1<<5 {
		t.Errorf("default: %#x", got)
	}
	b := &waylandBackend{scrollMask: 1 << 5, mods: 1 << 5}
	b.key(70+0, true, false)
	if len(b.out) != 1 || !b.out[0].Scroll {
		t.Errorf("event %+v", b.out)
	}
}

func TestWaylandCaptureMouse(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40, "zwp_relative_pointer_manager_v1", "zwp_pointer_constraints_v1")
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	if err := b.open(windowOpts{title: "fake", size: Size{200, 100}, minSize: Size{50, 50}}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		b.close()
		<-f.done
	}()
	if !b.canCapture() {
		t.Fatal("cannot capture")
	}
	b.show()
	b.wait(time.Second, func(Event) {})
	b.captureMouse(true)
	var got []Event
	for range 20 {
		b.wait(100*time.Millisecond, func(e Event) { got = append(got, e) })
		if len(got) > 0 {
			break
		}
	}
	var moved bool
	for _, e := range got {
		if e.Kind == EventMouseMove && e.DX == 8 && e.DY == -4 && e.X == 80 && e.Y == 40 { // scale 2
			moved = true
		}
	}
	if !moved {
		t.Errorf("no relative move in %+v", got)
	}
	b.captureMouse(false)
	b.conn.flush()
	time.Sleep(100 * time.Millisecond)
	f.mu.Lock()
	reqs := append([]string(nil), f.reqs...)
	f.mu.Unlock()
	if len(reqs) != 2 || reqs[0] != "lock_pointer" || reqs[1] != "unlock" {
		t.Errorf("requests = %q", reqs)
	}
}

// Band presents convert only the changed rows, yet every frame the
// compositor sees must be complete, across the rotating buffers.
func TestWaylandBands(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40)
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	if err := b.open(windowOpts{title: "fake", size: Size{200, 100}, minSize: Size{50, 50}}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		b.close()
		<-f.done
	}()
	b.show()
	b.wait(time.Second, func(Event) {})
	const w, h = 160, 80
	frame := make([]byte, w*h*4)
	for i := 0; i < len(frame); i += 4 {
		copy(frame[i:], []byte{1, 2, 3, 255})
	}
	want := func() []byte {
		o := make([]byte, len(frame))
		for i := 0; i < len(o); i += 4 {
			o[i], o[i+1], o[i+2], o[i+3] = frame[i+2], frame[i+1], frame[i], frame[i+3]
		}
		return o
	}
	b.presentRGBA(frame, w, h, w*4)
	<-f.frames
	for n, y := range []int{5, 40, 70, 5, 6, 41, 0, 79} {
		for x := 0; x < w*4; x += 4 {
			frame[y*w*4+x] = byte(10 + n)
		}
		b.presentBand(frame, w, h, w*4, y, y+1)
		select {
		case px := <-f.frames:
			if !bytes.Equal(px, want()) {
				t.Fatalf("frame %d (row %d) differs from the source", n, y)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("frame %d never arrived", n)
		}
	}
}

func TestWaylandDragOut(t *testing.T) {
	testWaylandDragOut(t, nil)
}

func TestWaylandDragOutIcon(t *testing.T) {
	testWaylandDragOut(t, image.NewRGBA(image.Rect(0, 0, 20, 10)))
}

func testWaylandDragOut(t *testing.T, img image.Image) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40, "wl_data_device_manager")
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	if err := b.open(windowOpts{title: "fake", size: Size{200, 100}, minSize: Size{50, 50}}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		b.close()
		<-f.done
	}()
	b.wait(100*time.Millisecond, func(Event) {})
	if !b.dragOut(DragData{Files: []string{"/tmp/a b.txt"}, Image: img}) {
		t.Fatal("dragOut refused")
	}
	for end := time.Now().Add(3 * time.Second); b.dragSrc != 0 && time.Now().Before(end); {
		b.wait(50*time.Millisecond, func(Event) {})
	}
	time.Sleep(50 * time.Millisecond)
	f.mu.Lock()
	var got []string
	for _, r := range f.reqs {
		if strings.HasPrefix(r, "source ") || strings.HasPrefix(r, "start_drag") || strings.HasPrefix(r, "data ") {
			got = append(got, r)
		}
	}
	f.mu.Unlock()
	want := []string{"source offer text/uri-list", "source actions 1", fmt.Sprintf("start_drag serial=%d icon=%v", b.btnSer, img != nil),
		"data file:///tmp/a%20b.txt", "source destroy"}
	if !slices.Equal(got, want) && !slices.Equal(got, append(want[:3:3], want[4], want[3])) {
		t.Errorf("requests = %q, want %q", got, want)
	}
	if b.dragSrc != 0 {
		t.Error("drag source kept after dnd_finished")
	}
}

func TestWaylandRaise(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40, "xdg_activation_v1")
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	if err := b.open(windowOpts{title: "r", size: Size{200, 100}, minSize: Size{50, 50}}); err != nil {
		t.Fatal(err)
	}
	b.serial = 7
	b.raise()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		b.wait(20*time.Millisecond, func(Event) {})
		f.mu.Lock()
		got := strings.Join(f.reqs, "|")
		f.mu.Unlock()
		if got == "token serial 7|activate tok-1" {
			b.close()
			<-f.done
			return
		}
	}
	f.mu.Lock()
	t.Errorf("requests = %q, want one token for serial 7, then activate", f.reqs)
	f.mu.Unlock()
	b.close()
}

func TestWaylandIcon(t *testing.T) {
	sv, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := startFakeCompositor(t, sv[1], 80, 40, "xdg_activation_v1", "xdg_toplevel_icon_manager_v1")
	b := &waylandBackend{dial: func() (*wlConn, error) { return newWlConn(sv[0]), nil }}
	icon := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	for i := range icon.Pix {
		icon.Pix[i] = 255
	}
	if err := b.open(windowOpts{title: "i", size: Size{200, 100}, minSize: Size{50, 50}, icon: icon}); err != nil {
		t.Fatal(err)
	}
	if len(b.iconSizes) != 1 || b.iconSizes[0] != 48 {
		t.Errorf("icon sizes = %v, want [48]", b.iconSizes)
	}
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		b.wait(20*time.Millisecond, func(Event) {})
		f.mu.Lock()
		got := strings.Join(f.reqs, "|")
		f.mu.Unlock()
		if got == "icon buffer scale 1|set_icon" {
			b.close()
			<-f.done
			return
		}
	}
	f.mu.Lock()
	t.Errorf("requests = %q, want one 48px buffer, then set_icon", f.reqs)
	f.mu.Unlock()
	b.close()
}

func TestFillIcon(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []byte{255, 0, 0, 255})
	}
	dst := make([]byte, 8*8*4)
	fillIcon(dst, 8, img)
	if dst[3] != 0 { // top row is letterbox
		t.Errorf("corner alpha = %d, want 0", dst[3])
	}
	mid := (4*8 + 4) * 4
	if dst[mid+2] != 255 || dst[mid+3] != 255 {
		t.Errorf("centre = %v, want opaque red (BGRA)", dst[mid:mid+4])
	}
}
