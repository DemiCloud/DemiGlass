//go:build linux

package ui

import (
	"image"
	"image/color"
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"
)

func TestXftDPIOf(t *testing.T) {
	for _, c := range []struct {
		db   string
		want float64
	}{
		{"", 96},
		{"Xft.antialias:\t1\nXft.dpi:\t144\nXft.hinting: 1", 144},
		{"Xft.dpi: 120.5", 120.5},
		{"Xft.dpi: 5", 96},
		{"Xft.dpi: junk", 96},
	} {
		if got := xftDPIOf(c.db); got != c.want {
			t.Errorf("xftDPIOf(%q) = %v, want %v", c.db, got, c.want)
		}
	}
}

// TestX11LiveDPI changes Xft.dpi on the root window, as xrdb does, and expects
// a resize event and the new scale. The window stays hidden; the property is
// put back afterwards.
func TestX11LiveDPI(t *testing.T) {
	if os.Getenv("DEMIGLASS_TEST_WINDOWS") == "" {
		t.Skip("set DEMIGLASS_TEST_WINDOWS=1 to open a real window")
	}
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	x := &x11Backend{}
	b := newSoftBackend(x)
	if err := b.open(windowOpts{title: "dpi", size: Size{200, 100}, minSize: Size{100, 50}}); err != nil {
		t.Skipf("cannot open an X window: %v", err)
	}
	defer b.close()
	set := func(v []byte) {
		xproto.ChangeProperty(x.c, xproto.PropModeReplace, x.root, x.a.resourceManager, xproto.AtomString, 8, uint32(len(v)), v)
		x.c.Sync()
	}
	old, _ := xproto.GetProperty(x.c, false, x.root, x.a.resourceManager, xproto.AtomString, 0, 1<<14).Reply()
	var orig []byte
	if old != nil {
		orig = old.Value
	}
	defer set(orig)
	want := 96.0
	if x.dpiScale*96 == want {
		want = 192
	}
	set([]byte("Xft.dpi:\t" + strconv.Itoa(int(want)) + "\n"))
	resized := false
	for i := 0; i < 5 && !resized; i++ {
		b.wait(time.Second, func(e Event) { resized = resized || e.Kind == eventResize })
	}
	if _, _, _, _, dpi := b.size(); !resized || dpi != want/96 {
		t.Fatalf("resized %v, scale %v, want %v", resized, dpi, want/96)
	}
}

func TestX11Present(t *testing.T) {
	if os.Getenv("DEMIGLASS_TEST_WINDOWS") == "" { // it shows a real window and takes focus
		t.Skip("set DEMIGLASS_TEST_WINDOWS=1 to open a real window")
	}
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X display")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	xb := &x11Backend{}
	b := newSoftBackend(xb)
	if err := b.open(windowOpts{title: "test \u00e9", size: Size{200, 100}, minSize: Size{100, 50}}); err != nil {
		t.Skipf("cannot open an X window: %v", err)
	}
	defer b.close()
	ww, wh, pw, ph, dpi := b.size()
	if ww <= 0 || wh <= 0 || pw != ww || ph != wh || dpi < 0.5 {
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
		t.Fatal("no events after wake")
	}
	b.setClipboard("h\u00e9llo \U0001D11E\nx")
	if s := b.clipboard(); s != "h\u00e9llo \U0001D11E\nx" {
		t.Errorf("clipboard = %q", s)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.SetNRGBA(2, 1, color.NRGBA{9, 8, 7, 255})
	xb.setClipboardImage(img)
	if got := xb.clipboardImage(); got == nil || got.Bounds() != img.Bounds() || b.clipboard() != "" {
		t.Errorf("image clipboard = %v", got)
	}
	b.setTitle("other")
	b.minimize()
	b.raise()
	b.maximize()
	b.restore()
	b.wait(50*time.Millisecond, func(Event) {})
	if b.windowHandle() == 0 {
		t.Error("no window handle")
	}
}

func TestX11Keys(t *testing.T) {
	for sc, want := range map[int]uint8{16: 20, 28: 40, 96: 88, 103: 82, 111: 76, 1: 41, 59: 58, 68: 67} {
		if evdevToHID[sc] != want {
			t.Errorf("evdev %d = %d, want %d", sc, evdevToHID[sc], want)
		}
	}
	a := []uint32{'a', 'A'}
	for _, c := range []struct {
		syms  []uint32
		state uint16
		want  rune
	}{
		{a, 0, 'a'}, {a, xShift, 'A'}, {a, xLock, 'A'}, {a, xShift | xLock, 'a'},
		{[]uint32{0xFF95, 0xFFB7}, 0, 0}, // KP_Home without NumLock: no text
		{[]uint32{0xFF95, 0xFFB7}, xMod2, '7'},
		{[]uint32{0x6c1, 0x6e1}, 0, 'а'}, {[]uint32{0x6c1, 0x6e1}, xShift, 'А'},
		{[]uint32{'1', '!', '1', '!', 0xb9, 0xa1}, xMod5, '\u00b9'},
		{[]uint32{0x1000416, 0x1000416}, 0, '\u0416'},
		{[]uint32{0xFF0D}, 0, 0},
	} {
		if got := keyRune(c.syms, c.state); got != c.want {
			t.Errorf("keyRune(%#x, %#x) = %q, want %q", c.syms, c.state, got, c.want)
		}
	}
}
