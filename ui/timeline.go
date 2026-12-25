package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TimelineEvent is one event on a Timeline: when it happened, which lane it
// belongs to, a short label (a host, say) and the longer detail shown in its
// tooltip.
type TimelineEvent struct {
	Time   time.Time
	Lane   string
	Label  string
	Detail string
}

// Timeline shows events as markers on lanes (one per Lane value) over a
// shared time axis. Markers that would overlap collapse into one marker with
// a count; zooming in splits them again.
//
// Call Draw from the View's Draw and Event from its Event. The wheel zooms
// about the pointer, Shift+wheel and dragging pan, and clicking a count
// marker zooms to the events it holds. Once it has the keyboard, Left and
// Right select the previous and next event, Home and End the first and last,
// + and - zoom, and 0 fits all events.
//
// Events with a zero Time have no place on the axis and are not shown.
//
// Until the user zooms or pans, the view fits all events, also as they are
// appended. After that the view stays put, except with Follow set: then
// appended events scroll into view as long as the newest event was in view
// before. Scrolling or zooming away from the newest event pauses following
// until it is back in view.
type Timeline struct {
	// Lanes are the lanes shown, top to bottom; events of other lanes are not
	// shown. When empty, every lane of the events is shown, in order of first
	// appearance.
	Lanes []string
	// LaneColor gives a lane's marker colour; nil, or a zero alpha, derives one
	// from the lane's place in the list.
	LaneColor func(lane string) RGBA
	// MarkerSize is the marker diameter in dp. Zero fits the markers to the
	// lane height. A smaller size also makes the lanes shorter and lets
	// markers sit closer before they collapse into a count.
	MarkerSize float64
	// Follow keeps the newest event in view as events are appended.
	Follow bool
	// OnChange is called when the selection changes, by the user or Select: i is
	// its index in the slice given to SetEvents and Append, or -1 for none.
	OnChange func(i int)

	ev     []TimelineEvent
	ord    []int            // indexes into ev, by time
	byLane map[string][]int // per lane, indexes into ev, by time
	auto   []string         // lanes of the events, in order of first appearance
	sel    int              // selected index into ev, -1 none (valid only once set)
	selSet bool

	lo, hi  int64 // the visible span, Unix nanoseconds
	zoomed  bool  // the user changed the view: stop fitting
	app     *App
	rect    Rect
	plot    Rect
	hits    []tlHit
	focused bool
	kbOn    bool
	down    bool
	dragged bool
	downX   int32
	downLo  int64
	downHi  int64
	downHit int // index into hits, -1 none
}

// tlHit is a marker as drawn: a single event or a cluster of several.
type tlHit struct {
	r      Rect
	events []int // indexes into ev, by time
	t0, t1 int64
}

// SetEvents replaces the events. The selection is cleared (call Select after
// to set it again, as indexes change) and the view is kept unless the user
// has not zoomed or panned, in which case it fits the new events.
func (t *Timeline) SetEvents(ev []TimelineEvent) {
	t.ev = ev
	t.sel, t.selSet = -1, false
	t.rebuild()
	t.touch()
}

// Append adds events at the end of the slice. See Follow for what happens to
// the view.
func (t *Timeline) Append(ev ...TimelineEvent) {
	if len(ev) == 0 {
		return
	}
	atEnd := true
	if t.zoomed && len(t.ord) > 0 {
		last := t.ev[t.ord[len(t.ord)-1]].Time.UnixNano()
		atEnd = last >= t.lo && last <= t.hi
	}
	t.ev = append(t.ev, ev...)
	t.rebuild()
	if t.zoomed && t.Follow && atEnd && len(t.ord) > 0 {
		if end := t.ev[t.ord[len(t.ord)-1]].Time.UnixNano(); end > t.hi {
			span := t.hi - t.lo
			t.hi = end + span/50
			t.lo = t.hi - span
		}
	}
	t.touch()
}

// Select selects event i, an index into the events, or none for -1, and
// scrolls it into view. It calls OnChange if the selection changed.
func (t *Timeline) Select(i int) {
	was := t.Selected()
	if i < 0 || i >= len(t.ev) {
		t.sel, t.selSet = -1, false
	} else {
		t.sel, t.selSet = i, true
		t.reveal(i)
	}
	t.touch()
	if t.Selected() != was && t.OnChange != nil {
		t.OnChange(t.Selected())
	}
}

// Selected is the selected event's index, or -1.
func (t *Timeline) Selected() int {
	if !t.selSet {
		return -1
	}
	return t.sel
}

// FitAll zooms to show every event shown and fits again as events arrive.
func (t *Timeline) FitAll() {
	t.zoomed = false
	t.touch()
}

func (t *Timeline) touch() {
	if t.app != nil {
		t.app.dirty = true
	}
}

// rebuild sorts the events by time and groups them by lane.
func (t *Timeline) rebuild() {
	t.ord = t.ord[:0]
	for i := range t.ev {
		if t.ev[i].Time.IsZero() { // UnixNano is undefined there and would wreck the axis
			continue
		}
		t.ord = append(t.ord, i)
	}
	slices.SortStableFunc(t.ord, func(a, b int) int { return t.ev[a].Time.Compare(t.ev[b].Time) })
	t.byLane = map[string][]int{}
	t.auto = t.auto[:0]
	for _, i := range t.ord {
		l := t.ev[i].Lane
		if _, ok := t.byLane[l]; !ok {
			t.auto = append(t.auto, l)
		}
		t.byLane[l] = append(t.byLane[l], i)
	}
}

// lanes is the lanes shown.
func (t *Timeline) lanes() []string {
	if len(t.Lanes) > 0 {
		return t.Lanes
	}
	return t.auto
}

// extent is the span of the events in the lanes shown; ok is false if none.
func (t *Timeline) extent() (lo, hi int64, ok bool) {
	lo, hi = math.MaxInt64, math.MinInt64
	for _, l := range t.lanes() {
		s := t.byLane[l]
		if len(s) == 0 {
			continue
		}
		lo = min(lo, t.ev[s[0]].Time.UnixNano())
		hi = max(hi, t.ev[s[len(s)-1]].Time.UnixNano())
		ok = true
	}
	return
}

// fit sets the view to the events with a small margin.
func (t *Timeline) fit() {
	lo, hi, ok := t.extent()
	if !ok {
		now := time.Now().UnixNano()
		t.lo, t.hi = now-int64(time.Minute), now
		return
	}
	span := max(hi-lo, int64(time.Millisecond))
	pad := span / 20
	t.lo, t.hi = lo-pad, lo+span+pad
}

// reveal scrolls event i into the view if it is outside.
func (t *Timeline) reveal(i int) {
	if !t.zoomed {
		return
	}
	at := t.ev[i].Time.UnixNano()
	if at >= t.lo && at <= t.hi {
		return
	}
	half := (t.hi - t.lo) / 2
	t.lo, t.hi = at-half, at+half
}

const (
	tlMinSpan = int64(time.Millisecond)
	tlGap     = 12 // pixels two markers need between their centres
)

// x is the pixel of time ns.
func (t *Timeline) x(ns int64) float64 {
	return float64(t.plot.X) + float64(ns-t.lo)/float64(t.hi-t.lo)*float64(t.plot.W)
}

// at is the time at pixel x.
func (t *Timeline) at(x int32) int64 {
	return t.lo + int64(float64(x-t.plot.X)/float64(t.plot.W)*float64(t.hi-t.lo))
}

// zoomAbout scales the span by f (below 1 zooms in) keeping the time under
// pixel x where it is.
func (t *Timeline) zoomAbout(x int32, f float64) {
	if t.plot.W <= 0 || t.hi <= t.lo || len(t.ord) == 0 {
		return
	}
	span := float64(t.hi - t.lo)
	ext := float64(time.Hour * 24 * 365)
	if lo, hi, ok := t.extent(); ok {
		ext = float64(hi-lo)*10 + float64(time.Second)
	}
	ns := min(max(span*f, float64(tlMinSpan)), ext)
	frac := float64(x-t.plot.X) / float64(t.plot.W)
	frac = min(max(frac, 0), 1)
	anchor := float64(t.lo) + frac*span
	t.lo = int64(anchor - frac*ns)
	t.hi = t.lo + int64(ns)
	t.zoomed = true
	t.touch()
}

// panBy moves the view by ns.
func (t *Timeline) panBy(ns int64) {
	if t.hi <= t.lo || len(t.ord) == 0 {
		return
	}
	t.lo += ns
	t.hi += ns
	t.zoomed = true
	t.touch()
}

var tlPalette = []RGBA{
	{66, 133, 244, 255}, {234, 134, 33, 255}, {52, 168, 83, 255}, {219, 68, 120, 255},
	{154, 100, 220, 255}, {0, 172, 193, 255}, {200, 180, 40, 255}, {140, 140, 150, 255},
}

func (t *Timeline) laneColor(lane string, i int) RGBA {
	if t.LaneColor != nil {
		if c := t.LaneColor(lane); c.A != 0 {
			return c
		}
	}
	return tlPalette[i%len(tlPalette)]
}

// Draw draws the timeline filling r.
func (t *Timeline) Draw(c *Canvas, r Rect) {
	a := c.a
	t.app = a
	th := a.theme
	t.rect = r
	on := a.stop(t, r, nil, nil)
	if on {
		t.focused = true
	} else if t.kbOn {
		t.focused = false
	}
	t.kbOn = on
	t.hits = t.hits[:0]

	size := 13.0
	lineH := c.LineHeight(size, false)
	axisH := lineH + c.Px(6)
	lanes := t.lanes()
	gutter := int32(0)
	for _, l := range lanes {
		gutter = max(gutter, c.TextWidth(l, size, false))
	}
	gutter = min(gutter+c.Px(12), r.W/3)
	t.plot = Rect{r.X + gutter, r.Y + axisH, r.W - gutter, r.H - axisH}
	c.Fill(r, th.Surface)

	if len(lanes) > 0 && !t.zoomed {
		t.fit()
	}
	if len(lanes) == 0 || t.plot.W < 8 || t.plot.H < 4 {
		c.Text("No events", r.X+c.Px(8), r.Y+c.Px(6), size, false, th.Muted)
		a.note(Node{Role: RoleText, Name: "Timeline", Value: "no events", R: r, Focused: on})
		return
	}
	t.drawAxis(c, size, lineH)

	laneH := c.RowHeight()
	if t.MarkerSize > 0 {
		laneH = min(laneH, max(c.Px(t.MarkerSize)+c.Px(8), lineH+c.Px(4)))
	}
	laneH = min(laneH, t.plot.H/int32(len(lanes)))
	laneH = max(laneH, 1)
	shown := 0
	for li, lane := range lanes {
		ly := t.plot.Y + int32(li)*laneH
		if ly+laneH > r.Y+r.H {
			break
		}
		if li%2 == 1 {
			c.Fill(Rect{r.X, ly, r.W, laneH}, th.Stripe.orSurface(th.Surface))
		}
		c.PushClip(Rect{r.X, ly, gutter, laneH})
		c.Text(lane, r.X+c.Px(6), ly+(laneH-lineH)/2, size, false, th.Muted)
		c.PopClip()
		c.PushClip(t.plot)
		shown += t.drawLane(c, lane, li, ly, laneH, size)
		c.PopClip()
	}
	tlFrame(c, r, 1, th.ControlLine.orSurface(th.Line))
	if on {
		tlFrame(c, r, c.Px(2), th.Accent)
	}

	if mx, my := c.Mouse(); mx >= t.plot.X && mx < t.plot.X+t.plot.W && my >= t.plot.Y && !t.dragged {
		for _, h := range t.hits {
			if c.Hovered(h.r) {
				c.Tooltip(h.r, t.tip(h))
				break
			}
		}
	}
	name := "Timeline"
	val := fmt.Sprintf("%d events in %d lanes", len(t.ord), len(lanes))
	if t.selSet {
		val += ", selected " + t.describe(t.sel)
	}
	a.note(Node{Role: RoleText, Name: name, Value: val, R: r, Focused: on})
	if a.ax.on {
		for i, h := range t.hits {
			if i >= 200 {
				break
			}
			t.noteHit(a, h)
		}
	}
}

// tlFrame draws r's border, thickness t, leaving the inside as drawn.
// Canvas.Outline paints the inside too, which would wipe the lanes.
func tlFrame(c *Canvas, r Rect, t int32, col RGBA) {
	t = min(t, r.W/2, r.H/2)
	c.Fill(Rect{r.X, r.Y, r.W, t}, col)
	c.Fill(Rect{r.X, r.Y + r.H - t, r.W, t}, col)
	c.Fill(Rect{r.X, r.Y + t, t, r.H - 2*t}, col)
	c.Fill(Rect{r.X + r.W - t, r.Y + t, t, r.H - 2*t}, col)
}

// orSurface is c, or fallback if c is fully transparent.
func (c RGBA) orSurface(fallback RGBA) RGBA {
	if c.A == 0 {
		return fallback
	}
	return c
}

func (t *Timeline) drawLane(c *Canvas, lane string, li int, ly, laneH int32, size float64) int {
	s := t.byLane[lane]
	if len(s) == 0 {
		return 0
	}
	th := c.a.theme
	col := t.laneColor(lane, li)
	gap := float64(c.Cols(tlGap, 1))
	d := max(laneH-c.Px(6), c.Cols(8, 1))
	if t.MarkerSize > 0 {
		d = max(c.Px(t.MarkerSize), 1)
		gap = float64(d)
	}
	if d > laneH {
		d = laneH
	}
	margin := int64(gap / float64(t.plot.W) * float64(t.hi-t.lo))
	first, _ := slices.BinarySearchFunc(s, t.lo-margin, func(i int, ns int64) int {
		return cmpInt64(t.ev[i].Time.UnixNano(), ns)
	})
	n := 0
	for k := first; k < len(s); {
		ns := t.ev[s[k]].Time.UnixNano()
		if ns > t.hi+margin {
			break
		}
		x0 := t.x(ns)
		j := k + 1
		for j < len(s) && t.x(t.ev[s[j]].Time.UnixNano())-x0 < gap {
			j++
		}
		group := s[k:j]
		t1 := t.ev[group[len(group)-1]].Time.UnixNano()
		cx := int32((x0 + t.x(t1)) / 2)
		w := d
		label := ""
		if len(group) > 1 {
			label = strconv.Itoa(len(group))
			w = max(d, c.TextWidth(label, size-2, true)+c.Px(8))
		}
		rc := Rect{cx - w/2, ly + (laneH-d)/2, w, d}
		isSel := t.selSet && slices.Contains(group, t.sel)
		if isSel {
			c.Round(Rect{rc.X - 2, rc.Y - 2, rc.W + 4, rc.H + 4}, d/2+2, th.Text)
		} else if c.Hovered(rc) {
			c.Round(Rect{rc.X - 1, rc.Y - 1, rc.W + 2, rc.H + 2}, d/2+1, th.Muted)
		}
		c.Round(rc, d/2, col)
		if label != "" {
			fg := RGBA{255, 255, 255, 255}
			if luminance(col) > 0.55 {
				fg = RGBA{0, 0, 0, 255}
			}
			tw := c.TextWidth(label, size-2, true)
			c.Text(label, rc.X+(rc.W-tw)/2, rc.Y+(rc.H-c.LineHeight(size-2, true))/2, size-2, true, fg)
		}
		t.hits = append(t.hits, tlHit{r: rc, events: group, t0: ns, t1: t1})
		n++
		k = j
	}
	return n
}

// tip is a marker's tooltip text.
func (t *Timeline) tip(h tlHit) string {
	if len(h.events) == 1 {
		return t.describe(h.events[0])
	}
	return fmt.Sprintf("%d events, %s to %s: click to zoom", len(h.events),
		t.fmtTime(h.t0, h.t1-h.t0), t.fmtTime(h.t1, h.t1-h.t0))
}

// describe is event i as one line: lane, label, time and detail.
func (t *Timeline) describe(i int) string {
	e := t.ev[i]
	var b strings.Builder
	b.WriteString(e.Lane)
	if e.Label != "" {
		b.WriteString(": " + e.Label)
	}
	b.WriteString(", " + e.Time.Format("2006-01-02 15:04:05.000"))
	if e.Detail != "" {
		b.WriteString(", " + e.Detail)
	}
	return b.String()
}

func (t *Timeline) fmtTime(ns, span int64) string {
	tm := time.Unix(0, ns)
	if span < int64(time.Minute) {
		return tm.Format("15:04:05.000")
	}
	return tm.Format("2006-01-02 15:04:05")
}

func (t *Timeline) noteHit(a *App, h tlHit) {
	n := Node{Role: RoleListItem, R: h.r}
	if len(h.events) == 1 {
		i := h.events[0]
		e := t.ev[i]
		n.Name = e.Lane
		if e.Label != "" {
			n.Name += ": " + e.Label
		}
		n.Name += ", " + e.Time.Format("15:04:05.000")
		n.Describe = e.Detail
		n.Selected = t.selSet && t.sel == i
		n.Invoke = func() { t.pick(i) }
	} else {
		n.Name = fmt.Sprintf("%s: %d events", t.ev[h.events[0]].Lane, len(h.events))
		n.Describe = t.tip(h)
		n.Invoke = func() { t.zoomTo(h.t0, h.t1) }
	}
	a.note(n)
}

// pick selects event i as the user's choice.
func (t *Timeline) pick(i int) {
	t.sel, t.selSet = i, true
	t.reveal(i)
	t.touch()
	if t.OnChange != nil {
		t.OnChange(i)
	}
}

// zoomTo shows t0 to t1 with some room around.
func (t *Timeline) zoomTo(t0, t1 int64) {
	span := max(t1-t0, tlMinSpan)
	pad := span / 4
	t.lo, t.hi = t0-pad, t0+span+pad
	t.zoomed = true
	t.touch()
}

// tlSteps are the tick spacings, in nanoseconds, to choose from.
var tlSteps = func() []int64 {
	var s []int64
	ms := int64(time.Millisecond)
	for _, m := range []int64{1, 2, 5, 10, 20, 50, 100, 200, 500} {
		s = append(s, m*ms)
	}
	sec := int64(time.Second)
	for _, v := range []int64{1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14400, 21600, 43200, 86400, 172800, 604800} {
		s = append(s, v*sec)
	}
	return s
}()

func (t *Timeline) drawAxis(c *Canvas, size float64, lineH int32) {
	th := c.a.theme
	span := t.hi - t.lo
	if span <= 0 || t.plot.W <= 0 {
		return
	}
	target := float64(c.Cols(100, 8))
	want := float64(span) / float64(t.plot.W) * target
	step := tlSteps[len(tlSteps)-1]
	for _, s := range tlSteps {
		if float64(s) >= want {
			step = s
			break
		}
	}
	tm := time.Unix(0, t.lo)
	_, off := tm.Zone()
	offNs := int64(off) * int64(time.Second)
	layout := "15:04:05.000"
	switch {
	case step >= int64(24*time.Hour):
		layout = "Jan 2"
	case step >= int64(time.Minute):
		layout = "15:04"
	case step >= int64(time.Second):
		layout = "15:04:05"
	}
	c.Fill(Rect{t.rect.X, t.plot.Y - 1, t.rect.W, 1}, th.Line)
	loc := tm.Location()
	lastEnd := int32(math.MinInt32)
	first := ((t.lo+offNs)/step - 1) * step
	for v := first; ; v += step {
		ns := v - offNs
		if ns > t.hi {
			break
		}
		px := int32(t.x(ns))
		if px < t.plot.X {
			continue
		}
		c.Fill(Rect{px, t.plot.Y - c.Px(4), 1, c.Px(4)}, th.Muted)
		c.Fill(Rect{px, t.plot.Y, 1, t.plot.H}, th.Line.withAlpha(60))
		lab := time.Unix(0, ns).In(loc).Format(layout)
		w := c.TextWidth(lab, size, false)
		lx := px - w/2
		if lx < lastEnd+c.Px(6) || lx+w > t.rect.X+t.rect.W {
			continue
		}
		c.Text(lab, lx, t.rect.Y+c.Px(2), size, false, th.Muted)
		lastEnd = lx + w
	}
}

func (c RGBA) withAlpha(a uint8) RGBA {
	c.A = a
	return c
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func (t *Timeline) inPlot(x, y int32) bool {
	return x >= t.plot.X && x < t.plot.X+t.plot.W && y >= t.plot.Y && y < t.plot.Y+t.plot.H
}

func (t *Timeline) hitAt(x, y int32) int {
	for i, h := range t.hits {
		if x >= h.r.X && x < h.r.X+h.r.W && y >= h.r.Y && y < h.r.Y+h.r.H {
			return i
		}
	}
	return -1
}

// Event handles the pointer and the keys; it reports whether it used the
// event.
func (t *Timeline) Event(e Event) bool {
	a := t.app
	if a == nil {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := e.X >= t.rect.X && e.X < t.rect.X+t.rect.W && e.Y >= t.rect.Y && e.Y < t.rect.Y+t.rect.H
		t.focused = in
		if in && e.Button == 1 && t.inPlot(e.X, e.Y) && t.hi > t.lo && len(t.ord) > 0 {
			t.down, t.dragged = true, false
			t.downX, t.downLo, t.downHi = e.X, t.lo, t.hi
			t.downHit = t.hitAt(e.X, e.Y)
			return true
		}
	case EventMouseMove:
		if !t.down {
			return false
		}
		if !t.dragged && absInt32(e.X-t.downX) < 4 {
			return true
		}
		t.dragged = true
		if t.hi <= t.lo {
			return true
		}
		ns := int64(float64(e.X-t.downX) / float64(t.plot.W) * float64(t.downHi-t.downLo))
		t.lo, t.hi = t.downLo-ns, t.downHi-ns
		t.zoomed = true
		t.touch()
		return true
	case EventMouseUp:
		if !t.down || e.Button != 1 {
			return false
		}
		t.down = false
		if !t.dragged && t.downHit >= 0 && t.downHit < len(t.hits) {
			h := t.hits[t.downHit]
			if len(h.events) == 1 {
				t.pick(h.events[0])
			} else {
				t.zoomTo(h.t0, h.t1)
			}
		}
		t.dragged = false
		return true
	case EventWheel:
		if !t.inPlot(e.X, e.Y) || a.popup != nil {
			return false
		}
		if shiftHeld {
			t.panBy(-int64(e.Wheel) * (t.hi - t.lo) / 10)
		} else {
			t.zoomAbout(e.X, math.Pow(0.8, float64(e.Wheel)))
		}
		return true
	case EventWheelX:
		if !t.inPlot(e.X, e.Y) || a.popup != nil {
			return false
		}
		t.panBy(int64(e.Wheel) * (t.hi - t.lo) / 10)
		return true
	case EventText:
		if !t.focused || a.popup != nil {
			return false
		}
		switch e.Text {
		case "+", "=":
			t.zoomAbout((t.plot.X*2+t.plot.W)/2, 0.8)
		case "-":
			t.zoomAbout((t.plot.X*2+t.plot.W)/2, 1.25)
		case "0":
			t.FitAll()
		default:
			return false
		}
		return true
	case EventKey:
		if !t.focused || a.popup != nil || len(t.ord) == 0 {
			return false
		}
		switch e.Key {
		case scLeft:
			t.step(-1)
		case scRight:
			t.step(1)
		case scHome:
			t.stepTo(0)
		case scEnd:
			t.stepTo(len(t.shownOrder()) - 1)
		default:
			return false
		}
		return true
	}
	return false
}

// shownOrder is the events in the lanes shown, by time.
func (t *Timeline) shownOrder() []int {
	if len(t.Lanes) == 0 {
		return t.ord
	}
	var out []int
	for _, i := range t.ord {
		if slices.Contains(t.Lanes, t.ev[i].Lane) {
			out = append(out, i)
		}
	}
	return out
}

func (t *Timeline) step(d int) {
	o := t.shownOrder()
	if len(o) == 0 {
		return
	}
	k := slices.Index(o, t.sel)
	if !t.selSet || k < 0 {
		t.stepTo(0)
		if d < 0 {
			t.stepTo(len(o) - 1)
		}
		return
	}
	t.stepTo(k + d)
}

func (t *Timeline) stepTo(k int) {
	o := t.shownOrder()
	if len(o) == 0 {
		return
	}
	t.pick(o[min(max(k, 0), len(o)-1)])
}

func absInt32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
