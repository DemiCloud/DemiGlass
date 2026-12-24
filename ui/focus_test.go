package ui

import "testing"

type focusView struct {
	f       *Field
	on      bool
	pressed int
}

func (v *focusView) Draw(c *Canvas, r Rect) {
	c.Button("Go", r.X+10, r.Y+10, ButtonNormal, func() { v.pressed++ })
	c.Checkbox(r.X+10, r.Y+60, v.on, "Check", func() { v.on = !v.on })
	c.Field(v.f, r.X+10, r.Y+110, 200)
}
func (v *focusView) Event(e Event) bool { return false }

func newFocusSim() (*Sim, *focusView) {
	v := &focusView{f: &Field{}}
	return NewSim(Config{Root: v}, 300, 200), v
}

func TestTabWalks(t *testing.T) {
	s, v := newFocusSim()
	if len(s.App().stops) != 3 {
		t.Fatalf("stops %d", len(s.App().stops))
	}
	s.Key(scTab)
	if kbIdx(s.App()) != 1 {
		t.Fatalf("kb %d", kbIdx(s.App()))
	}
	s.Key(scTab)
	s.Key(scTab)
	if kbIdx(s.App()) != 3 || s.App().focus != v.f {
		t.Fatalf("kb %d focus %v", kbIdx(s.App()), s.App().focus)
	}
	s.Key(scTab)
	if kbIdx(s.App()) != 1 || s.App().focus != nil {
		t.Fatalf("no wrap: kb %d", kbIdx(s.App()))
	}
	s.Key(scTab, "shift")
	if kbIdx(s.App()) != 3 {
		t.Fatalf("shift+tab kb %d", kbIdx(s.App()))
	}
	s.Key(scTab, "shift")
	if kbIdx(s.App()) != 2 {
		t.Fatalf("shift+tab kb %d", kbIdx(s.App()))
	}
}

func TestEnterPressesButton(t *testing.T) {
	s, v := newFocusSim()
	s.Key(scTab)
	s.Key(scReturn)
	if v.pressed != 1 {
		t.Fatalf("pressed %d", v.pressed)
	}
}

func TestSpaceTogglesCheckbox(t *testing.T) {
	s, v := newFocusSim()
	s.Key(scTab)
	s.Key(scTab)
	s.Key(scSpace)
	if !v.on {
		t.Fatal("not toggled")
	}
}

func TestSpaceTypesInField(t *testing.T) {
	s, v := newFocusSim()
	s.Key(scTab, "shift")
	s.Key(scSpace)
	s.Type(" ")
	if v.f.Text != " " || v.on || v.pressed != 0 {
		t.Fatalf("text %q on %v", v.f.Text, v.on)
	}
}

func TestClickClearsKb(t *testing.T) {
	s, _ := newFocusSim()
	s.Key(scTab)
	s.Click(250, 180)
	if kbIdx(s.App()) != 0 {
		t.Fatalf("kb %d", kbIdx(s.App()))
	}
	s.Key(scTab)
	s.Key(scEscape)
	if kbIdx(s.App()) != 0 {
		t.Fatalf("escape kb %d", kbIdx(s.App()))
	}
}

func TestDialogOnlyOwnStops(t *testing.T) {
	s, v := newFocusSim()
	done := 0
	d := &Dialog{Title: "T", Right: []DialogButton{{Label: "OK", Default: true, Do: func() { done++ }}, {Label: "No", Cancel: true}}}
	d.Open(s.App())
	s.Frame()
	if n := len(s.App().stops); n != 2 {
		t.Fatalf("stops %d", n)
	}
	s.Key(scReturn) // default still works with no keyboard focus
	if done != 1 || v.pressed != 0 {
		t.Fatalf("done %d pressed %d", done, v.pressed)
	}
}

func TestTabReachesCombo(t *testing.T) {
	cb := &Combo{Items: []string{"A", "B", "C"}, Selected: -1}
	s := NewSim(Config{Root: &tabComboView{cb}}, 300, 200)
	s.Frame()
	s.Key(scTab)
	s.Key(scDown)
	if cb.Selected != 0 {
		t.Fatalf("Down after Tab: selected %d", cb.Selected)
	}
	s.Key(scEscape)
	s.Key(scDown)
	if cb.Selected != 0 {
		t.Fatalf("Down after Esc changed it: %d", cb.Selected)
	}
}

type tabComboView struct{ cb *Combo }

func (v *tabComboView) Draw(c *Canvas, r Rect) { v.cb.Draw(c, 20, 20, 120) }
func (v *tabComboView) Event(e Event) bool     { return v.cb.Event(e) }

func TestTabReachesTabs(t *testing.T) {
	tb := &Tabs{Titles: []string{"A", "B", "C"}}
	s := NewSim(Config{Root: &tabsOnly{tb}}, 300, 200)
	s.Frame()
	s.Key(scTab)
	s.Key(scRight)
	if tb.Selected != 1 {
		t.Fatalf("Right after Tab: selected %d", tb.Selected)
	}
	s.Key(scEscape)
	s.Key(scRight)
	if tb.Selected != 1 {
		t.Fatalf("Right after Esc moved: %d", tb.Selected)
	}
}

type tabsOnly struct{ tb *Tabs }

func (v *tabsOnly) Draw(c *Canvas, r Rect) { v.tb.Draw(c, r) }
func (v *tabsOnly) Event(e Event) bool     { return v.tb.Event(e) }

// kbIdx is the 1-based place of the keyboard-focused stop, 0 for none.
func kbIdx(a *App) int { return a.stopIndex() + 1 }
