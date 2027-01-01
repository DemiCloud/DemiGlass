//go:build linux

package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestSNIPixmapsARGB(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 1, G: 2, B: 3, A: 4})
	p := sniPixmaps(img)
	if len(p) != 1 || p[0].W != 1 || p[0].H != 1 {
		t.Fatalf("pixmaps = %+v", p)
	}
	if got := p[0].Pix; got[0] != 4 || got[1] != 1 || got[2] != 2 || got[3] != 3 {
		t.Fatalf("pix = %v, want ARGB 4 1 2 3", got)
	}
	if len(sniPixmaps(image.NewNRGBA(image.Rectangle{}))) != 0 {
		t.Fatal("empty image should give no pixmap")
	}
}

func TestSNIMenu(t *testing.T) {
	var done []string
	s := &sni{post: func(f func()) { f() }}
	s.t = &Tray{Menu: []MenuItem{
		{Label: "One", Do: func() { done = append(done, "one") }},
		{Separator: true},
		{Label: "Sub", Sub: []MenuItem{{Label: "Deep", Checked: true, Do: func() { done = append(done, "deep") }}}},
	}}
	m := dbusMenu{s}
	_, root, err := m.GetLayout(0, -1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(root.Children) != 3 || len(s.flat) != 4 {
		t.Fatalf("children %d, flat %d; want 3 and 4", len(root.Children), len(s.flat))
	}
	lay := root.Children[2].Value().(dmLayout)
	if lay.ID != 3 || len(lay.Children) != 1 {
		t.Fatalf("submenu = %+v", lay)
	}
	deep := lay.Children[0].Value().(dmLayout)
	if deep.ID != 4 || deep.Props["toggle-state"].Value().(int32) != 1 {
		t.Fatalf("deep = %+v", deep)
	}
	_ = m.Event(1, "clicked", dbus.Variant{}, 0)
	_ = m.Event(4, "clicked", dbus.Variant{}, 0)
	_ = m.Event(4, "hovered", dbus.Variant{}, 0)
	_ = m.Event(99, "clicked", dbus.Variant{}, 0)
	if len(done) != 2 || done[0] != "one" || done[1] != "deep" {
		t.Fatalf("done = %v", done)
	}
}
