package ui

import (
	"testing"
	"time"
)

func TestNotifyFallsBackToToast(t *testing.T) {
	s := NewSim(Config{Root: nullView{}}, 400, 300)
	if s.App().Notify(Notification{Title: "Session", Body: "expires soon"}) {
		t.Fatal("the sim has no OS notifications")
	}
	s.Frame()
	if !s.Has("Session: expires soon") {
		t.Fatal("no toast fallback")
	}
	if notifyText(Notification{Body: "b"}) != "b" || notifyText(Notification{Title: "t"}) != "t" {
		t.Fatal("notifyText with one part")
	}
}

func TestToastShowsAndExpires(t *testing.T) {
	s := NewSim(Config{Root: nullView{}}, 400, 300)
	s.App().Toast("Saved")
	s.Frame()
	tt, ok := s.Find("Saved")
	if !ok {
		t.Fatal("toast not shown")
	}
	if tt.Rect.X+tt.Rect.W > 400 || tt.Rect.Y+tt.Rect.H > 300-28 || tt.Rect.X < 200 {
		t.Fatalf("toast at %v: want bottom right, above the status area", tt.Rect)
	}
	s.Advance(2 * time.Second)
	if !s.Has("Saved") {
		t.Fatal("toast gone after 2s")
	}
	s.Advance(1100 * time.Millisecond)
	if s.Has("Saved") {
		t.Fatal("toast still shown after 3s")
	}
	if len(s.App().toasts) != 0 {
		t.Fatal("expired toast kept")
	}
}

func TestToastStacksThree(t *testing.T) {
	s := NewSim(Config{Root: nullView{}}, 400, 300)
	a := s.App()
	for _, m := range []string{"one", "two", "three", "four"} {
		a.Toast(m)
		s.Advance(100 * time.Millisecond)
	}
	if s.Has("one") || !s.Has("two") || !s.Has("three") || !s.Has("four") {
		t.Fatalf("stack: %s", s.Dump())
	}
	two, _ := s.Find("two")
	four, _ := s.Find("four")
	if four.Rect.Y <= two.Rect.Y {
		t.Fatal("newest should be at the bottom")
	}
	// they leave in order, each 3s after it came (two at 0.1s, three at 0.2s, four at 0.3s)
	s.Advance(2750 * time.Millisecond) // clock 3.15s
	if s.Has("two") || !s.Has("three") || !s.Has("four") {
		t.Fatalf("after two expired: %s", s.Dump())
	}
	s.Advance(200 * time.Millisecond) // 3.35s
	if s.Has("three") || s.Has("four") {
		t.Fatalf("after all expired: %s", s.Dump())
	}
}

func TestToastViaCanvas(t *testing.T) {
	s := NewSim(Config{Root: toastView{}}, 400, 300)
	s.Frame()
	if !s.Has("hello") {
		t.Fatal("App.Toast did not show")
	}
}

type toastView struct{}

func (toastView) Draw(c *Canvas, r Rect) {
	if len(c.a.toasts) == 0 && c.a.rd.frame < 3 {
		c.App().Toast("hello")
	}
}
func (toastView) Event(Event) bool { return false }
