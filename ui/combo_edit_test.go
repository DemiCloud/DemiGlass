package ui

import "testing"

func newEditComboSim() (*Sim, *Combo, *[]int) {
	s, cb, got := newComboSim()
	cb.Mode = ComboEdit
	cb.Items = []string{"Alpha", "Beta", "Gamma", "Delta"}
	s.Frame()
	return s, cb, got
}

func TestComboEditFilterAndCommitItem(t *testing.T) {
	s, cb, got := newEditComboSim()
	s.Click(cb.arrow.X+2, 20)
	if !s.Has("Alpha") || !s.Has("Delta") {
		t.Fatal("click should list every item")
	}
	s.Type("a")
	// Alpha, Beta, Gamma, Delta all contain "a"; narrow further.
	s.Type("m")
	if s.App().popup == nil || len(cb.match) != 1 || cb.Items[cb.match[0]] != "Gamma" {
		t.Fatalf("filter: %v", cb.match)
	}
	if s.Has("Beta") {
		t.Fatal("Beta should be filtered out")
	}
	s.Key(scDown)
	s.Key(scReturn)
	if cb.Selected != 2 || len(*got) != 1 || (*got)[0] != 2 || cb.editing || s.App().popup != nil {
		t.Fatalf("selected %d %v", cb.Selected, *got)
	}
	if cb.Text() != "Gamma" || !s.Has("Gamma") {
		t.Fatal("box should show Gamma")
	}
}

func TestComboEditFreeTextAndEsc(t *testing.T) {
	s, cb, got := newEditComboSim()
	s.Click(40, 20)
	s.Key(scEscape)
	s.Type("zzz")
	if s.App().popup != nil || !cb.editing {
		t.Fatal("no match closes the list but keeps editing")
	}
	s.Key(scReturn)
	if cb.Selected != -1 || cb.Text() != "zzz" || len(*got) != 1 || (*got)[0] != -1 {
		t.Fatalf("free text: %d %q %v", cb.Selected, cb.Text(), *got)
	}
	// Whole-item text, any case, commits the item.
	s.Type("beta")
	s.Key(scReturn)
	if cb.Selected != 1 || cb.Text() != "Beta" {
		t.Fatalf("beta: %d %q", cb.Selected, cb.Text())
	}
	// Esc reverts.
	s.Type("xy")
	s.Key(scBackspace)
	if cb.Text() != "x" {
		t.Fatalf("backspace: %q", cb.Text())
	}
	s.Key(scEscape)
	if cb.editing || cb.Text() != "Beta" || len(*got) != 2 {
		t.Fatalf("esc: %q %v", cb.Text(), *got)
	}
}

func TestComboNotEditableDoesNotEdit(t *testing.T) {
	s, cb, _ := newComboSim()
	s.Click(40, 20)
	s.Key(scEscape)
	s.Type("g")
	if cb.editing || cb.Text() != "Gamma" {
		t.Fatalf("typing must choose by prefix, not edit a plain Combo: %q", cb.Text())
	}
}

func TestComboMiddleClickPastesPrimary(t *testing.T) {
	s, cb, _ := newEditComboSim()
	sv := sys
	defer func() { sys = sv }()
	sys = &primDrv{prim: "Gam"}
	s.send(Event{Kind: EventMouseDown, X: cb.tx + 2, Y: 20, Button: 2, Clicks: 1})
	s.send(Event{Kind: EventMouseUp, X: cb.tx + 2, Y: 20, Button: 2})
	if got := cb.Text(); got != "Gam" {
		t.Fatalf("text %q", got)
	}
	if len(cb.match) != 1 || cb.Items[cb.match[0]] != "Gamma" {
		t.Fatalf("filter after paste: %v", cb.match)
	}
}
