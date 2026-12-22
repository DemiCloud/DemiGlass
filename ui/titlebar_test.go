package ui

import (
	"image"
	"testing"
)

type titleBarView struct{ tb *TitleBar }

func (v *titleBarView) Draw(c *Canvas, r Rect) { v.tb.Draw(c, Rect{r.X, r.Y, r.W, c.RowHeight()}) }
func (v *titleBarView) Event(e Event) bool     { return v.tb.Menu.Event(e) }

func TestTitleBarHitTest(t *testing.T) {
	tb := &TitleBar{
		Icon: image.NewNRGBA(image.Rect(0, 0, 16, 16)),
		Menu: &MenuBar{Menus: []Menu{{Label: "&File"}, {Label: "&View"}}},
	}
	s := NewSim(Config{Root: &titleBarView{tb}, Borderless: true, HitTest: tb.HitTest}, 600, 300)
	s.Frame()
	h := tb.bar.H
	if tb.menuX1 <= tb.menuX0 || tb.capX <= tb.menuX1 {
		t.Fatalf("regions out of order: menu %d-%d, buttons from %d", tb.menuX0, tb.menuX1, tb.capX)
	}
	for _, c := range []struct {
		name string
		x, y int32
		want int
	}{
		{"icon", tb.menuX0 - 2, h / 2, HitDrag},
		{"menu label", tb.menuX0 + 4, h / 2, HitNormal},
		{"empty space", (tb.menuX1 + tb.capX) / 2, h / 2, HitDrag},
		{"caption buttons", tb.capX + 4, h / 2, HitNormal},
		{"below the bar", (tb.menuX1 + tb.capX) / 2, h + 20, HitNormal},
	} {
		if got := tb.HitTest(c.x, c.y); got != c.want {
			t.Errorf("%s: HitTest(%d,%d) = %d, want %d", c.name, c.x, c.y, got, c.want)
		}
	}
}
