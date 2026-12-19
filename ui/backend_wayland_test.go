//go:build linux

package ui

import (
	"bytes"
	"image/color"
	"os"
	"runtime"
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
	defer unix.Close(p[0])
	var got string
	b.objs[5] = func(op uint16, d *wlDecoder) {
		got = d.str()
		fd := d.fd()
		unix.Write(fd, []byte("ok"))
		unix.Close(fd)
	}
	a.send(5, 1, "name", wlFD(p[1]))
	unix.Close(p[1])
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
}

func startFakeCompositor(t *testing.T, fd int, w, h int32) *fakeCompositor {
	f := &fakeCompositor{c: newWlConn(fd), frames: make(chan []byte, 8), conf: [2]int32{w, h},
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
		}{{"wl_compositor", 4}, {"wl_shm", 1}, {"xdg_wm_base", 2}, {"wl_seat", 5}, {"wl_output", 3}} {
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

func (f *fakeCompositor) shm(op uint16, d *wlDecoder) {
	pid, fd, size := d.newObject(), d.fd(), d.u32()
	data, err := unix.Mmap(fd, 0, int(size), unix.PROT_READ, unix.MAP_SHARED)
	unix.Close(fd)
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
	b.setTitle("renamed")
	b.maximize()
	b.restore()
	b.minimize()
	b.wait(50*time.Millisecond, func(Event) {})
	f.mu.Lock()
	titles := f.titles
	f.mu.Unlock()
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
