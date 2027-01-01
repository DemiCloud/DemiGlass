package main

import (
	"testing"

	"github.com/DemiCloud/DemiGlass/ui"
)

// Every field and collection in the demo has a name for screen readers.
// A tab list needs none: its tabs are named.
func TestGalleryControlsAreNamed(t *testing.T) {
	needName := map[ui.Role]bool{
		ui.RoleSlider: true, ui.RoleList: true, ui.RoleTable: true,
		ui.RoleEdit:     true,
		ui.RoleProgress: true,
	}
	for _, p := range []struct{ page, tabs int }{{0, 0}, {1, 0}, {2, 0}, {2, 1}, {2, 2}, {2, 3}, {2, 4}, {2, 5}, {2, 6}} {
		s := &gallery{}
		sim := ui.NewSim(ui.Config{Root: lazy{s}}, 1400, 900)
		s.app = sim.App()
		s.page, s.tabs.Selected = p.page, p.tabs
		sim.Nodes() // starts recording
		sim.Frame()
		for _, n := range sim.Nodes() {
			if needName[n.Role] && n.Name == "" {
				t.Errorf("page %d tab %d: %v at %v has no name", p.page, p.tabs, n.Role, n.R)
			}
		}
	}
}
