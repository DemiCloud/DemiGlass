//go:build windows

package ui

import (
	"image"
	"image/color"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestWin32Present(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	b := newSoftBackend(&win32Backend{})
	if err := b.open(windowOpts{title: "test", size: Size{200, 100}, minSize: Size{100, 50}}); err != nil {
		t.Fatal(err)
	}
	defer b.close()
	ww, wh, pw, ph, dpi := b.size()
	if ww <= 0 || wh <= 0 || pw != ww || ph != wh || dpi < 1 {
		t.Fatalf("size = %d %d %d %d %v", ww, wh, pw, ph, dpi)
	}
	b.clear(color.NRGBA{255, 0, 0, 255})
	b.present() // hidden: must not fail
	b.show()
	b.present()
	b.wake()
	var got []Event
	b.wait(time.Second, func(e Event) { got = append(got, e) })
	if len(got) == 0 {
		t.Fatal("no events after wake and show")
	}
	b.setClipboard("héllo 𝄞\nx")
	if s := b.clipboard(); s != "héllo 𝄞\nx" {
		t.Logf("clipboard unavailable or differs: %q", s)
	}
	b.minimize()
	b.raise()
	b.maximize()
	if !b.maximized() {
		t.Error("not maximized")
	}
	b.restore()
}

// WM_DPICHANGED moves the window to the suggested rectangle and asks for a
// new frame.
func TestWin32DPIChanged(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &win32Backend{}
	b := newSoftBackend(d)
	if err := b.open(windowOpts{title: "dpi", size: Size{200, 100}, minSize: Size{100, 50}}); err != nil {
		t.Fatal(err)
	}
	defer b.close()
	b.wait(50*time.Millisecond, func(Event) {})
	w0 := d.cw
	r := [4]int32{50, 50, 850, 650} // 800x600, far larger than the window
	call(pSendMessage, d.hwnd.Load(), wmDpiChanged, 0, uintptr(unsafe.Pointer(&r)))
	resized := false
	b.wait(50*time.Millisecond, func(e Event) { resized = resized || e.Kind == eventResize })
	if !resized {
		t.Error("no resize event")
	}
	if d.cw <= w0 {
		t.Errorf("client width %d, was %d: window not moved to the suggested rect", d.cw, w0)
	}
}

// A double-click on a borderless window's caption maximizes, and restores.
func TestWin32BorderlessCaption(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &win32Backend{}
	b := newSoftBackend(d)
	hit := func(x, y int32) int { return HitDrag }
	if err := b.open(windowOpts{title: "caption", size: Size{300, 200}, minSize: Size{100, 50}, borderless: true, hitTest: hit}); err != nil {
		t.Fatal(err)
	}
	defer b.close()
	b.show()
	b.wait(100*time.Millisecond, func(Event) {})
	if d.cw == 0 || d.ch == 0 {
		t.Fatalf("client %dx%d", d.cw, d.ch)
	}
	h := d.hwnd.Load()
	call(pSendMessage, h, 0x00A3, htCaption, 0) // WM_NCLBUTTONDBLCLK
	if !b.maximized() {
		t.Fatal("double-click did not maximize")
	}
	call(pSendMessage, h, 0x00A3, htCaption, 0)
	if b.maximized() {
		t.Fatal("second double-click did not restore")
	}
}

func TestScanToHID(t *testing.T) {
	for sc, want := range map[uint16]uint8{0x10: 20, 0x1C: 40, 0x11C: 88, 0x148: 82, 0x153: 76, 0x01: 41, 0x3B: 58, 0x44: 67} {
		if scanToHID[sc] != want {
			t.Errorf("scan %#x = %d, want %d", sc, scanToHID[sc], want)
		}
	}
}

func BenchmarkWin32Present1080p(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &win32Backend{}
	if err := d.open(windowOpts{title: "bench", size: Size{1920, 1080}, minSize: Size{100, 50}}); err != nil {
		b.Fatal(err)
	}
	defer d.close()
	buf := make([]byte, 1920*1080*4)
	b.SetBytes(int64(len(buf)))
	for i := 0; i < b.N; i++ {
		d.presentRGBA(buf, 1920, 1080, 1920*4)
	}
}

// A tray icon is added, updated and removed; the menu is not shown here.
func TestWin32Tray(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := newSoftBackend(&win32Backend{})
	if err := d.open(windowOpts{title: "tray", size: Size{200, 100}, minSize: Size{100, 50}}); err != nil {
		t.Fatal(err)
	}
	defer d.close()
	td, ok := trayOf(d)
	if !ok {
		t.Fatal("no tray support")
	}
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	if !td.setTray(&Tray{Icon: img, Tooltip: "tip"}, func(f func()) { f() }) {
		t.Skip("no notification area here")
	}
	if !td.setTray(&Tray{Icon: img, Tooltip: "again"}, nil) {
		t.Error("update failed")
	}
	td.hide()
	d.show()
	if td.setTray(nil, nil) {
		t.Error("still shown after removal")
	}
}

func TestWin32ScreenRects(t *testing.T) {
	rs := screenRects()
	if len(rs) == 0 {
		t.Fatal("no monitors")
	}
	for _, r := range rs {
		if r.W <= 0 || r.H <= 0 {
			t.Fatalf("empty monitor %v", r)
		}
	}
	if !reachable(Point{rs[0].X + 10, rs[0].Y + 10}, 640, rs) {
		t.Fatal("a window on the first monitor is unreachable")
	}
}

// A captured mouse stays confined: the clip is put back after another program
// clears it and follows the window when it is resized.
func TestWin32CaptureClip(t *testing.T) {
	if os.Getenv("DEMIGLASS_TEST_WINDOWS") == "" { // it moves the real pointer
		t.Skip("set DEMIGLASS_TEST_WINDOWS=1 to capture the real mouse")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &win32Backend{}
	b := newSoftBackend(d)
	if err := b.open(windowOpts{title: "capture", size: Size{300, 200}, minSize: Size{100, 50}}); err != nil {
		t.Fatal(err)
	}
	defer b.close()
	b.show()
	b.wait(100*time.Millisecond, func(Event) {})
	clip := func() [4]int32 {
		var r [4]int32
		call(pGetClipCursor, uintptr(unsafe.Pointer(&r)))
		return r
	}
	pump := func(dur time.Duration) { // wait returns at the first event, so keep going
		for end := time.Now().Add(dur); time.Now().Before(end); {
			b.wait(20*time.Millisecond, func(Event) {})
		}
	}
	d.captureMouse(true)
	defer d.captureMouse(false)
	want := d.captRect
	if got := clip(); got != want || want[2]-want[0] <= 0 {
		t.Fatalf("clip %v, want the client rect %v", got, want)
	}
	call(pClipCursor, 0) // another program clears it
	pump(500 * time.Millisecond)
	if got := clip(); got != want {
		t.Fatalf("clip %v not restored to %v", got, want)
	}
	h := d.hwnd.Load()
	call(pSetWindowPos, h, 0, 100, 100, 500, 400, swpNoZOrder|swpNoActivate)
	pump(200 * time.Millisecond)
	if got := clip(); got == want || got != d.captRect || got[2]-got[0] < 400 {
		t.Fatalf("clip %v did not follow the resize (was %v)", got, want)
	}
	d.captureMouse(false)
	if got := clip(); got == d.captRect {
		t.Fatalf("clip %v still set after release", got)
	}
}
