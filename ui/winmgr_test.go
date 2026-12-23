package ui

import (
	"fmt"
	"testing"
)

// fakeWin is a driver that records what the window manager asks of it.
type fakeWin struct {
	driver
	ww, wh, pw, ph int32
	dpi            float64
	log            []string
	cur            Cursor
	max            bool
	pos            Point
	hasPos         bool
}

func (f *fakeWin) position() (Point, bool) { return f.pos, f.hasPos }

func (f *fakeWin) size() (int32, int32, int32, int32, float64) {
	return f.ww, f.wh, f.pw, f.ph, f.dpi
}
func (f *fakeWin) wake()                   { f.log = append(f.log, "wake") }
func (f *fakeWin) show()                   { f.log = append(f.log, "show") }
func (f *fakeWin) raise()                  { f.log = append(f.log, "raise") }
func (f *fakeWin) maximize()               { f.max = true }
func (f *fakeWin) maximized() bool         { return f.max }
func (f *fakeWin) setCursor(c Cursor)      { f.cur = c; f.log = append(f.log, "cursor") }
func (f *fakeWin) setCursorVisible(v bool) { f.log = append(f.log, fmt.Sprint("visible:", v)) }
func (f *fakeWin) setTitle(s string)       { f.log = append(f.log, "title:"+s) }

func newTestWin(f *fakeWin) (*windowManager, *[]func(), *int) {
	var posted []func()
	rescales := 0
	m := &windowManager{
		drv: f, ratio: 1,
		post:     func(fn func()) { posted = append(posted, fn) },
		onUI:     func() bool { return true },
		rescaled: func() { rescales++ },
	}
	return m, &posted, &rescales
}

func TestWindowManagerMeasure(t *testing.T) {
	f := &fakeWin{ww: 400, wh: 300, pw: 800, ph: 600, dpi: 1.5}
	m, _, rescales := newTestWin(f)
	m.extra = 2
	m.measure()
	if m.w != 800 || m.h != 600 || m.ratio != 2 || m.scale != 6 {
		t.Fatalf("size %dx%d ratio %v scale %v", m.w, m.h, m.ratio, m.scale)
	}
	m.measure()
	if *rescales != 1 {
		t.Fatal("an unchanged scale must not clear caches:", *rescales)
	}
	f.dpi = 2
	m.measure()
	if *rescales != 2 || m.scale != 8 {
		t.Fatal("a new scale must report:", *rescales, m.scale)
	}
}

func TestWindowManagerNoDriver(t *testing.T) {
	m, _, _ := newTestWin(nil)
	m.drv = nil
	m.wake()
	m.show()
	m.raise()
	m.applyCursor()
	if m.maximized() || m.handle() != 0 {
		t.Fatal("no window reports nothing")
	}
	if _, ok := m.position(); ok {
		t.Fatal("no window has no position")
	}
}

func TestWindowManagerCursorAppliedOnce(t *testing.T) {
	f := &fakeWin{}
	m, _, _ := newTestWin(f)
	m.cursor = CursorHand
	m.applyCursor()
	m.applyCursor()
	if f.cur != CursorHand || len(f.log) != 1 {
		t.Fatal("cursor sent once:", f.log)
	}
	m.beginFrame()
	if m.cursor != CursorArrow {
		t.Fatal("a frame starts with the arrow")
	}
	m.applyCursor()
	if f.cur != CursorArrow {
		t.Fatal("arrow restored")
	}
}

func TestWindowManagerCommandPostsOffUI(t *testing.T) {
	f := &fakeWin{}
	m, posted, _ := newTestWin(f)
	onUI := false
	m.onUI = func() bool { return onUI }
	m.command(driver.maximize)
	if f.max || len(*posted) != 1 {
		t.Fatal("off the UI goroutine the command is posted")
	}
	onUI = true
	(*posted)[0]()
	if !f.max || !m.maximized() {
		t.Fatal("posted command runs on the UI goroutine")
	}
	m.show()
	if got := f.log; len(got) != 2 || got[0] != "show" || got[1] != "raise" {
		t.Fatal("show raises too:", got)
	}
}

func TestWindowManagerPositionFromDriver(t *testing.T) {
	f := &fakeWin{pos: Point{30, 40}, hasPos: true}
	m, _, _ := newTestWin(f)
	if p, ok := m.position(); !ok || p != (Point{30, 40}) {
		t.Fatalf("position %v %v", p, ok)
	}
	f.hasPos = false // minimized
	if _, ok := m.position(); ok {
		t.Fatal("a minimized window has no position")
	}
}
