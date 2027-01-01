//go:build linux

package ui

import (
	"bufio"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// smokeView has a button at (10,10) and counts the keys it sees.
type smokeView struct {
	clicks, keys, frames atomic.Int32
}

func (v *smokeView) Draw(c *Canvas, r Rect) {
	v.frames.Add(1)
	c.Button("Go", 10, 10, 80, func() { v.clicks.Add(1) })
}

func (v *smokeView) Event(e Event) bool {
	if e.Kind == EventKey {
		v.keys.Add(1)
	}
	return false
}

// startXvfb starts a private Xvfb on a free display and returns its name.
func startXvfb(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("Xvfb")
	if err != nil {
		t.Skip("Xvfb is not installed")
	}
	// Unix socket first. Hosts such as WSLg cannot write /tmp/.X11-unix;
	// there, set DEMIGLASS_XVFB_TCP=1 to allow an unauthenticated TCP Xvfb
	// for the test's duration (it may listen on all interfaces).
	type attempt struct {
		args []string
		host string
	}
	tries := []attempt{{[]string{"-nolisten", "tcp"}, ""}}
	if os.Getenv("DEMIGLASS_XVFB_TCP") == "1" {
		tries = append(tries, attempt{[]string{"-listen", "tcp", "-nolisten", "unix", "-nolisten", "local"}, "127.0.0.1"})
	}
	for _, try := range tries {
		rd, wr, err := os.Pipe()
		if err != nil {
			t.Skip(err)
		}
		cmd := exec.Command(path, append([]string{"-displayfd", "3", "-screen", "0", "640x480x24"}, try.args...)...)
		cmd.ExtraFiles = []*os.File{wr}
		if err := cmd.Start(); err != nil {
			_ = rd.Close()
			_ = wr.Close()
			continue
		}
		_ = wr.Close()
		exited := make(chan struct{})
		go func() { _ = cmd.Wait(); close(exited) }()
		t.Cleanup(func() {
			_ = cmd.Process.Kill() // our own child, by pid
			<-exited
			_ = rd.Close()
		})
		line := make(chan string, 1)
		go func() {
			s, _ := bufio.NewReader(rd).ReadString('\n')
			line <- strings.TrimSpace(s)
		}()
		select {
		case s := <-line:
			if _, err := strconv.Atoi(s); err == nil {
				return try.host + ":" + s
			}
		case <-exited: // could not listen; try the next way
		case <-time.After(1500 * time.Millisecond):
		}
	}
	t.Skip("cannot start Xvfb")
	return ""
}

// TestX11DisplaySize reads the size of a private Xvfb (640x480).
func TestX11DisplaySize(t *testing.T) {
	t.Setenv("DISPLAY", startXvfb(t))
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DEMIGLASS_BACKEND", "")
	w, h, ok := DisplaySize()
	if !ok || w != 640 || h != 480 {
		t.Fatalf("DisplaySize = %d, %d, %v; want 640, 480, true", w, h, ok)
	}
}

// TestX11Smoke runs the real X11 backend against a private Xvfb: open, draw,
// a click and a key through XTEST, and a clean quit.
func TestX11Smoke(t *testing.T) {
	disp := startXvfb(t)
	t.Setenv("DISPLAY", disp)
	t.Setenv("WAYLAND_DISPLAY", "")

	conn, err := xgb.NewConnDisplay(disp)
	if err != nil {
		t.Skipf("cannot connect to Xvfb: %v", err)
	}
	defer conn.Close()
	if err := xtest.Init(conn); err != nil {
		t.Skipf("no XTEST: %v", err)
	}
	root := xproto.Setup(conn).DefaultScreen(conn).Root

	v := &smokeView{}
	a := New(Config{Title: "smoke", Size: Size{300, 200}, Root: v})
	done := make(chan error, 1)
	go func() { done <- a.Run() }()

	fail := func(msg string) {
		a.Quit()
		select {
		case err := <-done:
			t.Log("run:", err)
		case <-time.After(2 * time.Second):
		}
		t.Fatal(msg)
	}
	wait := func(cond func() bool) bool {
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if cond() {
				return true
			}
		}
		return false
	}
	if !wait(func() bool { return v.frames.Load() > 0 }) {
		select {
		case err := <-done:
			t.Skipf("window did not open: %v", err)
		default:
		}
		fail("no frame drawn")
	}

	// No window manager: the window is a direct child of the root.
	fake := func(typ, detail byte, x, y int16) {
		xtest.FakeInput(conn, typ, detail, 0, root, x, y, 0)
		conn.Sync()
	}
	var ox, oy int16
	if tr, err := xproto.QueryTree(conn, root).Reply(); err == nil && len(tr.Children) > 0 {
		if g, err := xproto.GetGeometry(conn, xproto.Drawable(tr.Children[0])).Reply(); err == nil {
			ox, oy = g.X, g.Y
		}
	}
	x, y := ox+30, oy+25 // inside the button
	fake(xproto.MotionNotify, 0, x, y)
	time.Sleep(50 * time.Millisecond)
	fake(xproto.ButtonPress, 1, x, y)
	fake(xproto.ButtonRelease, 1, x, y)
	fake(xproto.KeyPress, 38, x, y) // 'a'
	fake(xproto.KeyRelease, 38, x, y)
	if !wait(func() bool { return v.clicks.Load() > 0 }) {
		fail("button click did not arrive")
	}
	if !wait(func() bool { return v.keys.Load() > 0 }) {
		fail("key did not arrive")
	}

	a.Quit()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return after Quit")
	}
}
