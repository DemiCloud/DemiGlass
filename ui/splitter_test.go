package ui

import "testing"

type splitView struct {
	sp   *Splitter
	area Rect
	set  bool // use area, not the default
	a, b Rect
}

func (v *splitView) Draw(c *Canvas, r Rect) {
	area := v.area
	if !v.set {
		area = Rect{r.X + 10, r.Y + 10, 280, 180}
	}
	v.a, v.b = v.sp.Draw(c, area)
}
func (v *splitView) Event(e Event) bool { return v.sp.Event(e) }

func newSplitSim(vertical bool) (*Sim, *Splitter, *splitView) {
	sp := &Splitter{Vertical: vertical}
	v := &splitView{sp: sp}
	return NewSim(Config{Root: v}, 320, 220), sp, v
}

func TestSplitterLayout(t *testing.T) {
	_, sp, v := newSplitSim(true)
	if v.a.X != 10 || v.a.W+6+v.b.W != 280 || v.b.X != v.a.X+v.a.W+6 || v.a.H != 180 || v.b.H != 180 {
		t.Fatalf("a %v b %v", v.a, v.b)
	}
	if v.a.W < 130 || v.a.W > 144 {
		t.Fatalf("default is not the middle: %v", v.a)
	}
	_, sp2, v2 := newSplitSim(false)
	_ = sp2
	if v2.a.Y != 10 || v2.a.H+6+v2.b.H != 180 || v2.b.Y != v2.a.Y+v2.a.H+6 || v2.a.W != 280 {
		t.Fatalf("horizontal a %v b %v", v2.a, v2.b)
	}
	if sp.Pos != 0 {
		t.Fatal("drawing changed Pos")
	}
}

func TestSplitterDrag(t *testing.T) {
	s, sp, v := newSplitSim(true)
	x := v.a.X + v.a.W + 3
	s.Move(x, 100)
	if s.App().win.cursor != CursorResizeH {
		t.Fatalf("cursor %v", s.App().win.cursor)
	}
	s.send(Event{Kind: EventMouseDown, X: x, Y: 100, Button: 1, Clicks: 1})
	w0 := v.a.W
	s.Move(x+40, 150)
	if v.a.W != w0+40 {
		t.Fatalf("dragged 40 right: %v", v.a)
	}
	s.Move(2000, 150)
	if v.b.W != 80 {
		t.Fatalf("clamped by MinB: %v", v.b)
	}
	s.Move(-500, 150)
	if v.a.W != 80 || sp.Pos <= 0 {
		t.Fatalf("clamped by MinA: %v pos %v", v.a, sp.Pos)
	}
	s.send(Event{Kind: EventMouseUp, X: 0, Y: 150, Button: 1})
	s.Move(200, 150)
	if v.a.W != 80 {
		t.Fatalf("moved after release: %v", v.a)
	}
	if s.App().win.cursor != CursorArrow {
		t.Fatalf("cursor off the divider: %v", s.App().win.cursor)
	}
}

func TestSplitterHorizontalDrag(t *testing.T) {
	s, _, v := newSplitSim(false)
	y := v.a.Y + v.a.H + 3
	s.Move(100, y)
	if s.App().win.cursor != CursorResizeV {
		t.Fatalf("cursor %v", s.App().win.cursor)
	}
	s.send(Event{Kind: EventMouseDown, X: 100, Y: y, Button: 1, Clicks: 1})
	h0 := v.a.H
	s.Move(100, y-5)
	if v.a.H != h0-5 {
		t.Fatalf("dragged 5 up: %v", v.a)
	}
}

func TestSplitterKeys(t *testing.T) {
	s, _, v := newSplitSim(true)
	w := v.a.W
	s.Key(scRight)
	if v.a.W != w {
		t.Fatal("keys work before the divider has focus")
	}
	s.Key(scTab)
	s.Key(scRight)
	if v.a.W != w+16 {
		t.Fatalf("right: %d -> %d", w, v.a.W)
	}
	s.Key(scLeft)
	s.Key(scLeft)
	if v.a.W != w-16 {
		t.Fatalf("left twice: %d", v.a.W)
	}
	s.Key(scUp) // wrong axis
	if v.a.W != w-16 {
		t.Fatalf("up moved a vertical divider: %d", v.a.W)
	}
	for i := 0; i < 30; i++ {
		s.Key(scLeft)
	}
	if v.a.W != 80 {
		t.Fatalf("keys past MinA: %d", v.a.W)
	}
	s.Key(scEscape)
	s.Key(scRight)
	if v.a.W != 80 {
		t.Fatal("key after Esc moved it")
	}
}

func TestSplitterHorizontalKeys(t *testing.T) {
	s, sp, v := newSplitSim(false)
	sp.MinA, sp.MinB = 40, 40
	s.Frame()
	h := v.a.H
	s.Key(scTab)
	s.Key(scDown)
	s.Key(scLeft) // wrong axis
	if v.a.H != h+16 {
		t.Fatalf("down: %d -> %d", h, v.a.H)
	}
}

func TestSplitterTiny(t *testing.T) {
	for _, vert := range []bool{true, false} {
		s, sp, v := newSplitSim(vert)
		for _, sz := range []int32{0, 1, 5, 6, 7, 100, 170} {
			v.area, v.set = Rect{10, 10, sz, sz}, true
			s.Frame()
			if v.a.W < 0 || v.a.H < 0 || v.b.W < 0 || v.b.H < 0 {
				t.Fatalf("size %d: negative pane %v %v", sz, v.a, v.b)
			}
			if vert && v.a.W+v.b.W > sz || !vert && v.a.H+v.b.H > sz {
				t.Fatalf("size %d: panes overflow %v %v", sz, v.a, v.b)
			}
		}
		s.Key(scTab)
		s.Key(scRight)
		s.Key(scDown)
		_ = sp
	}
}

func TestSplitterPosAndMins(t *testing.T) {
	_, sp, v := newSplitSim(true)
	sp.Pos, sp.MinA, sp.MinB = 0.25, 30, 30
	s2 := NewSim(Config{Root: v}, 320, 220)
	_ = s2
	if v.a.W < 60 || v.a.W > 76 {
		t.Fatalf("pos 0.25 of 274: %v", v.a)
	}
	sp.Pos = 0.01
	s2.Frame()
	if v.a.W != 30 {
		t.Fatalf("MinA 30: %v", v.a)
	}
}
