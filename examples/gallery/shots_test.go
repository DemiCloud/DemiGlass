package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DemiCloud/DemiGlass/ui"
)

// TestShots writes README screenshots of the demo into $SHOTS_DIR.
// It does nothing when the variable is unset.
func TestShots(t *testing.T) {
	dir := os.Getenv("SHOTS_DIR")
	if dir == "" {
		t.Skip("SHOTS_DIR not set")
	}
	for _, mode := range []string{"dark", "light"} {
		s := &gallery{}
		sim := ui.NewSim(ui.Config{Root: lazy{s}}, 640, 400)
		s.app = sim.App()
		if mode == "light" {
			s.app.SetTheme(ui.LightTheme())
		}
		shot := func(name string) {
			sim.Frame()
			if err := sim.PNG(filepath.Join(dir, name+"-"+mode+".png")); err != nil {
				t.Fatal(err)
			}
		}
		s.page = 0
		shot("default")
		s.page = 1
		shot("table")
		s.page = 2
		for i, n := range []string{"overview", "details", "split", "controls"} {
			s.tabs.Selected = i
			shot(n)
		}
	}
}

// lazy skips drawing until the gallery has its app (NewSim draws once first).
type lazy struct{ s *gallery }

func (l lazy) Draw(c *ui.Canvas, r ui.Rect) {
	if l.s.app != nil {
		l.s.Draw(c, r)
	}
}

func (l lazy) Event(e ui.Event) bool { return l.s.app != nil && l.s.Event(e) }
