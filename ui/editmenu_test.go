package ui

import "testing"

// offs is which of the open menu's items are greyed, by label.
func offs(t *testing.T, s *Sim) map[string]bool {
	t.Helper()
	p := s.App().popup
	if p == nil {
		t.Fatal("no menu")
	}
	m := map[string]bool{}
	for i, it := range p.items {
		if it != "-" {
			for j := range it {
				if it[j] == '\t' {
					it = it[:j]
					break
				}
			}
			m[it] = p.off[i]
		}
	}
	return m
}

func wantOff(t *testing.T, s *Sim, want map[string]bool) {
	t.Helper()
	got := offs(t, s)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s disabled = %v, want %v", k, got[k], v)
		}
	}
}

func TestFieldEditMenu(t *testing.T) {
	s, v, d := newEditSim(t)
	s.RightClick(50, 25)
	if s.App().focus != v.f {
		t.Fatal("not focused")
	}
	wantOff(t, s, map[string]bool{"Undo": true, "Redo": true, "Cut": true, "Copy": true, "Paste": true, "Delete": true, "Select All": true})
	s.Key(scEscape)
	if s.App().popup != nil {
		t.Fatal("Esc did not close")
	}

	s.Click(50, 25)
	s.Type("hello")
	d.clip = "XY"
	s.RightClick(50, 25)
	wantOff(t, s, map[string]bool{"Undo": false, "Redo": true, "Cut": true, "Paste": false, "Select All": false})
	if err := s.ClickText("Select All"); err != nil {
		t.Fatal(err)
	}
	if lo, hi := v.f.span(); lo != 0 || hi != 5 {
		t.Fatalf("span %d %d", lo, hi)
	}
	// Right click inside the selection keeps it.
	s.RightClick(40, 25)
	if lo, hi := v.f.span(); lo != 0 || hi != 5 {
		t.Fatalf("selection lost: %d %d", lo, hi)
	}
	wantOff(t, s, map[string]bool{"Cut": false, "Copy": false, "Delete": false})
	if err := s.ClickText("Copy"); err != nil {
		t.Fatal(err)
	}
	if d.clip != "hello" {
		t.Fatalf("clip %q", d.clip)
	}
	d.clip = "XY"
	s.RightClick(40, 25)
	if err := s.ClickText("Paste"); err != nil {
		t.Fatal(err)
	}
	if v.f.Text != "XY" {
		t.Fatalf("paste: %q", v.f.Text)
	}
	s.RightClick(40, 25)
	if err := s.ClickText("Undo"); err != nil {
		t.Fatal(err)
	}
	if v.f.Text != "hello" {
		t.Fatalf("undo: %q", v.f.Text)
	}
	// Outside the selection moves the caret and drops it.
	s.RightClick(200, 25)
	if lo, hi := v.f.span(); lo != hi || v.f.cur != 5 {
		t.Fatalf("caret %d span %d %d", v.f.cur, lo, hi)
	}
	s.Key(scEscape)
}

func TestFieldEditMenuReadOnlyDisabled(t *testing.T) {
	s, v, d := newEditSim(t)
	v.f.Set("fixed")
	v.f.ReadOnly = true
	d.clip = "z"
	s.Frame()
	s.RightClick(40, 25)
	wantOff(t, s, map[string]bool{"Undo": true, "Cut": true, "Paste": true, "Delete": true, "Select All": false})
	s.Key(scEscape)
	s.RightClick(40, 25)
	if err := s.ClickText("Select All"); err != nil {
		t.Fatal(err)
	}
	s.RightClick(40, 25)
	wantOff(t, s, map[string]bool{"Copy": false, "Cut": true})
	if err := s.ClickText("Copy"); err != nil {
		t.Fatal(err)
	}
	if d.clip != "fixed" || v.f.Text != "fixed" {
		t.Fatalf("%q %q", d.clip, v.f.Text)
	}
	s.Key(scEscape)

	v.f.ReadOnly, v.f.Disabled = false, true
	s.RightClick(40, 25)
	if s.App().popup != nil {
		t.Fatal("disabled field has a menu")
	}
}

func TestTextAreaEditMenu(t *testing.T) {
	s, v, d := newEditSim(t)
	s.Click(100, 80)
	s.Type("one")
	d.clip = "two"
	s.RightClick(100, 80)
	wantOff(t, s, map[string]bool{"Undo": false, "Cut": true, "Paste": false, "Select All": false})
	if err := s.ClickText("Select All"); err != nil {
		t.Fatal(err)
	}
	s.RightClick(100, 80)
	wantOff(t, s, map[string]bool{"Cut": false, "Delete": false})
	if err := s.ClickText("Paste"); err != nil {
		t.Fatal(err)
	}
	if v.ta.Text() != "two" {
		t.Fatalf("paste: %q", v.ta.Text())
	}
	s.RightClick(100, 80)
	if err := s.ClickText("Undo"); err != nil {
		t.Fatal(err)
	}
	if v.ta.Text() != "one" {
		t.Fatalf("undo: %q", v.ta.Text())
	}
	s.Key(scEscape)

	v.ta.ReadOnly = true
	s.RightClick(100, 80)
	wantOff(t, s, map[string]bool{"Undo": true, "Cut": true, "Paste": true, "Delete": true, "Select All": false})
	s.Key(scEscape)
	if s.App().popup != nil {
		t.Fatal("Esc did not close")
	}
	v.ta.Disabled = true
	s.RightClick(100, 80)
	if s.App().popup != nil {
		t.Fatal("disabled area has a menu")
	}
}

func TestSelectableMenuStillCopies(t *testing.T) {
	s, _, d := newEditSim(t)
	s.RightClick(20, 186)
	if err := s.ClickText("Copy"); err != nil {
		t.Fatal(err)
	}
	if d.clip != "alpha beta" {
		t.Fatalf("clip %q", d.clip)
	}
}
