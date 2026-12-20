package ui

import "testing"

func TestFocusStateTabAndActivate(t *testing.T) {
	var hit string
	f := focusState{stops: []tabStop{
		{key: "a", fn: func() { hit = "a" }},
		{key: "b", fn: func() { hit = "b" }},
	}}
	if moved, _ := f.key(scTab, false, false, false); !moved || f.focusKey != "a" {
		t.Fatalf("tab: %v", f.focusKey)
	}
	if moved, _ := f.key(scTab, false, false, true); !moved || f.focusKey != "b" {
		t.Fatalf("shift+tab wraps: %v", f.focusKey)
	}
	_, fn := f.key(scSpace, false, false, false)
	if fn == nil {
		t.Fatal("space has no action")
	}
	fn()
	if hit != "b" {
		t.Fatalf("hit %q", hit)
	}
	if moved, _ := f.key(scEscape, false, false, false); !moved || f.focusKey != nil {
		t.Fatal("escape keeps focus")
	}
	if moved, fn := f.key(scTab, true, false, false); moved || fn != nil {
		t.Fatal("ctrl+tab is not ours")
	}
}
