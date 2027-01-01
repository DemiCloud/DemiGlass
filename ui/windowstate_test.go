package ui

import (
	"encoding/json"
	"testing"
)

func stateApp(f *fakeWin, s *WindowState) *App {
	m, _, _ := newTestWin(f)
	m.w, m.h, m.scale = 640, 480, 1
	return &App{cfg: Config{State: s}, win: *m}
}

func TestWindowStateApplied(t *testing.T) {
	cfg := Config{State: &WindowState{Width: 700, Height: 500, Pos: &Point{10, 20}, Maximized: true, Session: "s1"}}
	cfg.applyState()
	if cfg.Size != (Size{700, 500}) || *cfg.Pos != (Point{10, 20}) || !cfg.Maximized || cfg.SessionID != "s1" {
		t.Fatalf("%+v", cfg)
	}
	var got string
	cfg = Config{State: &WindowState{}, OnSession: func(id string) { got = id }}
	cfg.applyState()
	cfg.OnSession("s2")
	if got != "s2" || cfg.State.Session != "s2" {
		t.Fatalf("session %q %q", got, cfg.State.Session)
	}
}

func TestWindowStateKeepsRestoredSize(t *testing.T) {
	f := &fakeWin{ww: 640, wh: 480, hasPos: true, pos: Point{5, 6}}
	s := &WindowState{}
	a := stateApp(f, s)
	a.syncState()
	if s.Width != 640 || s.Height != 480 || s.Pos == nil || *s.Pos != (Point{5, 6}) || s.Maximized {
		t.Fatalf("%+v", s)
	}
	f.max, f.pos = true, Point{-8, -8}
	a.win.w, a.win.h = 1920, 1080
	a.syncState()
	if !s.Maximized || s.Width != 640 || s.Height != 480 || *s.Pos != (Point{5, 6}) {
		t.Fatalf("maximizing overwrote the normal geometry: %+v", s)
	}
	f.max = false
	a.win.w, a.win.h = 800, 600
	a.syncState()
	if s.Maximized || s.Width != 800 {
		t.Fatalf("%+v", s)
	}
}

func TestWindowStateJSON(t *testing.T) {
	type prefs struct {
		WindowState
		Theme string `json:"theme"`
	}
	in := prefs{WindowState{Width: 700, Height: 500, Pos: &Point{1, 2}, Maximized: true}, "dark"}
	b, _ := json.Marshal(in)
	var flat map[string]any
	must(t, json.Unmarshal(b, &flat))
	if flat["width"] != 700.0 || flat["maximized"] != true || flat["theme"] != "dark" {
		t.Fatalf("not flat: %s", b)
	}
	var out prefs
	if err := json.Unmarshal(b, &out); err != nil || out.Width != 700 || *out.Pos != (Point{1, 2}) || out.Theme != "dark" {
		t.Fatalf("%v %+v", err, out)
	}
}
