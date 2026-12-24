package ui

import "testing"

func TestPopupStepSkipsDisabledAndSeparators(t *testing.T) {
	p := &popup{items: []string{"A", "-", "B", "C"}, off: map[int]bool{2: true}}
	// from "A" (1) down: separator and disabled B are skipped, C (4) is next.
	if got := p.step(1, 1); got != 4 {
		t.Errorf("down from A = %d, want 4", got)
	}
	if got := p.step(4, -1); got != 1 {
		t.Errorf("up from C = %d, want 1", got)
	}
	if got := p.step(4, 1); got != 1 {
		t.Errorf("down from C wraps to %d, want 1", got)
	}
	all := &popup{items: []string{"A"}, off: map[int]bool{0: true}}
	if got := all.step(0, 1); got != 0 {
		t.Errorf("all disabled = %d, want 0", got)
	}
}

func TestMnemonic(t *testing.T) {
	for _, c := range []struct {
		in, text string
		key      rune
		at       int
	}{
		{"&File", "File", 'f', 0},
		{"Save &As", "Save As", 'a', 5},
		{"R&&D", "R&D", 0, -1},
		{"Plain", "Plain", 0, -1},
		{"A&&&B", "A&B", 'b', 2},
	} {
		text, key, at := mnemonic(c.in)
		if text != c.text || key != c.key || at != c.at {
			t.Errorf("mnemonic(%q) = %q %q %d, want %q %q %d", c.in, text, key, at, c.text, c.key, c.at)
		}
	}
}

func TestMnemonicStepCycles(t *testing.T) {
	a := &App{}
	p := a.itemsPopup([]MenuItem{{Label: "&Open"}, {Label: "O&ff", Disabled: true}, {Label: "&Open2"}, {Label: "&Save"}})
	if i, only := p.mnemonicStep(0, 'o'); i != 1 || only {
		t.Errorf("first = %d %v", i, only)
	}
	if i, _ := p.mnemonicStep(1, 'o'); i != 3 {
		t.Errorf("second = %d", i)
	}
	if i, _ := p.mnemonicStep(3, 'o'); i != 1 {
		t.Errorf("wrap = %d", i)
	}
	if i, only := p.mnemonicStep(0, 's'); i != 4 || !only {
		t.Errorf("unique = %d %v", i, only)
	}
}

func TestCheckedFnIsLive(t *testing.T) {
	on := false
	p := (&App{}).itemsPopup([]MenuItem{{Label: "A", Checked: true, CheckedFn: func() bool { return on }}, {Label: "B", Checked: true}})
	if p.isChecked(0) || !p.isChecked(1) {
		t.Fatal("CheckedFn should win over Checked, and Checked stand without it")
	}
	on = true
	if !p.isChecked(0) {
		t.Error("CheckedFn change not seen")
	}
}

func TestMenuKeepOpen(t *testing.T) {
	n := 0
	root := &menuHost{items: []MenuItem{
		{Label: "Closes", Radio: true, Do: func() { n++ }},
		{Label: "Stays", Radio: true, KeepOpen: true, Do: func() { n += 10 }},
	}}
	s := NewSim(Config{Root: root}, 400, 300)
	root.open = func() { s.App().openItems(20, 20, root.items, nil) }
	root.open()
	s.Frame()
	if err := s.ClickText("Stays"); err != nil || s.App().popup == nil || n != 10 {
		t.Fatalf("KeepOpen item: err %v, open %v, n %d", err, s.App().popup != nil, n)
	}
	if err := s.ClickText("Closes"); err != nil || s.App().popup != nil || n != 11 {
		t.Fatalf("plain radio item: err %v, open %v, n %d", err, s.App().popup != nil, n)
	}
}

type menuHost struct {
	items []MenuItem
	open  func()
}

func (h *menuHost) Draw(c *Canvas, r Rect) {}
func (h *menuHost) Event(e Event) bool     { return false }

func TestFitMnemonic(t *testing.T) {
	cut := func(s string) string { // a fit that keeps 6 bytes and an ellipsis
		if len(s) > 8 {
			return s[:6] + "…"
		}
		return s
	}
	for _, c := range []struct {
		in, text string
		at       int
	}{
		{"&Open", "Open", 0},
		{"Save &As", "Save As", 5},
		{"Export all to &PDF file", "Export…", -1}, // the hotkey letter was cut off
		{"&Export all to PDF file", "Export…", 0},
	} {
		text, at := fitMnemonic(c.in, cut)
		if text != c.text || at != c.at {
			t.Errorf("fitMnemonic(%q) = %q %d, want %q %d", c.in, text, at, c.text, c.at)
		}
	}
}

func TestCheckedItemKeepsDotColour(t *testing.T) {
	a := &App{}
	green := RGBA{0, 160, 0, 255}
	p := a.itemsPopup([]MenuItem{{Label: "Elevated", Checked: true, Dot: green}})
	if c, ok := p.dot[0]; !ok || c != green || !p.isChecked(0) {
		t.Fatalf("dot=%v ok=%v checked=%v", c, ok, p.isChecked(0))
	}
}
