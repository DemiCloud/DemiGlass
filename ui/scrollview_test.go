package ui

import "testing"

// svView draws ten 40px rows into a 100px viewport; clicks[i] counts row i.
type svView struct {
	sv     *ScrollView
	clicks *[10]int
}

func (v svView) Draw(c *Canvas, r Rect) {
	cr := v.sv.Draw(c, Rect{r.X + 10, r.Y + 10, 200, 100})
	for i := range 10 {
		row := Rect{cr.X, cr.Y + int32(i)*40, cr.W, 40}
		c.OnClick(row, func(bool) { v.clicks[i]++ })
		c.Text(itoa(i), row.X+4, row.Y+10, 13, false, c.Theme().Text)
	}
	v.sv.End(c)
}
func (v svView) Event(e Event) bool { return v.sv.Event(e) }

func newSVSim() (*Sim, *ScrollView, *[10]int) {
	var clicks [10]int
	sv := &ScrollView{ContentH: 400}
	return NewSim(Config{Root: svView{sv, &clicks}}, 300, 300), sv, &clicks
}

func TestScrollViewClipsClicks(t *testing.T) {
	s, sv, clicks := newSVSim()
	s.Click(50, 30)  // row 0
	s.Click(50, 150) // below the viewport: row 3 is there but clipped away
	s.Click(50, 250)
	if clicks[0] != 1 || clicks[3] != 0 || clicks[5] != 0 {
		t.Fatalf("clicks %v", *clicks)
	}
	s.Click(50, 105) // row 2 (80..120) is half in view
	if clicks[2] != 1 {
		t.Fatalf("partly visible row: %v", *clicks)
	}
	s.send(Event{Kind: EventWheel, Wheel: -2})
	if sv.Top != 96 {
		t.Fatalf("wheel: top %d", sv.Top)
	}
	s.Click(50, 105) // content y 96+95 = 191 is row 4
	if clicks[4] != 1 {
		t.Fatalf("after scrolling: %v", *clicks)
	}
}

func TestScrollViewWheelAndKeys(t *testing.T) {
	s, sv, _ := newSVSim()
	s.Move(250, 250)
	s.send(Event{Kind: EventWheel, Wheel: -1}) // outside the viewport
	if sv.Top != 0 {
		t.Fatal("wheel outside scrolled")
	}
	s.Move(50, 50)
	s.send(Event{Kind: EventWheel, Wheel: -100})
	if sv.Top != 300 {
		t.Fatalf("wheel clamps to the end: %d", sv.Top)
	}
	s.send(Event{Kind: EventWheel, Wheel: 100})
	if sv.Top != 0 {
		t.Fatalf("wheel clamps to the start: %d", sv.Top)
	}
	s.Key(scPageDown)
	if sv.Top != 0 {
		t.Fatal("keys work before the view has focus")
	}
	s.Key(scTab)
	s.Key(scPageDown)
	if sv.Top != 90 {
		t.Fatalf("page down: %d", sv.Top)
	}
	s.Key(scEnd)
	if sv.Top != 300 {
		t.Fatalf("end: %d", sv.Top)
	}
	s.Key(scUp)
	if sv.Top != 260 {
		t.Fatalf("up: %d", sv.Top)
	}
	s.Key(scHome)
	if sv.Top != 0 {
		t.Fatalf("home: %d", sv.Top)
	}
}

func TestScrollViewScrollTo(t *testing.T) {
	_, sv, _ := newSVSim()
	sv.ScrollTo(250, 40) // below: its bottom edge lines up with the viewport's
	if sv.Top != 190 {
		t.Fatalf("below: %d", sv.Top)
	}
	sv.ScrollTo(100, 40) // above
	if sv.Top != 100 {
		t.Fatalf("above: %d", sv.Top)
	}
	sv.ScrollTo(120, 40) // already inside
	if sv.Top != 100 {
		t.Fatalf("inside: %d", sv.Top)
	}
	sv.ScrollTo(390, 40) // past the end
	if sv.Top != 300 {
		t.Fatalf("clamped: %d", sv.Top)
	}
}

func TestScrollViewShortContent(t *testing.T) {
	s, sv, _ := newSVSim()
	sv.ContentH = 50
	sv.Top = 20
	s.Frame()
	if sv.Top != 0 {
		t.Fatalf("top %d with content that fits", sv.Top)
	}
}
