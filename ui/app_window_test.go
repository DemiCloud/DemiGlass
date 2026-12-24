package ui

import (
	"image"
	"slices"
	"testing"
	"time"
)

// winDrv is a fake window driver with the optional window methods.
type winDrv struct {
	fakeWin
	restored, minimized, fs, centered bool
	icon                              image.Image
	handle                            uintptr
}

func (d *winDrv) wake()                 {}
func (d *winDrv) restore()              { d.restored, d.max = true, false }
func (d *winDrv) minimize()             { d.minimized = true }
func (d *winDrv) windowHandle() uintptr { return d.handle }
func (d *winDrv) setFullscreen(on bool) { d.fs = on }
func (d *winDrv) fullscreen() bool      { return d.fs }
func (d *winDrv) center()               { d.centered = true }
func (d *winDrv) setIcon(i image.Image) { d.icon = i }

// capDrv also captures the mouse and knows the work area.
type capDrv struct {
	winDrv
	captured bool
}

func (d *capDrv) captureMouse(on bool)   { d.captured = on }
func (d *capDrv) workArea() (Rect, bool) { return Rect{0, 0, 1920, 1040}, true }

// winSim is a Sim whose window is d, sized like the Sim.
func winSim(d driver, w, h int) *Sim {
	s := NewSim(Config{Title: "t"}, w, h)
	s.App().win.drv = d
	return s
}

func newWinDrv() *winDrv {
	return &winDrv{fakeWin: fakeWin{ww: 400, wh: 300, pw: 400, ph: 300, dpi: 1}}
}

func TestAppWindowCommands(t *testing.T) {
	d := newWinDrv()
	s := winSim(d, 400, 300)
	a := s.App()
	a.Maximize()
	if !a.Maximized() || !d.max {
		t.Fatal("Maximize")
	}
	a.Restore()
	if !d.restored || a.Maximized() {
		t.Fatal("Restore")
	}
	a.Minimize()
	if !d.minimized {
		t.Fatal("Minimize")
	}
	a.SetTitle("New")
	if a.cfg.Title != "New" || !slices.Contains(d.log, "title:New") {
		t.Fatalf("SetTitle: %q %v", a.cfg.Title, d.log)
	}
	a.SetFullscreen(true)
	if !d.fs || !a.Fullscreen() {
		t.Fatal("SetFullscreen")
	}
	a.SetFullscreen(false)
	if a.Fullscreen() {
		t.Fatal("leaving full screen")
	}
	a.Center()
	if !d.centered {
		t.Fatal("Center")
	}
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	a.SetIcon(img)
	if d.icon != img || a.cfg.Icon != img {
		t.Fatal("SetIcon")
	}
	d.icon = nil
	a.SetIcon(nil) // clearing is kept in the config; the driver is not handed nil
	if d.icon != nil || a.cfg.Icon != nil {
		t.Fatal("SetIcon(nil)")
	}
	d.handle = 0xBEEF
	if a.WindowHandle() != 0xBEEF {
		t.Fatal("WindowHandle")
	}
	d.hasPos, d.pos = true, Point{7, 9}
	if p, ok := a.Position(); !ok || p != (Point{7, 9}) {
		t.Fatalf("Position %v %v", p, ok)
	}
}

func TestAppWindowWithoutDriver(t *testing.T) { // a bare Sim: every call is a safe no-op
	a := NewSim(Config{Borderless: true}, 200, 100).App()
	a.Maximize()
	a.Restore()
	a.Minimize()
	a.SetFullscreen(true)
	a.Center()
	a.CaptureMouse(true)
	a.SetTitle("x")
	a.SetIcon(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	if a.Maximized() || a.Fullscreen() || a.CanCapture() || a.WindowHandle() != 0 {
		t.Fatal("a Sim has no window state")
	}
	if _, ok := a.Position(); ok {
		t.Fatal("Position")
	}
	if _, ok := a.WorkArea(); ok {
		t.Fatal("WorkArea")
	}
	if !a.Borderless() || a.Scale() != 1 {
		t.Fatalf("Borderless %v Scale %v", a.Borderless(), a.Scale())
	}
}

func TestAppWindowOptionalCapabilities(t *testing.T) {
	plain := winSim(newWinDrv(), 400, 300).App()
	if plain.CanCapture() {
		t.Fatal("CanCapture without captureMouse")
	}
	if _, ok := plain.WorkArea(); ok {
		t.Fatal("WorkArea without workArea")
	}
	plain.CaptureMouse(true) // ignored
	plain.SetFullscreen(true)

	d := &capDrv{winDrv: *newWinDrv()}
	a := winSim(d, 400, 300).App()
	if !a.CanCapture() {
		t.Fatal("CanCapture")
	}
	a.CaptureMouse(true)
	if !d.captured {
		t.Fatal("CaptureMouse")
	}
	if r, ok := a.WorkArea(); !ok || r.W != 1920 {
		t.Fatalf("WorkArea %v %v", r, ok)
	}
}

func TestAppShowRaiseNeedFrame(t *testing.T) {
	d := newWinDrv()
	s := winSim(d, 400, 300)
	s.App().Show()
	s.App().Raise()
	if slices.Contains(d.log, "show") {
		t.Fatal("Show runs on the UI goroutine, not at the call")
	}
	s.Frame()
	if !slices.Contains(d.log, "show") || !slices.Contains(d.log, "raise") {
		t.Fatalf("log %v", d.log)
	}
}

func TestAppSetCursorVisibleReachesDriver(t *testing.T) {
	d := newWinDrv()
	a := winSim(d, 400, 300).App()
	a.SetCursorVisible(false)
	if !slices.Contains(d.log, "visible:false") {
		t.Fatalf("log %v", d.log)
	}
}

func TestAppQuitClosesSim(t *testing.T) {
	closed := 0
	s := NewSim(Config{OnClose: func() { closed++ }}, 200, 100)
	s.App().Quit()
	if s.Closed() {
		t.Fatal("Quit is posted: nothing before the next frame")
	}
	s.Frame()
	if !s.Closed() || closed != 1 {
		t.Fatalf("closed %v, OnClose %d", s.Closed(), closed)
	}
	ran := false
	s.App().Post(func() { ran = true })
	s.Frame()
	if ran {
		t.Fatal("Post after close must be dropped")
	}
}

func TestAppInvalidateAndPost(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	n := 0
	s.App().Post(func() { n++ })
	s.App().Invalidate()
	s.Frame()
	if n != 1 {
		t.Fatalf("n = %d", n)
	}
}

func TestAppEvery(t *testing.T) {
	s := NewSim(Config{}, 200, 100)
	n := 0
	stop := s.App().Every(time.Millisecond, func() { n++ })
	for i := 0; n == 0 && i < 2000; i++ {
		s.Frame()
		time.Sleep(time.Millisecond)
	}
	stop()
	stop() // a second stop is harmless
	if n == 0 {
		t.Fatal("Every never ran")
	}
}

func TestAppEdgeHit(t *testing.T) {
	a := NewSim(Config{Borderless: true}, 400, 300).App()
	for _, c := range []struct {
		x, y int32
		want HitRegion
	}{
		{0, 0, HitResizeTopLeft}, {10, 2, HitResizeTopLeft}, {2, 10, HitResizeTopLeft},
		{399, 0, HitResizeTopRight}, {0, 299, HitResizeBottomLeft}, {399, 299, HitResizeBottomRight},
		{200, 0, HitResizeTop}, {200, 299, HitResizeBottom}, {0, 150, HitResizeLeft}, {399, 150, HitResizeRight},
		{200, 150, HitNormal}, {5, 150, HitNormal},
	} {
		if got := a.edgeHit(c.x, c.y); got != c.want {
			t.Errorf("edgeHit(%d,%d) = %d, want %d", c.x, c.y, got, c.want)
		}
	}
}

// memClipDrv keeps the clipboard in memory.
type memClipDrv struct {
	driver
	text string
}

func (d *memClipDrv) clipboard() string     { return d.text }
func (d *memClipDrv) setClipboard(s string) { d.text = s }

func TestAppClipboard(t *testing.T) {
	old := sys
	t.Cleanup(func() { sys = old })
	sys = &memClipDrv{}
	a := NewSim(Config{}, 100, 100).App()
	a.SetClipboard("hello")
	if a.Clipboard() != "hello" {
		t.Fatalf("clipboard %q", a.Clipboard())
	}
	a.SetClipboard("") // empty text leaves the clipboard alone
	if a.Clipboard() != "hello" {
		t.Fatalf("clipboard %q after empty set", a.Clipboard())
	}
}

func TestAppThemeAndFollowing(t *testing.T) {
	a := NewSim(Config{}, 100, 100).App()
	light, dark := LightTheme(), DarkTheme()
	a.FollowSystem(dark, light)
	if !a.Following() {
		t.Fatal("FollowSystem")
	}
	a.SetTheme(dark)
	if a.Following() || !a.Dark() {
		t.Fatal("SetTheme stops following and a dark theme is Dark")
	}
	a.SetTheme(light)
	if a.Dark() || a.HighContrast() {
		t.Fatal("light theme")
	}
}
