// Shell shows a single-View app with its own title bar, a menu bar, a
// dialog, a timer and file drops.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/DemiCloud/DemiGlass/ui"
)

type shell struct {
	app   *ui.App
	menu  ui.MenuBar
	name  ui.Field
	log   ui.Field
	ticks int
	last  string
	grid  bool
	capX  int32 // where the caption buttons start
}

const barH = 32

func (s *shell) Draw(c *ui.Canvas, r ui.Rect) {
	t := c.Theme()
	c.Fill(r, t.Background)
	title := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: c.Px(barH)}
	c.Fill(title, t.Bar)
	c.Text("Shell", r.X+c.Px(12), r.Y+c.Px(8), 13, true, t.Text)
	s.capX = c.CaptionButtons(title)

	s.menu.Menus = []ui.Menu{
		{Label: "&File", Items: []ui.MenuItem{
			{Label: "&Open...", Shortcut: "Ctrl+O", Do: func() { c.Status("open") }},
			{Separator: true},
			{Label: "&Quit", Do: s.app.Quit},
		}},
		{Label: "&View", Items: []ui.MenuItem{
			{Label: "&Grid", Checked: s.grid, Do: func() { s.grid = !s.grid }},
			{Label: "&Theme", Sub: []ui.MenuItem{
				{Label: "&System", Radio: true, CheckedFn: s.app.Following, Do: func() { s.app.FollowSystem(ui.DarkTheme(), ui.LightTheme()) }},
				{Label: "&Dark", Radio: true, CheckedFn: func() bool { return !s.app.Following() && s.app.Dark() }, Do: func() { s.app.SetTheme(ui.DarkTheme()) }},
				{Label: "&Light", Radio: true, CheckedFn: func() bool { return !s.app.Following() && !s.app.Dark() }, Do: func() { s.app.SetTheme(ui.LightTheme()) }},
			}},
			{Label: "&More", Sub: []ui.MenuItem{{Label: "Nothing", Disabled: true}, {Label: "Hello"}}},
		}},
	}
	s.menu.Draw(c, ui.Rect{X: r.X, Y: r.Y + c.Px(barH), W: r.W, H: c.Px(28)})

	x, y := r.X+c.Px(16), r.Y+c.Px(barH+44)
	s.name.Placeholder = "Your name"
	c.Field(&s.name, x, y, c.Px(300))
	s.log.ReadOnly = true
	s.log.Text = fmt.Sprintf("ticks %d, dropped %q", s.ticks, s.last)
	c.Field(&s.log, x, y+c.Px(40), c.Px(300))
	c.Button("About", x, y+c.Px(84), ui.ButtonAccent, func() { s.about() })
	c.Button("Copy", x+c.Px(90), y+c.Px(84), 0, func() { s.app.SetClipboard(s.name.Text) })
	c.Button("Delete", x+c.Px(180), y+c.Px(84), ui.ButtonDanger, func() { c.Status("deleted nothing") })
	c.Status("ready")
}

func (s *shell) about() {
	d := &ui.Dialog{Title: "About", BodySize: ui.Size{W: 280, H: 60}}
	d.Left = []ui.DialogButton{{Label: "Help", Keep: true}}
	d.Right = []ui.DialogButton{{Label: "OK", Default: true}, {Label: "Cancel", Cancel: true}}
	d.Open(s.app)
}

func (s *shell) Event(e ui.Event) bool {
	if s.menu.Event(e) {
		return true
	}
	if e.Kind == ui.EventDropFile {
		s.last = e.Text
		return true
	}
	return false
}

func main() {
	logPath := flag.String("log", "", "append diagnostics to `file`")
	flag.Parse()
	var lw io.Writer
	if *logPath != "" {
		if f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			lw = f
		}
	}
	s := &shell{}
	s.app = ui.New(ui.Config{
		Log:        lw,
		Title:      "Shell",
		Size:       ui.Size{W: 640, H: 400},
		MinSize:    ui.Size{W: 320, H: 200},
		Root:       s,
		Borderless: true,
		Hidden:     true,
		HitTest: func(x, y int32) int {
			if y < int32(float64(barH)*s.app.Scale()) && x < s.capX {
				return ui.HitDrag
			}
			return ui.HitNormal
		},
	})
	stop := s.app.Every(time.Second, func() { s.ticks++ })
	defer stop()
	s.app.Post(func() { s.app.Show() })
	if err := s.app.Run(); err != nil {
		log.Fatal(err)
	}
}
