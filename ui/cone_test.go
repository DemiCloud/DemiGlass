package ui

import (
	"testing"
	"time"

	"golang.org/x/image/font"
)

func TestAim(t *testing.T) {
	// A parent at x 0..200; its submenu to the right, y 0..90, from x 198.
	mk := func(parent, child Rect, prev, cur [2]int32) *popup {
		return &popup{drawR: parent, child: &popup{drawR: child}, origin: prev, last: cur, moved: time.Now()}
	}
	p := mk(Rect{0, 0, 200, 90}, Rect{198, 0, 150, 90}, [2]int32{100, 15}, [2]int32{130, 35})
	if !p.aim() {
		t.Error("diagonal move toward the submenu should be aimed")
	}
	if mk(p.drawR, p.child.drawR, [2]int32{100, 15}, [2]int32{100, 45}).aim() {
		t.Error("straight down is not aimed")
	}
	if mk(p.drawR, p.child.drawR, [2]int32{130, 35}, [2]int32{100, 15}).aim() {
		t.Error("moving back left is not aimed")
	}
	p.moved = time.Now().Add(-time.Second)
	if p.aim() {
		t.Error("a stopped pointer is not aimed")
	}
	// Submenu opened leftward (near the right screen edge).
	q := mk(Rect{400, 0, 200, 90}, Rect{252, 0, 150, 90}, [2]int32{500, 15}, [2]int32{470, 35})
	if !q.aim() {
		t.Error("leftward: diagonal move toward the submenu should be aimed")
	}
	if mk(q.drawR, q.child.drawR, [2]int32{470, 35}, [2]int32{500, 15}).aim() {
		t.Error("leftward: a move away is not aimed")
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
	a.popup.moved = time.Now().Add(-time.Second)
	c := a.popup.child.drawR
	t.Logf("child %+v", c)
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
	for _, steps := range []int32{2, 4, 8, 30, 80} {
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
				a.popup.moved = time.Now().Add(-time.Second) // it rested on Theme
				a.popup.holdAt = time.Now().Add(-time.Hour)  // left over from an earlier move
				c := a.popup.child.drawR
				tx, tyy := c.X+40, c.Y+4+30*ti+15
				for s := int32(1); s <= steps; s++ {
					frame(sx+(tx-sx)*s/steps+(s*7)%3-1, ty+(tyy-ty)*s/steps+(s*5)%3-1) // a real mouse is jittery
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
