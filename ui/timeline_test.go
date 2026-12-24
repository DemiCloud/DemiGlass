package ui

import (
	"fmt"
	"testing"
	"time"
)

type timelineView struct{ tl *Timeline }

func (v timelineView) Draw(c *Canvas, r Rect) { v.tl.Draw(c, r) }
func (v timelineView) Event(e Event) bool     { return v.tl.Event(e) }

var tlT0 = time.Date(2030, 1, 2, 3, 4, 5, 0, time.Local)

// tlEvents makes n events a second apart over two lanes.
func tlEvents(n int) []TimelineEvent {
	ev := make([]TimelineEvent, n)
	for i := range ev {
		ev[i] = TimelineEvent{
			Time:   tlT0.Add(time.Duration(i) * time.Second),
			Lane:   []string{"dns", "http"}[i%2],
			Label:  fmt.Sprintf("host%d.example.com", i),
			Detail: fmt.Sprintf("detail %d", i),
		}
	}
	return ev
}

func newTimelineSim(ev []TimelineEvent, w, h int) (*Sim, *Timeline, *[]int) {
	var picked []int
	tl := &Timeline{OnChange: func(i int) { picked = append(picked, i) }}
	tl.SetEvents(ev)
	return NewSim(Config{Root: timelineView{tl}}, w, h), tl, &picked
}

func tlDown(s *Sim, x, y int32) {
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
}
func tlUp(s *Sim, x, y int32) { s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1}) }

func TestTimelineLanesAndFit(t *testing.T) {
	s, tl, _ := newTimelineSim(tlEvents(10), 600, 300)
	if got := tl.lanes(); len(got) != 2 || got[0] != "dns" || got[1] != "http" {
		t.Fatalf("lanes %v", got)
	}
	if !s.Has("dns") || !s.Has("http") {
		t.Fatal("lane names not drawn")
	}
	if len(tl.hits) != 10 {
		t.Fatalf("10 well-spaced events, %d markers", len(tl.hits))
	}
	tl.Lanes = []string{"http"}
	s.Frame()
	if len(tl.hits) != 5 || s.Has("dns") {
		t.Fatalf("filtered to http: %d markers", len(tl.hits))
	}
}

func TestTimelineClustersAndZoom(t *testing.T) {
	var ev []TimelineEvent
	for i := range 40 { // 40 hosts within one second, then one a minute later
		ev = append(ev, TimelineEvent{Time: tlT0.Add(time.Duration(i) * 20 * time.Millisecond), Lane: "dns", Label: "h"})
	}
	ev = append(ev, TimelineEvent{Time: tlT0.Add(time.Minute), Lane: "dns", Label: "late"})
	s, tl, _ := newTimelineSim(ev, 600, 200)
	if len(tl.hits) != 2 || len(tl.hits[0].events) != 40 {
		t.Fatalf("want a 40-cluster and one marker, got %d markers", len(tl.hits))
	}
	if !s.Has("40") {
		t.Fatal("count not drawn")
	}
	h := tl.hits[0]
	s.Move(h.r.X+h.r.W/2, h.r.Y+h.r.H/2)
	tlDown(s, h.r.X+h.r.W/2, h.r.Y+h.r.H/2)
	tlUp(s, h.r.X+h.r.W/2, h.r.Y+h.r.H/2)
	if !tl.zoomed || tl.hi-tl.lo > int64(5*time.Second) {
		t.Fatalf("click on a cluster should zoom to it: span %v", time.Duration(tl.hi-tl.lo))
	}
	if len(tl.hits) < 10 {
		t.Fatalf("zoomed in, only %d markers", len(tl.hits))
	}
	tl.FitAll()
	s.Frame()
	if tl.zoomed || len(tl.hits) != 2 {
		t.Fatalf("fit all: zoomed=%v markers=%d", tl.zoomed, len(tl.hits))
	}
}

func TestTimelineWheelZoomKeepsPointer(t *testing.T) {
	s, tl, _ := newTimelineSim(tlEvents(20), 600, 200)
	x := tl.plot.X + tl.plot.W/4
	before := tl.at(x)
	span := tl.hi - tl.lo
	tlWheel(s, x, tl.plot.Y+10, 1)
	if !tl.zoomed || tl.hi-tl.lo >= span {
		t.Fatalf("wheel up should zoom in: %v -> %v", time.Duration(span), time.Duration(tl.hi-tl.lo))
	}
	if d := tl.at(x) - before; d > int64(time.Millisecond) || d < -int64(time.Millisecond) {
		t.Fatalf("time under the pointer moved by %v", time.Duration(d))
	}
	tlWheel(s, x, tl.plot.Y+10, -30)
	if lo, hi, _ := tl.extent(); tl.hi-tl.lo > (hi-lo)*10+int64(time.Second) {
		t.Fatal("zoom out is not limited")
	}
	for range 80 {
		tlWheel(s, x, tl.plot.Y+10, 3)
	}
	if tl.hi-tl.lo < tlMinSpan {
		t.Fatal("zoom in below the minimum span")
	}
}

func TestTimelineDragPans(t *testing.T) {
	s, tl, picked := newTimelineSim(tlEvents(20), 600, 200)
	tl.zoomAbout(tl.plot.X+tl.plot.W/2, 0.25)
	s.Frame()
	lo, span := tl.lo, tl.hi-tl.lo
	y := tl.plot.Y + tl.plot.H - 2 // below any marker
	tlDown(s, 300, y)
	s.Move(200, y)
	s.Move(150, y)
	tlUp(s, 150, y)
	want := int64(float64(150) / float64(tl.plot.W) * float64(span))
	if d := tl.lo - lo - want; d > 2 || d < -2 || tl.hi-tl.lo != span {
		t.Fatalf("dragging 150px left should move the view by %v, moved %v", time.Duration(want), time.Duration(tl.lo-lo))
	}
	if len(*picked) != 0 {
		t.Fatal("a drag selected something")
	}
}

func TestTimelineClickSelects(t *testing.T) {
	s, tl, picked := newTimelineSim(tlEvents(6), 600, 200)
	h := tl.hits[4] // lanes are drawn in turn: dns holds 0, 2, 4, http 1, 3, 5
	x, y := h.r.X+h.r.W/2, h.r.Y+h.r.H/2
	tlDown(s, x, y)
	tlUp(s, x, y)
	if len(*picked) != 1 || (*picked)[0] != 3 || tl.Selected() != 3 {
		t.Fatalf("picked %v selected %d", *picked, tl.Selected())
	}
	tl.Select(1)
	if tl.Selected() != 1 || len(*picked) != 2 || (*picked)[1] != 1 {
		t.Fatal("Select must call OnChange once when the selection changes")
	}
	tl.Select(-1)
	if tl.Selected() != -1 {
		t.Fatal("Select(-1) clears")
	}
	tl.Select(99)
	if tl.Selected() != -1 {
		t.Fatal("Select out of range clears")
	}
}

func TestTimelineKeys(t *testing.T) {
	s, tl, picked := newTimelineSim(tlEvents(6), 600, 200)
	s.Key(scRight)
	if len(*picked) != 0 {
		t.Fatal("keys work before the timeline has focus")
	}
	s.Key(scTab)
	s.Key(scRight)
	if tl.Selected() != 0 {
		t.Fatalf("first Right selects the first: %d", tl.Selected())
	}
	s.Key(scRight)
	s.Key(scRight)
	if tl.Selected() != 2 {
		t.Fatalf("selected %d", tl.Selected())
	}
	s.Key(scLeft)
	if tl.Selected() != 1 {
		t.Fatalf("selected %d", tl.Selected())
	}
	s.Key(scEnd)
	if tl.Selected() != 5 {
		t.Fatalf("End: %d", tl.Selected())
	}
	s.Key(scRight)
	if tl.Selected() != 5 {
		t.Fatal("Right at the end moves on")
	}
	s.Key(scHome)
	if tl.Selected() != 0 {
		t.Fatalf("Home: %d", tl.Selected())
	}
	span := tl.hi - tl.lo
	s.Type("+")
	if tl.hi-tl.lo >= span || !tl.zoomed {
		t.Fatal("+ should zoom in")
	}
	s.Type("-")
	s.Type("0")
	if tl.zoomed {
		t.Fatal("0 should fit all")
	}
}

func TestTimelineAppend(t *testing.T) {
	_, tl, _ := newTimelineSim(tlEvents(4), 600, 200)
	tl.Append(TimelineEvent{Time: tlT0.Add(10 * time.Second), Lane: "dns"})
	if tl.zoomed || len(tl.ev) != 5 {
		t.Fatal("appending to a fitted view keeps fitting")
	}
	// zoom into the start and append: the view stays
	tl.lo, tl.hi, tl.zoomed = tlT0.UnixNano(), tlT0.Add(2*time.Second).UnixNano(), true
	lo, hi := tl.lo, tl.hi
	tl.Append(TimelineEvent{Time: tlT0.Add(20 * time.Second), Lane: "dns"})
	if tl.lo != lo || tl.hi != hi {
		t.Fatal("appending moved a zoomed view")
	}
	// follow: the newest in view, so the view moves along
	tl.Follow = true
	tl.lo, tl.hi = tlT0.Add(10*time.Second).UnixNano(), tlT0.Add(21*time.Second).UnixNano()
	tl.Append(TimelineEvent{Time: tlT0.Add(30 * time.Second), Lane: "dns"})
	if end := tlT0.Add(30 * time.Second).UnixNano(); tl.hi < end || tl.hi-tl.lo != int64(11*time.Second) {
		t.Fatalf("follow: view %v..%v", tl.lo, tl.hi)
	}
	// follow pauses once the user scrolled away from the newest event
	tl.lo, tl.hi = tlT0.UnixNano(), tlT0.Add(2*time.Second).UnixNano()
	lo, hi = tl.lo, tl.hi
	tl.Append(TimelineEvent{Time: tlT0.Add(40 * time.Second), Lane: "dns"})
	if tl.lo != lo || tl.hi != hi {
		t.Fatal("follow moved a view that was not at the newest event")
	}
	// out-of-order appends are sorted in
	if tl.ev[tl.ord[len(tl.ord)-1]].Time != tlT0.Add(40*time.Second) {
		t.Fatal("not sorted")
	}
}

func TestTimelineLaneColor(t *testing.T) {
	_, tl, _ := newTimelineSim(tlEvents(2), 600, 200)
	if tl.laneColor("dns", 0) == tl.laneColor("http", 1) {
		t.Fatal("derived colours should differ per lane")
	}
	red := RGBA{255, 0, 0, 255}
	tl.LaneColor = func(l string) RGBA {
		if l == "dns" {
			return red
		}
		return RGBA{}
	}
	if tl.laneColor("dns", 0) != red || tl.laneColor("http", 1) != tlPalette[1] {
		t.Fatal("LaneColor not used, or zero alpha not falling back")
	}
}

func TestTimelineA11y(t *testing.T) {
	s, tl, _ := newTimelineSim(tlEvents(4), 600, 200)
	n, ok := s.FindNode(RoleText, "Timeline")
	if !ok || n.Value == "" {
		t.Fatalf("no timeline node:\n%s", s.Tree())
	}
	items := 0
	for _, n := range s.Nodes() {
		if n.Role == RoleListItem {
			items++
		}
	}
	if items != 4 {
		t.Fatalf("want 4 list items, got %d", items)
	}
	var item Node
	for _, n := range s.Nodes() {
		if n.Role == RoleListItem && n.Describe == "detail 2" {
			item = n
		}
	}
	if item.Invoke == nil {
		t.Fatalf("no invokable item with detail:\n%s", s.Tree())
	}
	item.Invoke()
	s.Frame()
	if tl.Selected() != 2 {
		t.Fatalf("invoke selected %d", tl.Selected())
	}
	found := false
	for _, n := range s.Nodes() {
		if n.Role == RoleListItem && n.Selected {
			found = true
		}
	}
	if !found {
		t.Fatal("selected item not reported")
	}
}

func TestTimelineSizesAndEmpty(t *testing.T) {
	for _, sz := range [][2]int{{1, 1}, {20, 20}, {80, 40}, {300, 100}, {4000, 3000}} {
		s, tl, _ := newTimelineSim(tlEvents(50), sz[0], sz[1])
		s.Frame()
		tlWheel(s, tl.plot.X, tl.plot.Y, 1)
		s.Resize(sz[0]+7, sz[1]+3)
	}
	s, tl, _ := newTimelineSim(nil, 300, 100)
	s.Frame()
	if !s.Has("No events") {
		t.Fatal("empty timeline should say so")
	}
	s.Key(scTab)
	s.Key(scRight)
	tlWheel(s, 50, 50, 1)
	tl.Append(TimelineEvent{Time: tlT0, Lane: "a"})
	s.Frame()
	if len(tl.hits) != 1 {
		t.Fatalf("one event, %d markers", len(tl.hits))
	}
}

func TestTimelineAxisTicks(t *testing.T) {
	s, tl, _ := newTimelineSim(tlEvents(61), 800, 200)
	if !s.Has("03:04:30") && !s.Has("03:04:20") && !s.Has("03:04:40") {
		t.Fatalf("no readable tick labels:\n%s", s.Dump())
	}
	tl.zoomTo(tlT0.UnixNano(), tlT0.Add(300*time.Millisecond).UnixNano())
	s.Frame()
	if !s.Has("03:04:05.100") && !s.Has("03:04:05.200") {
		t.Fatalf("no millisecond ticks:\n%s", s.Dump())
	}
}

func TestTimelineTooltip(t *testing.T) {
	s, tl, _ := newTimelineSim(tlEvents(4), 600, 200)
	h := tl.hits[1]
	s.Move(h.r.X+h.r.W/2, h.r.Y+h.r.H/2)
	s.Advance(time.Second)
	if !s.Has("detail 2") {
		t.Fatalf("no tooltip:\n%s", s.Dump())
	}
}

func FuzzTimeline(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8}, uint8(10))
	f.Fuzz(func(t *testing.T, ops []byte, n uint8) {
		ev := tlEvents(int(n))
		s, tl, _ := newTimelineSim(ev, 300, 150)
		for i := 0; i+1 < len(ops); i += 2 {
			x := int32(ops[i+1]) * 2
			switch ops[i] % 8 {
			case 0:
				tlWheel(s, x, 40, int32(ops[i+1]%7)-3)
			case 1:
				tlDown(s, x, 60)
			case 2:
				s.Move(x, 60)
			case 3:
				tlUp(s, x, 60)
			case 4:
				s.Key([]int32{scLeft, scRight, scHome, scEnd, scTab}[ops[i+1]%5])
			case 5:
				tl.Append(TimelineEvent{Time: tlT0.Add(time.Duration(ops[i+1]) * time.Second), Lane: "x"})
			case 6:
				s.Type([]string{"+", "-", "0", "q"}[ops[i+1]%4])
			case 7:
				s.Resize(int(ops[i+1])+1, int(ops[i])+1)
			}
			s.Frame()
			if tl.hi <= tl.lo && len(tl.ord) > 0 {
				t.Fatalf("empty view %d..%d zoomed=%v ord=%d", tl.lo, tl.hi, tl.zoomed, len(tl.ord))
			}
			if sel := tl.Selected(); sel < -1 || sel >= len(tl.ev) {
				t.Fatalf("selection %d of %d", sel, len(tl.ev))
			}
		}
	})
}

// tlWheel moves the pointer first: the wheel acts where the pointer is.
func tlWheel(s *Sim, x, y, w int32) {
	s.Move(x, y)
	s.send(Event{Kind: EventWheel, Wheel: w})
}

func BenchmarkTimelineDraw5000(b *testing.B) {
	s, _, _ := newTimelineSim(tlEvents(5000), 1200, 600)
	b.ResetTimer()
	for range b.N {
		s.Frame()
	}
}

func TestTimelineZeroTimeAndSameTime(t *testing.T) {
	ev := tlEvents(10)
	ev = append(ev, TimelineEvent{Lane: "dns", Label: "undated"})
	s, _, _ := newTimelineSim(ev, 800, 200)
	if !s.Has("03:04:") {
		t.Fatalf("a zero-time event broke the axis:\n%s", s.Dump())
	}
	same := make([]TimelineEvent, 100)
	for i := range same {
		same[i] = TimelineEvent{Time: tlT0, Lane: []string{"Service", "mDNS"}[i%2], Label: "x"}
	}
	s, _, _ = newTimelineSim(same, 800, 200)
	if !s.Has("Service") || !s.Has("mDNS") || !s.Has("03:04:05") {
		t.Fatalf("events sharing one time did not draw:\n%s", s.Dump())
	}
}

// The lanes, axis and markers are painted, not only recorded as drawn: the
// border once repainted the inside with the surface colour.
func TestTimelinePaintsInside(t *testing.T) {
	var ev []TimelineEvent
	for i := 0; i < 20; i++ {
		ev = append(ev, TimelineEvent{Time: tlT0, Lane: []string{"Service", "mDNS"}[i%2], Label: "host"})
	}
	s, _, _ := newTimelineSim(ev, 600, 236)
	s.Frame()
	img, sf := s.Image(), s.a.theme.Surface
	n := 0
	for y := 3; y < 233; y++ {
		for x := 3; x < 597; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if uint8(r>>8) != sf.R || uint8(g>>8) != sf.G || uint8(b>>8) != sf.B {
				n++
			}
		}
	}
	if n < 200 {
		t.Fatalf("%d pixels inside the border differ from the surface: the body is not painted", n)
	}
}

func TestTimelineMarkerSize(t *testing.T) {
	_, def, _ := newTimelineSim(tlEvents(10), 600, 300)
	_, small, _ := newTimelineSim(tlEvents(10), 600, 300)
	small.MarkerSize = 10
	s := NewSim(Config{Root: timelineView{small}}, 600, 300)
	s.Frame()
	if len(small.hits) != 10 || len(def.hits) != 10 {
		t.Fatalf("markers: default %d, small %d", len(def.hits), len(small.hits))
	}
	d, m := def.hits[0].r, small.hits[0].r
	if m.W != 10 || m.H != 10 {
		t.Fatalf("MarkerSize 10 drew a %dx%d marker", m.W, m.H)
	}
	if d.H <= m.H {
		t.Fatalf("default marker %d is not larger than the 10dp one %d", d.H, m.H)
	}
	var y0, y1 int32 = -1, -1
	for _, h := range small.hits {
		if h.r.Y != small.hits[0].r.Y {
			y1 = h.r.Y
			break
		}
	}
	y0 = small.hits[0].r.Y
	var dy int32 = -1
	for _, h := range def.hits {
		if h.r.Y != d.Y {
			dy = h.r.Y - d.Y
			break
		}
	}
	if y1 < 0 || dy < 0 || abs32(y1-y0) >= abs32(dy) {
		t.Fatalf("lane pitch with MarkerSize %d, default %d: lanes did not shrink", y1-y0, dy)
	}
}
