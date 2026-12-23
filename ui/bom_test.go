package ui

import (
	"fmt"
	"testing"
)

func bomParts(n int) []Component {
	var p []Component
	for i := 0; i < n; i++ {
		p = append(p, Component{Name: fmt.Sprintf("module%02d", i), Version: fmt.Sprintf("v1.%d.0", i), URL: "https://example.com/m"})
	}
	p[1].Missing = true
	return p
}

func TestBillOfMaterialsScrolls(t *testing.T) {
	s := NewSim(Config{Root: multiView{&MultiCombo{Disabled: true}}}, 600, 500)
	s.App().BillOfMaterials(bomParts(30))
	s.Frame()
	if !s.Has("Software Bill of Materials") || !s.Has("module00") || !s.Has("v1.0.0") || !s.Has("missing") {
		t.Fatal("first rows, title or missing marker not shown")
	}
	if s.Has("module29") {
		t.Fatal("rows past the window shown")
	}
	s.Key(scEnd)
	s.Frame()
	if !s.Has("module29") || s.Has("module00") {
		t.Fatal("End did not scroll to the last rows")
	}
	s.Key(scPageUp)
	s.Frame()
	if s.Has("module29") {
		t.Fatal("PageUp did not scroll back")
	}
}

func TestBomText(t *testing.T) {
	got := bomText([]Component{{Name: "a", Version: "1"}, {Name: "b", Missing: true}, {Name: "c"}})
	if want := "a 1\nb missing\nc\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
