package ui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"time"

	"golang.org/x/image/font"
)

// Seen is one piece of text the last frame drew, and where.
type Seen struct {
	Text string
	Rect Rect
}

// Sim runs an App without a window: a software-painted frame, a fake mouse
// and keyboard, and a record of the text drawn. It is for tests and for
// automation (people or AI) that need to see and drive a UI by what it shows,
// not by pixels. Everything runs on the calling goroutine.
type Sim struct {
	a *App
	p *softPainter
}

// NewSim makes an app from cfg (set Root, or call App().AddPage) in a w x h
// pixel frame at scale 1, and draws the first frame.
func NewSim(cfg Config, w, h int) *Sim {
	checkThread.Store(true)
	a := New(cfg)
	if a.follow { // the OS's theme, text size and contrast must not change a test's pixels
		a.sysLight = a.sysDark
		a.theme, a.textScale = a.sysDark, 1
	}
	p := newSoftPainter()
	p.resize(w, h)
	a.rd.pnt, a.win.w, a.win.h, a.win.scale, a.win.ratio = p, int32(w), int32(h), 1, 1
	a.rd.scale = 1
	a.rd.faces = map[faceKey]font.Face{}
	a.rd.texts = map[textKey]*texture{}
	a.rd.icons = map[string]*texture{}
	a.selText = map[string][]string{}
	a.selSeps = map[string][]string{}
	a.rd.rec = true
	a.rd.makeCircle()
	s := &Sim{a: a, p: p}
	if cfg.Root == nil {
		a.AddPage("", nullView{})
	}
	s.Frame()
	return s
}

// App is the app being driven, for calls the Sim has no method for.
func (s *Sim) App() *App { return s.a }

// SetTextScale behaves as if the OS text size were f times the default, and
// draws a frame.
func (s *Sim) SetTextScale(f float64) {
	s.a.follow, s.a.textScale = true, f
	s.Frame()
}

// Frame runs queued Post calls and draws a frame.
func (s *Sim) Frame() {
	s.a.drain()
	if s.a.quit {
		s.finish()
	}
	s.a.rd.seen = s.a.rd.seen[:0]
	s.a.render()
}

func (s *Sim) send(e Event) { s.a.event(e); s.Frame() }

// Move puts the pointer at x, y (pixels) and draws a frame.
func (s *Sim) Move(x, y int32) { s.send(Event{Kind: EventMouseMove, X: x, Y: y}) }

// Click presses and releases the left button at x, y.
func (s *Sim) Click(x, y int32) {
	s.Move(x, y)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
}

// RightClick presses and releases the right button at x, y, which opens the
// context menu there.
func (s *Sim) RightClick(x, y int32) {
	s.Move(x, y)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 3, Clicks: 1})
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 3})
}

// DoubleClick clicks the left button twice at x, y.
func (s *Sim) DoubleClick(x, y int32) {
	s.Click(x, y)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 2})
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
}

// Drag presses the left button at x1, y1, moves to x2, y2 and releases it
// there, to drag a row or a DragSource.
func (s *Sim) Drag(x1, y1, x2, y2 int32) {
	s.Move(x1, y1)
	s.send(Event{Kind: EventMouseDown, X: x1, Y: y1, Button: 1, Clicks: 1})
	s.Move((x1+x2)/2, (y1+y2)/2)
	s.Move(x2, y2)
	s.send(Event{Kind: EventMouseUp, X: x2, Y: y2, Button: 1})
}

// Key presses and releases the key with USB HID scancode sc; mods may hold
// "ctrl", "shift" or "alt", which are released with it.
func (s *Sim) Key(sc int32, mods ...string) {
	e := Event{Kind: EventKey, Key: sc}
	for _, m := range mods {
		switch m {
		case "ctrl":
			e.Ctrl = true
		case "shift":
			e.Shift = true
		case "alt":
			e.Alt = true
		}
	}
	s.send(e)
	if e.Ctrl || e.Shift || e.Alt { // a key press is released: the modifiers don't stay held
		shiftHeld, ctrlHeld = false, false
	}
}

// Type enters text as if typed.
func (s *Sim) Type(text string) { s.send(Event{Kind: EventText, Text: text}) }

// Preedit makes text the pending input-method composition, its cursor at byte
// offset cur; "" ends it. Type then commits.
func (s *Sim) Preedit(text string, cur int) {
	s.send(Event{Kind: EventPreedit, Text: text, CaretPos: int32(cur)})
}

// Texts is everything the last frame drew as text, in drawing order (later
// is on top).
func (s *Sim) Texts() []Seen { return append([]Seen(nil), s.a.rd.seen...) }

// Find returns the topmost text equal to text, else the topmost containing it.
func (s *Sim) Find(text string) (Seen, bool) {
	for pass := 0; pass < 2; pass++ {
		for i := len(s.a.rd.seen) - 1; i >= 0; i-- {
			t := s.a.rd.seen[i].Text
			if pass == 0 && t == text || pass == 1 && strings.Contains(t, text) {
				return s.a.rd.seen[i], true
			}
		}
	}
	return Seen{}, false
}

// Has reports whether text is on screen.
func (s *Sim) Has(text string) bool { _, ok := s.Find(text); return ok }

func (s *Sim) centre(text string) (int32, int32, error) {
	t, ok := s.Find(text)
	if !ok {
		return 0, 0, fmt.Errorf("no text %q on screen; have: %s", text, s.Dump())
	}
	return t.Rect.X + t.Rect.W/2, t.Rect.Y + t.Rect.H/2, nil
}

// ClickText clicks the centre of the topmost text matching text: a button,
// a menu label, a menu item.
func (s *Sim) ClickText(text string) error {
	x, y, err := s.centre(text)
	if err == nil {
		s.Click(x, y)
	}
	return err
}

// RightClickText right-clicks the centre of the topmost text matching text.
func (s *Sim) RightClickText(text string) error {
	x, y, err := s.centre(text)
	if err == nil {
		s.RightClick(x, y)
	}
	return err
}

// DoubleClickText double-clicks the centre of the topmost text matching text.
func (s *Sim) DoubleClickText(text string) error {
	x, y, err := s.centre(text)
	if err == nil {
		s.DoubleClick(x, y)
	}
	return err
}

// Hover moves the pointer onto the centre of the text.
func (s *Sim) Hover(text string) error {
	x, y, err := s.centre(text)
	if err == nil {
		s.Move(x, y)
	}
	return err
}

// DragOver hovers a drag from another application carrying data at x, y, as
// a file manager or browser would, so a zone's accept styling can be seen.
func (s *Sim) DragOver(x, y int32, data DragData) {
	s.send(Event{Kind: eventDragOver, X: x, Y: y, drop: data.kinds(), Files: data.Files})
}

// DragLeave ends a hovering drag without dropping.
func (s *Sim) DragLeave() { s.send(Event{Kind: eventDragLeave}) }

// Drop drops data from another application at x, y, hovering there first,
// by the path a real backend drop takes: files or text.
func (s *Sim) Drop(x, y int32, data DragData) {
	s.DragOver(x, y, data)
	if len(data.Files) > 0 {
		s.send(Event{Kind: EventDropFile, X: x, Y: y, Files: data.Files})
	} else {
		s.send(Event{Kind: EventDropText, X: x, Y: y, Text: data.Text})
	}
}

// DropOnText drops data on the centre of the topmost text matching text.
func (s *Sim) DropOnText(text string, data DragData) error {
	x, y, err := s.centre(text)
	if err == nil {
		s.Drop(x, y, data)
	}
	return err
}

// Dump lists the text on screen with where it is: "text"@x,y, ...
func (s *Sim) Dump() string {
	var b strings.Builder
	for i, t := range s.a.rd.seen {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q@%d,%d", t.Text, t.Rect.X, t.Rect.Y)
	}
	return b.String()
}

// Image is the last frame.
func (s *Sim) Image() image.Image {
	return &image.NRGBA{Pix: append([]byte(nil), s.p.buf...), Stride: s.p.w * 4, Rect: image.Rect(0, 0, s.p.w, s.p.h)}
}

// Resize gives the window a new w x h pixel size, as dragging its edge would,
// and draws a frame.
func (s *Sim) Resize(w, h int) {
	s.p.resize(w, h)
	s.a.win.w, s.a.win.h = int32(w), int32(h)
	s.send(Event{Kind: eventResize})
}

// Close closes the window as its close button would: Config.State is brought
// up to date and OnClose runs. A second call does nothing.
func (s *Sim) Close() {
	if s.a.closed.Load() {
		return
	}
	s.a.event(Event{Kind: eventQuit})
	s.finish()
}

// RequestClose acts as the user clicking the close button: Config.OnCloseRequest
// may refuse. It reports whether the window closed.
func (s *Sim) RequestClose() bool {
	if !s.a.closed.Load() {
		s.send(Event{Kind: eventCloseRequest})
	}
	return s.Closed()
}

// finish closes the window once App.Quit or a close has set the app to quit.
func (s *Sim) finish() {
	if s.a.closed.Load() {
		return
	}
	s.a.closed.Store(true)
	if f := s.a.cfg.OnClose; f != nil {
		f()
	}
}

// Closed reports whether Close has run.
func (s *Sim) Closed() bool { return s.a.closed.Load() }

// PNG writes the last frame to path.
func (s *Sim) PNG(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return png.Encode(f, &image.NRGBA{Pix: s.p.buf, Stride: s.p.w * 4, Rect: image.Rect(0, 0, s.p.w, s.p.h)})
}

// nullView draws nothing and takes no events.
type nullView struct{}

func (nullView) Draw(*Canvas, Rect) {}
func (nullView) Event(Event) bool   { return false }

// Advance moves the app's clock forward by d, so timeouts (status messages,
// the menu's aim delay) fire without waiting, and draws a frame.
func (s *Sim) Advance(d time.Duration) {
	s.a.skew += d
	s.Frame()
}

// Nodes is the accessibility tree of the last frame, the same one a screen
// reader reads. The first call starts recording it and draws a frame.
func (s *Sim) Nodes() []Node {
	if !s.a.ax.on {
		s.a.a11yEnable()
		s.Frame()
	}
	n, _ := s.a.a11yNodes()
	return append([]Node(nil), n...)
}

// FindNode returns the topmost node of role whose name is name.
func (s *Sim) FindNode(role Role, name string) (Node, bool) {
	n := s.Nodes()
	for i := len(n) - 1; i >= 0; i-- {
		if n[i].Role == role && n[i].Name == name {
			return n[i], true
		}
	}
	return Node{}, false
}

// FindID returns the topmost node tagged with Canvas.ID(id).
func (s *Sim) FindID(id string) (Node, bool) {
	n := s.Nodes()
	for i := len(n) - 1; i >= 0; i-- {
		if n[i].ID == id {
			return n[i], true
		}
	}
	return Node{}, false
}

// Invoke runs the default action of the node of role named name, as a screen
// reader's "activate" would, and draws a frame.
func (s *Sim) Invoke(role Role, name string) error {
	n, ok := s.FindNode(role, name)
	if !ok {
		return fmt.Errorf("no role %d node %q; tree:\n%s", role, name, s.Tree())
	}
	if n.Invoke == nil {
		return fmt.Errorf("node %q has no action", name)
	}
	n.Invoke()
	s.Frame()
	return nil
}

// Tree lists the accessibility tree, one node per line.
func (s *Sim) Tree() string {
	var b strings.Builder
	for _, n := range s.Nodes() {
		fmt.Fprintf(&b, "role=%d %q", n.Role, n.Name)
		if n.Value != "" {
			fmt.Fprintf(&b, " value=%q", n.Value)
		}
		if n.Focused {
			b.WriteString(" focused")
		}
		if n.Checked {
			b.WriteString(" checked")
		}
		if n.Disabled {
			b.WriteString(" disabled")
		}
		b.WriteString("\n")
	}
	return b.String()
}
