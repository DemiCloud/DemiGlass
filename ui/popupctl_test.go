package ui

import "testing"

func TestPopupControl(t *testing.T) {
	root := &menuHost{items: []MenuItem{
		{Label: "Plain"},
		{Label: "More", Sub: []MenuItem{{Label: "Inner"}}},
	}}
	s := NewSim(Config{Root: root}, 400, 300)
	a := s.App()
	if a.PopupOpen() || a.OpenSubmenu(0) {
		t.Fatal("nothing should be open yet")
	}
	a.openItems(20, 20, root.items, nil)
	s.Frame()
	if !a.PopupOpen() {
		t.Fatal("PopupOpen false with a menu open")
	}
	if a.OpenSubmenu(5) || a.OpenSubmenu(-1) {
		t.Error("out of range item opened a submenu")
	}
	if !a.OpenSubmenu(1) {
		t.Fatal("OpenSubmenu(1) refused")
	}
	s.Frame()
	s.Frame()
	if a.popup.child == nil || a.popup.childOf != 1 {
		t.Fatalf("submenu not open: child %v childOf %d", a.popup.child, a.popup.childOf)
	}
	a.ClosePopup()
	s.Frame()
	if a.PopupOpen() {
		t.Error("ClosePopup left the popup open")
	}
	a.ClosePopup() // closing nothing is harmless
}
