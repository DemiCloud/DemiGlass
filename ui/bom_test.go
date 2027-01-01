package ui

import (
	"fmt"
	"strings"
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

// Long names and versions never run into each other, wide window or narrow.
func TestBillOfMaterialsLongVersion(t *testing.T) {
	name, ver := "github.com/golang/freetype", "v0.0.0-20170609003504-e2365dfdc4a0"
	for _, width := range []int{900, 320} {
		s := NewSim(Config{Root: multiView{&MultiCombo{Disabled: true}}}, width, 500)
		s.App().BillOfMaterials([]Component{{Name: name, Version: ver, URL: "https://example.com/m"}})
		s.Frame()
		link, ok := s.FindNode(RoleLink, name) // the node keeps the full name
		if !ok {
			t.Fatal(width, "no link")
		}
		var v Seen
		for _, x := range s.Texts() {
			if strings.HasPrefix(x.Text, "v0.0") {
				v = x
			}
		}
		if v.Text == "" || link.R.X+link.R.W > v.Rect.X {
			t.Errorf("%d: link %v runs into version %q %v", width, link.R, v.Text, v.Rect)
		}
		if width == 900 && (v.Text != ver || !s.Has(name)) {
			t.Errorf("a wide window shortened %q", v.Text)
		}
	}
}
