package ui

import (
	"testing"

	"golang.org/x/image/font"
)

func TestHeading(t *testing.T) {
	// A parent at x 0..200; its submenu to the right, y 0..90, from x 198.
	p := &popup{drawR: Rect{0, 0, 200, 90}, anchor: [2]int32{100, 15}}
	p.child = &popup{drawR: Rect{198, 0, 150, 90}}
	if !p.heading(150, 45) {
		t.Error("diagonal move toward the submenu should be held")
	}
	if p.heading(100, 300) {
		t.Error("a move far down and away should not be held")
	}
	if p.heading(20, 60) {
		t.Error("a move back left should not be held")
	}
	// Submenu opened leftward (near the right screen edge).
	q := &popup{drawR: Rect{400, 0, 200, 90}, anchor: [2]int32{500, 15}}
	q.child = &popup{drawR: Rect{252, 0, 150, 90}}
	if !q.heading(450, 45) {
		t.Error("leftward: diagonal move toward the submenu should be held")
	}
	if q.heading(580, 60) {
		t.Error("leftward: a move away from the submenu should not be held")
	}
}

func TestConeDiagonal(t *testing.T) {
	a := New(Config{})
	sp := newSoftPainter()
	sp.resize(640, 400)
	a.pnt, a.w, a.h, a.scale = sp, 640, 400, 1
	a.AddPage("p", nullView{})
	a.faces, a.texts = map[faceKey]font.Face{}, map[textKey]*texture{}
	items := []MenuItem{{Label: "Grid"},
		{Label: "Theme", Sub: []MenuItem{{Label: "System"}, {Label: "Dark"}, {Label: "Light"}}},
		{Label: "More", Sub: []MenuItem{{Label: "Nothing"}, {Label: "Hello"}}}}
	a.openItems(50, 60, items, nil)
	frame := func(x, y int32) { a.mx, a.my = x, y; a.render() }
	frame(1, 1)
	r := a.popup.drawR
	t.Logf("root %+v", r)
	// Theme row: second item.
	ty := r.Y + a.px(4) + a.px(30) + a.px(15)
	frame(r.X+60, ty)
	frame(r.X+62, ty)
	if a.popup.child == nil {
		t.Fatal("Theme did not open")
	}
	frame(r.X+62, ty)
	c := a.popup.child.drawR
	t.Logf("child %+v anchor %v", c, a.popup.anchor)
	// Move diagonally to the child's Light row.
	tx, tyy := c.X+40, c.Y+c.H-a.px(20)
	for s := 1; s <= 20; s++ {
		x := r.X + 62 + (tx-r.X-62)*int32(s)/20
		y := ty + (tyy-ty)*int32(s)/20
		frame(x, y)
		t.Logf("step %d (%d,%d) childOf=%d", s, x, y, a.popup.childOf)
	}
	if a.popup.childOf != 1 {
		t.Errorf("submenu switched: childOf=%d", a.popup.childOf)
	}
}

func TestConeFuzz(t *testing.T) {
	bad := 0
	for _, steps := range []int32{2, 4, 8, 30} {
		for sx := int32(60); sx < 248; sx += 20 {
			for _, ti := range []int32{0, 1, 2} {
				a := New(Config{})
				sp := newSoftPainter()
				sp.resize(640, 400)
				a.pnt, a.w, a.h, a.scale = sp, 640, 400, 1
				a.AddPage("p", nullView{})
				a.faces, a.texts = map[faceKey]font.Face{}, map[textKey]*texture{}
				a.openItems(50, 60, []MenuItem{{Label: "Grid"},
					{Label: "Theme", Sub: []MenuItem{{Label: "System"}, {Label: "Dark"}, {Label: "Light"}}},
					{Label: "More", Sub: []MenuItem{{Label: "Nothing"}, {Label: "Hello"}}}}, nil)
				frame := func(x, y int32) { a.mx, a.my = x, y; a.render() }
				frame(1, 1)
				ty := int32(109)
				for k := 0; k < 3; k++ {
					frame(sx, ty)
				}
				c := a.popup.child.drawR
				tx, tyy := c.X+40, c.Y+4+30*ti+15
				for s := int32(1); s <= steps; s++ {
					frame(sx+(tx-sx)*s/steps, ty+(tyy-ty)*s/steps)
				}
				if a.popup.childOf != 1 {
					bad++
					t.Logf("steps=%d start x=%d target=%d: childOf=%d", steps, sx, ti, a.popup.childOf)
				}
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d failing paths", bad)
	}
}

// Moving straight down to another row must switch at once.
func TestConeDeliberateSwitch(t *testing.T) {
	for _, x := range []int32{80, 160, 200, 235} {
		a := New(Config{})
		sp := newSoftPainter()
		sp.resize(640, 400)
		a.pnt, a.w, a.h, a.scale = sp, 640, 400, 1
		a.AddPage("p", nullView{})
		a.faces, a.texts = map[faceKey]font.Face{}, map[textKey]*texture{}
		a.openItems(50, 60, []MenuItem{{Label: "Grid"},
			{Label: "Theme", Sub: []MenuItem{{Label: "System"}}},
			{Label: "More", Sub: []MenuItem{{Label: "Nothing"}}}}, nil)
		frame := func(x, y int32) { a.mx, a.my = x, y; a.render() }
		frame(1, 1)
		for k := 0; k < 3; k++ {
			frame(x, 109)
		}
		for y := int32(110); y <= 140; y += 3 {
			frame(x, y)
		}
		if a.popup.childOf != 2 {
			t.Errorf("x=%d: straight down did not switch: childOf=%d", x, a.popup.childOf)
		}
	}
}

type nullView struct{}

func (nullView) Draw(*Canvas, Rect) {}
func (nullView) Event(Event) bool   { return false }
