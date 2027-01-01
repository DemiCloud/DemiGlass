//go:build tui

package ui

import (
	"fmt"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// tuiForm is a Label, a Button, a List and a Table on one page.
type tuiForm struct {
	lbl     *Label
	list    *List
	tbl     *Table
	clicked atomic.Int32
}

func newTUIForm() *tuiForm {
	f := &tuiForm{lbl: &Label{Text: "Name the new project"}}
	f.list = &List{Selected: -1}
	for i := 0; i < 12; i++ {
		f.list.Items = append(f.list.Items, fmt.Sprintf("Item %d", i))
	}
	rows := [][]string{{"alice", "9", "admin"}, {"Bob", "30", "dev"}, {"carol", "1,200", "ops"}}
	f.tbl = &Table{
		Columns: []Column{{Title: "Name", Width: 120}, {Title: "Size", Width: 80, Align: AlignRight}, {Title: "Role", Width: 120}},
		Len:     func() int { return len(rows) },
		Cell:    func(r, c int) string { return rows[r][c] },
	}
	return f
}

func (f *tuiForm) Draw(c *Canvas, r Rect) {
	f.lbl.Draw(c, 16, 16, 300)
	c.Button("Create", 16, 48, ButtonNormal, func() { f.clicked.Add(1) })
	f.list.Draw(c, Rect{16, 80, 200, 160})
	f.tbl.Draw(c, Rect{16, 272, 360, 140})
}

func (f *tuiForm) Event(e Event) bool { return f.list.Event(e) || f.tbl.Event(e) }

type tuiRig struct {
	t    *testing.T
	scr  tcell.SimulationScreen
	a    *App
	done chan error
}

// newTUIRig runs root in a cols x rows simulated terminal through the real
// App loop, as DEMIGLASS_BACKEND=tui would.
func newTUIRig(t *testing.T, root View, cols, rows int) *tuiRig {
	t.Helper()
	scr := tcell.NewSimulationScreen("UTF-8")
	old := tuiScreen
	tuiScreen = func() (tcell.Screen, error) { return scr, nil }
	t.Cleanup(func() { tuiScreen = old })
	t.Setenv("DEMIGLASS_BACKEND", "tui")
	r := &tuiRig{t: t, scr: scr, a: New(Config{Title: "T", Root: root, Theme: tuiPtr(DarkTheme())}), done: make(chan error, 1)}
	go func() { r.done <- r.a.Run() }()
	r.waitFor(func(s string) bool { return strings.TrimSpace(s) != "" })
	scr.SetSize(cols, rows)
	r.waitFor(func(s string) bool { return strings.Count(s, "\n") == rows })
	t.Cleanup(func() {
		r.a.Quit()
		select {
		case err := <-r.done:
			t.Log("run:", err)
		case <-time.After(3 * time.Second):
			t.Error("Run did not return")
		}
	})
	return r
}

func TestRunReleasesClipboardDriver(t *testing.T) {
	r := newTUIRig(t, newTUIForm(), 60, 20)
	r.a.Quit()
	err := <-r.done
	r.done <- err // for the rig's cleanup
	uiMu.Lock()
	defer uiMu.Unlock()
	if sys != nil {
		t.Fatalf("sys is %T after Run returned", sys)
	}
}

// text is the simulated terminal's contents, one line per row.
func (r *tuiRig) text() string {
	cells, w, h := r.scr.GetContents()
	var sb strings.Builder
	for y := 0; y < h; y++ {
		line := make([]rune, 0, w)
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			switch {
			case len(c.Runes) == 0 || c.Runes[0] == 0:
				line = append(line, ' ')
			default:
				line = append(line, c.Runes[0])
			}
		}
		sb.WriteString(strings.TrimRight(string(line), " "))
		sb.WriteByte('\n')
	}
	return sb.String()
}

// waitFor polls the screen until cond holds, and fails with the screen if it
// never does.
func (r *tuiRig) waitFor(cond func(string) bool) string {
	r.t.Helper()
	var s string
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if s = r.text(); cond(s) {
			return s
		}
	}
	r.t.Fatalf("condition never held; screen:\n%s", s)
	return s
}

func (r *tuiRig) has(subs ...string) string {
	r.t.Helper()
	return r.waitFor(func(s string) bool {
		for _, sub := range subs {
			if !strings.Contains(s, sub) {
				return false
			}
		}
		return true
	})
}

func (r *tuiRig) lacks(sub string) {
	r.t.Helper()
	r.waitFor(func(s string) bool { return !strings.Contains(s, sub) })
}

// find is the cell of the first occurrence of sub.
func (r *tuiRig) find(sub string) (x, y int) {
	r.t.Helper()
	for y, line := range strings.Split(r.text(), "\n") {
		if i := strings.Index(line, sub); i >= 0 {
			return len([]rune(line[:i])), y
		}
	}
	r.t.Fatalf("%q not on screen:\n%s", sub, r.text())
	return
}

func (r *tuiRig) click(x, y int) {
	r.scr.InjectMouse(x, y, tcell.Button1, 0)
	r.scr.InjectMouse(x, y, tcell.ButtonNone, 0)
}

func TestTUILabelAndButton(t *testing.T) {
	f := newTUIForm()
	r := newTUIRig(t, f, 80, 30)
	r.has("Name the new project", "Create")
	x, y := r.find("Create")
	r.click(x+1, y)
	deadline := time.Now().Add(2 * time.Second)
	for f.clicked.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if f.clicked.Load() != 1 {
		t.Fatalf("button clicks = %d; screen:\n%s", f.clicked.Load(), r.text())
	}
}

// A live switch to the high-contrast theme repaints the terminal in white on
// black.
func TestTUIHighContrast(t *testing.T) {
	r := newTUIRig(t, newTUIForm(), 80, 30)
	r.has("Name the new project")
	r.a.Post(func() { r.a.SetTheme(HighContrastTheme()) })
	x, y := r.find("Name the new project")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		cells, w, _ := r.scr.GetContents()
		fg, bg, _ := cells[y*w+x].Style.Decompose()
		if fg.TrueColor() == tcell.NewRGBColor(255, 255, 255) && bg.TrueColor() == tcell.NewRGBColor(0, 0, 0) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("label not white on black; screen:\n%s", r.text())
}

func TestTUIListKeysAndWheel(t *testing.T) {
	f := newTUIForm()
	r := newTUIRig(t, f, 80, 30)
	r.has("Item 0", "Item 1")
	r.lacks("Item 11")
	r.scr.InjectKey(tcell.KeyTab, 0, 0) // the button is the first stop
	r.scr.InjectKey(tcell.KeyTab, 0, 0)
	r.scr.InjectKey(tcell.KeyEnd, 0, 0)
	r.has("Item 11")
	r.lacks("Item 0\n")
	r.scr.InjectKey(tcell.KeyHome, 0, 0)
	r.has("Item 0")
	x, y := r.find("Item 1")
	r.scr.InjectMouse(x+2, y, tcell.WheelDown, 0)
	r.scr.InjectMouse(x+2, y, tcell.WheelDown, 0)
	r.lacks("Item 0\n")
	r.scr.InjectMouse(x+2, y, tcell.WheelUp, 0)
	r.scr.InjectMouse(x+2, y, tcell.WheelUp, 0)
	r.scr.InjectMouse(x+2, y, tcell.WheelUp, 0)
	r.has("Item 0")
}

func TestTUITable(t *testing.T) {
	f := newTUIForm()
	r := newTUIRig(t, f, 80, 30)
	s := r.has("Name", "Size", "Role", "alice", "Bob", "carol", "1,200", "ops")
	t.Logf("form:\n%s", s)
	x, y := r.find("Role")
	r.click(x, y)                      // ascending: the data is already in that order (the arrow is a fill: not visible)
	time.Sleep(600 * time.Millisecond) // not a double click
	r.click(x, y)                      // descending: carol first
	r.waitFor(func(s string) bool {
		return strings.Index(s, "carol") < strings.Index(s, "alice") && strings.Contains(s, "alice")
	})
}

func TestTUIKeyTranslation(t *testing.T) {
	b := newTUIBackend().(*tuiBackend)
	cases := []struct {
		k    tcell.Key
		r    rune
		mod  tcell.ModMask
		want []Event
	}{
		{tcell.KeyRune, 'a', 0, []Event{{Kind: EventKey, Key: KeyA}, {Kind: EventText, Text: "a"}}},
		{tcell.KeyRune, 'A', tcell.ModNone, []Event{{Kind: EventKey, Key: KeyA, Shift: true}, {Kind: EventText, Text: "A"}}},
		{tcell.KeyRune, '?', 0, []Event{{Kind: EventKey, Key: KeySlash, Shift: true}, {Kind: EventText, Text: "?"}}},
		{tcell.KeyRune, 'é', 0, []Event{{Kind: EventText, Text: "é"}}},
		{tcell.KeyRune, 'x', tcell.ModAlt, []Event{{Kind: EventKey, Key: KeyX, Alt: true}}},
		{tcell.KeyCtrlC, 0, tcell.ModCtrl, []Event{{Kind: EventKey, Key: KeyC, Ctrl: true}}},
		{tcell.KeyEnter, 0, 0, []Event{{Kind: EventKey, Key: KeyReturn}}},
		{tcell.KeyBacktab, 0, 0, []Event{{Kind: EventKey, Key: KeyTab, Shift: true}}},
		{tcell.KeyPgDn, 0, 0, []Event{{Kind: EventKey, Key: KeyPageDown}}},
		{tcell.KeyF5, 0, 0, []Event{{Kind: EventKey, Key: KeyF5}}},
		{tcell.KeyDown, 0, tcell.ModShift, []Event{{Kind: EventKey, Key: KeyDown, Shift: true}}},
	}
	for _, c := range cases {
		b.out = nil
		b.key(tcell.NewEventKey(c.k, c.r, c.mod))
		if fmt.Sprint(b.out) != fmt.Sprint(c.want) {
			t.Errorf("%v %q %v: got %v want %v", c.k, c.r, c.mod, b.out, c.want)
		}
	}
}

func TestTUIMouseTranslation(t *testing.T) {
	b := newTUIBackend().(*tuiBackend)
	b.mouse(tcell.NewEventMouse(2, 1, tcell.ButtonNone, 0))
	b.mouse(tcell.NewEventMouse(2, 1, tcell.Button1, 0))
	b.mouse(tcell.NewEventMouse(2, 1, tcell.ButtonNone, 0))
	b.mouse(tcell.NewEventMouse(2, 1, tcell.WheelDown, 0))
	var kinds []EventKind
	for _, e := range b.out {
		kinds = append(kinds, e.Kind)
	}
	want := []EventKind{EventMouseMove, EventMouseDown, EventMouseUp, EventMouseMove, EventWheel}
	if fmt.Sprint(kinds) != fmt.Sprint(want) {
		t.Fatalf("kinds %v want %v", kinds, want)
	}
	if e := b.out[1]; e.X != 2*cellW+cellW/2 || e.Y != cellH+cellH/2 || e.Button != 1 || e.Clicks != 1 {
		t.Fatalf("press %+v", e)
	}
	if b.out[4].Wheel != -1 {
		t.Fatalf("wheel %+v", b.out[4])
	}
}

func TestTUIClipboard(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	old := tuiScreen
	tuiScreen = func() (tcell.Screen, error) { return scr, nil }
	defer func() { tuiScreen = old }()
	b := newTUIBackend().(*tuiBackend)
	if err := b.open(windowOpts{title: "T"}); err != nil {
		t.Fatal(err)
	}
	defer b.close()
	b.setClipboard("hello")
	if got := string(scr.GetClipboardData()); got != "hello" {
		t.Fatalf("terminal clipboard %q", got)
	}
	b.wait(50*time.Millisecond, func(Event) {})
	if b.clipboard() != "hello" {
		t.Fatalf("clipboard %q", b.clipboard())
	}
	b.setClipboard("") // clears: an empty OSC 52 payload
	if got := string(scr.GetClipboardData()); got != "" || b.clipboard() != "" {
		t.Fatalf("after clearing: terminal %q, clipboard %q", got, b.clipboard())
	}
}

// tuiGallery draws the rest of the small widgets, to see what survives.
type tuiGallery struct {
	field *Field
	prog  *Progress
	slide *Slider
	sw    *Switch
	radio *Radio
	tabs  *Tabs
	on    bool
}

func newTUIGallery() *tuiGallery {
	return &tuiGallery{
		field: &Field{Placeholder: "type here"},
		prog:  &Progress{Value: 0.6, Label: "Copying"},
		slide: &Slider{Min: 0, Max: 100, Value: 40},
		sw:    &Switch{Label: "Notifications", On: true},
		radio: &Radio{Items: []string{"Small", "Large"}, Selected: 1},
		tabs:  &Tabs{Titles: []string{"General", "Advanced"}},
	}
}

func (g *tuiGallery) Draw(c *Canvas, r Rect) {
	rest := g.tabs.Draw(c, Rect{0, 0, r.W, r.H})
	y := rest.Y + 16
	g.field.Draw(c, 16, y, 240)
	y += 32
	y += g.prog.Draw(c, 16, y, 240) + 16
	y += g.slide.Draw(c, 16, y, 240) + 16
	y += g.sw.Draw(c, 16, y) + 16
	c.Checkbox(16, y, g.on, "Remember me", func() { g.on = !g.on })
	y += 32
	g.radio.Draw(c, 16, y, 240)
}

func (g *tuiGallery) Event(e Event) bool {
	return g.tabs.Event(e) || g.slide.Event(e) || g.sw.Event(e) || g.radio.Event(e)
}

func TestTUIGalleryAndTyping(t *testing.T) {
	g := newTUIGallery()
	r := newTUIRig(t, g, 60, 30)
	s := r.has("General", "Advanced", "type here", "Copying", "Notifications", "Remember me", "Small", "Large")
	t.Logf("gallery:\n%s", s)
	x, y := r.find("type here")
	r.click(x, y)
	for _, ch := range "hi!" {
		r.scr.InjectKey(tcell.KeyRune, ch, 0)
	}
	r.has("hi!")
	r.lacks("type here")
}

func TestTUIAttachRunsAndRepaints(t *testing.T) {
	scr := tcell.NewSimulationScreen("UTF-8")
	old := tuiScreen
	tuiScreen = func() (tcell.Screen, error) { return scr, nil }
	defer func() { tuiScreen = old }()
	b := newTUIBackend().(*tuiBackend)
	if err := b.open(windowOpts{title: "T"}); err != nil {
		t.Fatal(err)
	}
	defer b.close()
	b.shown = []shownImage{{}}
	if err := b.attach(exec.Command("true")); err != nil {
		t.Fatal(err)
	}
	if b.shown != nil {
		t.Fatal("screen not marked for a full repaint")
	}
	if err := b.attach(exec.Command("false")); err == nil {
		t.Fatal("exit status 1 not reported")
	}
	// Ctrl+C goes to the whole foreground group; the app must survive it.
	if err := b.attach(exec.Command("sh", "-c", "kill -INT $PPID; kill -QUIT $PPID; sleep 0.1")); err != nil {
		t.Fatal(err)
	}
}
