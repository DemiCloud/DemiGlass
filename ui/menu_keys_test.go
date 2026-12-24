package ui

import (
	"strings"
	"testing"
)

// barHost draws a MenuBar and hands it the events, as an app's view would.
type barHost struct{ bar *MenuBar }

func (h *barHost) Draw(c *Canvas, r Rect) { h.bar.Draw(c, Rect{r.X, r.Y, r.W, c.RowHeight()}) }
func (h *barHost) Event(e Event) bool     { return h.bar.Event(e) }

func newBarSim(cfg Config, log *[]string) (*Sim, *MenuBar) {
	do := func(s string) func() { return func() { *log = append(*log, s) } }
	bar := &MenuBar{Menus: []Menu{
		{Label: "&File", Items: []MenuItem{
			{Label: "&Open", Do: do("open")},
			{Label: "Off", Disabled: true, Do: do("off")},
			{Separator: true},
			{Label: "&Save", Do: do("save")},
			{Label: "Re&cent", Sub: []MenuItem{{Label: "One", Do: do("one")}}},
		}},
		{Label: "&Edit", Items: []MenuItem{{Label: "&Copy", Do: do("copy")}}},
	}}
	cfg.Root = &barHost{bar}
	return NewSim(cfg, 400, 300), bar
}

func openBar(a *App) int { return a.popup.bar }

func TestScLetter(t *testing.T) {
	for sc, want := range map[int32]rune{KeyA: 'a', KeyA + 25: 'z', sc1: '1', sc1 + 8: '9', sc1 + 9: '0', KeyReturn: 0, KeyF10: 0} {
		if got := scLetter(sc); got != want {
			t.Errorf("scLetter(%d) = %q, want %q", sc, got, want)
		}
	}
}

func TestMenuKeyF10OpensAndEnterPicks(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{}, &log)
	s.Key(KeyF10)
	if s.App().popup == nil || openBar(s.App()) != 1 {
		t.Fatal("F10 should open the first menu")
	}
	s.Key(KeyDown) // Open
	s.Key(KeyDown) // skips Off and the separator: Save
	s.Key(KeyReturn)
	if s.App().popup != nil || strings.Join(log, ",") != "save" {
		t.Fatalf("log %v, open %v", log, s.App().popup != nil)
	}
}

func TestMenuKeyShiftedF10Ignored(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{}, &log)
	s.Key(KeyF10, "shift")
	if s.App().popup != nil {
		t.Fatal("Shift+F10 must not open the bar's menu")
	}
}

func TestMenuKeyCustomMenuKey(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{MenuKey: KeyF9}, &log)
	s.Key(KeyF10)
	if s.App().popup != nil {
		t.Fatal("F10 should not open when MenuKey is F9")
	}
	s.Key(KeyF9)
	if s.App().popup == nil {
		t.Fatal("MenuKey should open the first menu")
	}
}

func TestMenuKeyEscapeAndF10Close(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{}, &log)
	s.Key(KeyF10)
	s.Key(KeyEscape)
	if s.App().popup != nil {
		t.Fatal("Esc should close the menu")
	}
	s.Key(KeyF10)
	s.Key(KeyF10)
	if s.App().popup != nil {
		t.Fatal("F10 should close an open menu")
	}
}

func TestMenuKeyUpFromNothingSelectsLast(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{}, &log)
	s.Key(KeyF10)
	s.Key(KeyUp) // wraps to the last item, Recent (a submenu)
	if kb := s.App().popup.kb; kb != 5 {
		t.Fatalf("kb = %d, want 5", kb)
	}
	s.Key(KeyUp) // Save
	s.Key(KeyReturn)
	if strings.Join(log, ",") != "save" {
		t.Fatalf("log %v", log)
	}
}

func TestMenuKeyLeftRightSwitchMenus(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{}, &log)
	s.Key(KeyF10)
	s.Key(KeyRight)
	if openBar(s.App()) != 2 {
		t.Fatalf("Right: bar %d, want 2", openBar(s.App()))
	}
	s.Key(KeyRight) // wraps
	if openBar(s.App()) != 1 {
		t.Fatalf("Right wraps: bar %d, want 1", openBar(s.App()))
	}
	s.Key(KeyLeft) // wraps back
	if openBar(s.App()) != 2 {
		t.Fatalf("Left wraps: bar %d, want 2", openBar(s.App()))
	}
}

func TestMenuKeySubmenuOpensAndLeftCloses(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{}, &log)
	s.Key(KeyF10)
	s.Key(KeyUp) // Recent
	s.Key(KeyRight)
	if s.App().popup.child == nil || !s.Has("One") {
		t.Fatal("Right on a submenu item should open it")
	}
	s.Key(KeyLeft)
	if s.App().popup == nil || s.App().popup.child != nil || openBar(s.App()) != 1 {
		t.Fatal("Left should close only the submenu")
	}
	s.Key(KeyRight)
	s.Key(KeyEscape)
	if s.App().popup == nil || s.App().popup.child != nil {
		t.Fatal("Esc should close only the submenu")
	}
	s.Key(KeyRight)
	s.Key(KeyDown)
	s.Key(KeyReturn)
	if strings.Join(log, ",") != "one" || s.App().popup != nil {
		t.Fatalf("log %v", log)
	}
}

func TestMenuKeyMnemonic(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{}, &log)
	s.Key(KeyF10)
	s.Key(KeyS) // the only &S: picked at once
	if strings.Join(log, ",") != "save" || s.App().popup != nil {
		t.Fatalf("log %v", log)
	}
	s.Key(KeyF10)
	s.Key(KeyF) // no item has F: nothing happens
	if s.App().popup == nil || s.App().popup.kb != 0 {
		t.Fatal("an unknown hotkey must leave the menu as it is")
	}
	s.Key(KeyC) // Recent has a submenu: selected and opened, not picked
	if s.App().popup.kb != 5 || s.App().popup.child == nil {
		t.Fatalf("kb %d child %v", s.App().popup.kb, s.App().popup.child)
	}
}

func TestMenuKeyAltLetter(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{}, &log)
	s.Key(KeyE, "alt")
	if s.App().popup == nil || openBar(s.App()) != 2 {
		t.Fatal("Alt+E should open Edit")
	}
	s.Key(KeyF, "alt") // from an open menu: the bar switches
	if openBar(s.App()) != 1 {
		t.Fatalf("Alt+F: bar %d, want 1", openBar(s.App()))
	}
	s.Key(KeyS, "alt") // Alt+letter never picks an item
	if len(log) != 0 {
		t.Fatalf("picked %v", log)
	}
	s.Key(KeyEscape)
	s.Key(KeyD, "alt") // no such menu
	if s.App().popup != nil {
		t.Fatal("Alt+D opens nothing")
	}
}

func TestMenuBarAltTapOpensFirst(t *testing.T) {
	var log []string
	s, bar := newBarSim(Config{}, &log)
	s.Key(KeyLeftAlt)
	if !bar.altDown || s.App().popup != nil {
		t.Fatal("pressing Alt should only arm the bar")
	}
	s.send(Event{Kind: EventKeyUp, Key: KeyLeftAlt})
	if s.App().popup == nil || openBar(s.App()) != 1 {
		t.Fatal("a tap of Alt should open the first menu")
	}

	s.Key(KeyEscape)
	s.Key(KeyLeftAlt)
	s.Key(KeyA) // another key between: not a tap
	s.send(Event{Kind: EventKeyUp, Key: KeyLeftAlt})
	if s.App().popup != nil {
		t.Fatal("Alt used with another key must not open the menu")
	}

	s.Key(KeyLeftAlt)
	s.send(Event{Kind: EventMouseDown, X: 300, Y: 200, Button: 1, Clicks: 1})
	if bar.altDown {
		t.Fatal("a click should disarm Alt")
	}
}

func TestMenuBarEndX(t *testing.T) {
	var log []string
	_, bar := newBarSim(Config{}, &log)
	if x := bar.EndX(); x <= 0 || x >= 400 {
		t.Fatalf("EndX = %d", x)
	}
	if (&MenuBar{r: Rect{X: 7}}).EndX() != 7 {
		t.Fatal("EndX before any Draw is the bar's own start")
	}
}

func TestMenuBarStepWithoutMenusIsSafe(t *testing.T) {
	var log []string
	s, _ := newBarSim(Config{}, &log)
	(&MenuBar{a: s.App()}).step(1)
	(&MenuBar{}).show(0)
}
