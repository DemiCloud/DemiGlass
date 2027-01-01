package ui

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

// ChartSeries is one series of a BarChart.
type ChartSeries struct {
	Name string
	// Values are by category. A missing, negative or NaN value counts as 0.
	Values []float64
	// Color is the series' colour; zero picks one by the series' place.
	Color RGBA
}

// BarChart draws one bar, or one stack or group of bars, per category.
// Bars lie flat, one row per category, unless Columns is set. Series are
// told apart by a pattern as well as by colour, unless Solid is set, and a
// legend is drawn for two or more. Keep the BarChart between frames.
//
// The bar under the pointer is framed and named by a tooltip. To zoom, click a
// category's name to show it alone, its series side by side, or a legend entry
// to show that series alone; the value axis rescales to what is shown. Without
// OnClick, clicking a bar zooms in on its category, then on it. Click × in the
// legend to show everything.
type BarChart struct {
	Categories []string
	Series     []ChartSeries
	// Stacked adds the series end to end; otherwise they sit side by side.
	Stacked bool
	// Columns stands the bars up, categories left to right.
	Columns bool
	// Solid tells series apart by colour alone, with no patterns, leaving a
	// gap between stacked segments. A high-contrast theme keeps the patterns,
	// and a terminal its glyphs.
	Solid bool
	// Format renders values; nil prints the shortest number.
	Format func(float64) string
	// OnClick, if set, is what clicking a bar does, in place of zooming.
	OnClick func(category, series int)

	app           *App
	at            int // keyboard place: category*len(Series) + series
	focused, kbOn bool
	// What the chart is zoomed on.
	onlyCat, onlySeries pick
}

// pick is a category or series shown alone, found again by name when the data
// moves.
type pick struct {
	on   bool
	at   int
	name string
}

// find keeps p on its name among n names, or clears it.
func (p *pick) find(n int, name func(int) string) {
	if !p.on || p.at < n && name(p.at) == p.name {
		return
	}
	for i := range n {
		if name(i) == p.name {
			p.at = i
			return
		}
	}
	*p = pick{}
}

// shown lists the indexes of n that p leaves in view.
func (p pick) shown(n int) []int {
	if p.on {
		return []int{p.at}
	}
	all := make([]int, n)
	for i := range all {
		all[i] = i
	}
	return all
}

func (p pick) has(i int) bool { return !p.on || p.at == i }

// stacked reports whether the series are drawn end to end: a category shown
// alone has them side by side.
func (b *BarChart) stacked() bool { return b.Stacked && !b.onlyCat.on }

func (b *BarChart) zoomed() bool { return b.onlyCat.on || b.onlySeries.on }

func (b *BarChart) reset() {
	b.onlyCat, b.onlySeries = pick{}, pick{}
	b.app.Invalidate()
}

func (b *BarChart) toggleCategory(cat int) {
	if b.onlyCat.on {
		b.onlyCat = pick{}
	} else {
		b.onlyCat = pick{true, cat, b.Categories[cat]}
		b.at = cat*len(b.Series) + b.at%len(b.Series)
	}
	b.app.Invalidate()
}

func (b *BarChart) toggleSeries(s int) {
	if b.onlySeries.on && b.onlySeries.at == s {
		b.onlySeries = pick{}
	} else {
		b.onlySeries = pick{true, s, b.Series[s].Name}
		b.at = b.at/len(b.Series)*len(b.Series) + s
	}
	b.app.Invalidate()
}

// zoomIn shows the bar's category alone, then the bar alone, and reports
// whether there was a step to take.
func (b *BarChart) zoomIn(cat, s int) bool {
	switch {
	case !b.onlyCat.on && (len(b.Categories) > 1 || b.Stacked && len(b.Series) > 1):
		b.toggleCategory(cat)
	case !b.onlySeries.on && len(b.Series) > 1:
		b.toggleSeries(s)
	default:
		return false
	}
	return true
}

// zoomOut undoes the last step of zoomIn.
func (b *BarChart) zoomOut() {
	if b.onlySeries.on {
		b.onlySeries = pick{}
	} else {
		b.onlyCat = pick{}
	}
	b.app.Invalidate()
}

// press is what clicking a bar does.
func (b *BarChart) press(cat, s int) {
	b.at = cat*len(b.Series) + s
	if b.OnClick != nil {
		b.OnClick(cat, s)
	} else if !b.zoomIn(cat, s) {
		b.reset()
	}
}

// chartGlyphs fill the cells of the first to fourth series.
var chartGlyphs = [...]string{"█", "▓", "▒", "░"}

func (b *BarChart) value(cat, s int) float64 {
	v := b.Series[s].Values
	if cat >= len(v) || !(v[cat] > 0) || math.IsInf(v[cat], 0) {
		return 0
	}
	return v[cat]
}

func (b *BarChart) format(v float64) string {
	if b.Format != nil {
		return b.Format(v)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (b *BarChart) color(s int) RGBA {
	if c := b.Series[s].Color; c != (RGBA{}) {
		return c
	}
	palette := [...]RGBA{b.app.theme.Accent, {230, 150, 30, 255}, {30, 160, 160, 255}, {170, 40, 90, 255}}
	return palette[s%len(palette)]
}

// peak is the value that fills the chart.
func (b *BarChart) peak() (peak float64) {
	for _, cat := range b.onlyCat.shown(len(b.Categories)) {
		total := 0.0
		for _, s := range b.onlySeries.shown(len(b.Series)) {
			v := b.value(cat, s)
			total += v
			if !b.stacked() {
				peak = max(peak, v)
			}
		}
		if b.stacked() {
			peak = max(peak, total)
		}
	}
	return peak
}

// label is the text at the end of a category's bar.
func (b *BarChart) label(cat int) string {
	var parts []string
	total := 0.0
	for _, s := range b.onlySeries.shown(len(b.Series)) {
		total += b.value(cat, s)
		parts = append(parts, b.format(b.value(cat, s)))
	}
	if b.stacked() {
		return b.format(total)
	}
	return strings.Join(parts, " / ")
}

// barLen is the length of a bar of v where peak fills room, in steps of
// unit. A value above 0 always shows.
func barLen(v, peak float64, room, unit int32) int32 {
	if v <= 0 || peak <= 0 || room < unit {
		return 0
	}
	return max(int32(v/peak*float64(room)+0.5)/unit*unit, unit)
}

// swatch fills r as series s: a colour and a pattern.
func (b *BarChart) swatch(c *Canvas, s int, r Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	a := b.app
	if a.rd.cell {
		for y := r.Y; y < r.Y+r.H; y += cellH {
			c.Text(strings.Repeat(chartGlyphs[s%len(chartGlyphs)], int(r.W/cellW)), r.X, y, 13, false, b.color(s))
		}
		return
	}
	c.Fill(r, b.color(s))
	if b.solid() {
		return
	}
	u := max(c.LineHeight(13, false)/9, 2)
	bg := a.theme.Background
	c.PushClip(r)
	defer c.PopClip()
	switch s % 4 {
	case 1: // upright stripes
		for x := r.X + 2*u; x < r.X+r.W; x += 3 * u {
			c.Fill(Rect{x, r.Y, u, r.H}, bg)
		}
	case 2: // level stripes
		for y := r.Y + 2*u; y < r.Y+r.H; y += 3 * u {
			c.Fill(Rect{r.X, y, r.W, u}, bg)
		}
	case 3: // checks
		for y, row := r.Y, int32(0); y < r.Y+r.H; y, row = y+2*u, row+1 {
			for x := r.X + row%2*2*u; x < r.X+r.W; x += 4 * u {
				c.Fill(Rect{x, y, 2 * u, 2 * u}, bg)
			}
		}
	}
}

// solid reports whether bars are drawn in flat colour.
func (b *BarChart) solid() bool {
	return b.Solid && !b.app.rd.cell && !b.app.theme.HighContrast
}

// legendKey is the Tab stop of a legend entry: series s, or -1 for ×.
type legendKey struct {
	b *BarChart
	s int
}

// legend draws the series' names across the top of r and returns its height.
// Each shows its series alone; × leads them while the chart is zoomed.
func (b *BarChart) legend(c *Canvas, r Rect) int32 {
	if len(b.Series) < 2 && !b.zoomed() {
		return 0
	}
	a := b.app
	pad, lh := a.padX(), c.LineHeight(13, false)
	box := lh
	if a.rd.cell {
		box = 2 * cellW
	}
	x, y := r.X, r.Y
	// entry places w more pixels of the legend and makes them a button.
	entry := func(s int, w int32, name string, on bool, fn func()) Rect {
		if x > r.X && x+w > r.X+r.W {
			x, y = r.X, y+lh
		}
		at := Rect{x, y, w, lh}
		x += w + 2*pad
		c.HandCursor(at)
		c.OnClick(at, func(bool) { fn() })
		a.keyButton(legendKey{b, s}, at, Node{Name: name, Checked: on}, fn)
		return at
	}
	if b.zoomed() {
		text := "×"
		if b.onlyCat.on {
			text += " " + b.onlyCat.name
		}
		at := entry(-1, c.TextWidth(text, 13, false), text, false, b.reset)
		c.Text(text, at.X, at.Y, 13, false, a.theme.Text)
	}
	for s := range b.Series {
		if len(b.Series) < 2 {
			break
		}
		name := b.Series[s].Name
		at := entry(s, box+pad+c.TextWidth(name, 13, false), name, b.onlySeries.on && b.onlySeries.at == s,
			func() { b.toggleSeries(s) })
		key := Rect{at.X, at.Y + a.halo(), box, lh - 2*a.halo()}
		if b.onlySeries.has(s) {
			b.swatch(c, s, key)
		} else if !a.rd.cell {
			c.Fill(key, a.theme.Line)
		}
		c.Text(name, at.X+box+pad, at.Y, 13, false, a.theme.Muted)
	}
	return y + lh - r.Y + a.uy(a.metrics().Gap)
}

// Draw renders the chart into r.
func (b *BarChart) Draw(c *Canvas, r Rect) {
	b.app = c.a
	a := b.app
	b.at = max(0, min(b.at, len(b.Categories)*len(b.Series)-1))
	b.onlyCat.find(len(b.Categories), func(i int) string { return b.Categories[i] })
	b.onlySeries.find(len(b.Series), func(i int) string { return b.Series[i].Name })
	a.kbStop(b, r, func() {
		if ns := len(b.Series); ns > 0 && len(b.Categories) > 0 {
			b.press(b.at/ns, b.at%ns)
		}
	}, &b.focused, &b.kbOn)
	if len(b.Categories) == 0 || len(b.Series) == 0 {
		return
	}
	c.PushClip(r)
	defer c.PopClip()
	h := b.legend(c, r)
	body := Rect{r.X, r.Y + h, r.W, r.H - h}
	if body.H <= 0 {
		return
	}
	if b.Columns {
		b.columns(c, body)
	} else {
		b.bars(c, body)
	}
}

// barItem is one drawn value: its bar, and where the pointer finds it.
type barItem struct {
	cat, s    int
	seg, over Rect
}

// tips names the bar under the pointer and frames it. Where the pointer is
// within reach of two, the smaller value wins, so that a sliver can be had.
func (b *BarChart) tips(c *Canvas, items []barItem) {
	slices.SortStableFunc(items, func(x, y barItem) int { return cmp.Compare(b.value(y.cat, y.s), b.value(x.cat, x.s)) })
	var hit *barItem
	for i := range items {
		it := &items[i]
		name := b.Categories[it.cat]
		if series := b.Series[it.s].Name; series != "" {
			name += " · " + series
		}
		c.tooltipAfter(it.over, name+": "+b.format(b.value(it.cat, it.s)), 0)
		if c.Hovered(it.over) {
			hit = it
		}
	}
	if hit != nil {
		b.frame(c, hit.s, hit.seg)
	}
}

// frame marks the bar at seg as the one under the pointer.
func (b *BarChart) frame(c *Canvas, s int, seg Rect) {
	a := b.app
	if a.rd.cell {
		for y := seg.Y; y < seg.Y+seg.H; y += cellH {
			c.Text(strings.Repeat(chartGlyphs[s%len(chartGlyphs)], int(seg.W/cellW)), seg.X, y, 13, false, a.theme.Text)
		}
		return
	}
	seg = b.mark(seg)
	d := max(a.halo()/2, 1)
	out := Rect{seg.X - d, seg.Y - d, seg.W + 2*d, seg.H + 2*d}
	c.Fill(Rect{out.X, out.Y, out.W, d}, a.theme.Text)
	c.Fill(Rect{out.X, out.Y + out.H - d, out.W, d}, a.theme.Text)
	c.Fill(Rect{out.X, out.Y, d, out.H}, a.theme.Text)
	c.Fill(Rect{out.X + out.W - d, out.Y, d, out.H}, a.theme.Text)
}

// mark gives a bar of 0 the place it would start, so that it can be framed.
func (b *BarChart) mark(seg Rect) Rect {
	a := b.app
	if seg.W <= 0 {
		seg.W = a.either(a.metrics().PadSmall, cellW)
	}
	if seg.H <= 0 {
		seg.H = a.either(a.metrics().PadSmall, cellH)
		seg.Y -= seg.H
	}
	return seg
}

// category draws a category's name, which zooms on it when clicked.
func (b *BarChart) category(c *Canvas, cat int, x, y, room int32, col RGBA) {
	a := b.app
	text := c.Ellipsize(b.Categories[cat], room, 13, false)
	c.Text(text, x, y, 13, false, col)
	at := Rect{x, y, min(c.TextWidth(text, 13, false), room), c.LineHeight(13, false)}
	toggle := func() { b.toggleCategory(cat) }
	c.HandCursor(at)
	c.OnClick(at, func(bool) { toggle() })
	a.note(Node{Role: RoleButton, Name: b.Categories[cat], R: at, Invoke: toggle, Checked: b.onlyCat.on})
}

// bars draws one row per category.
func (b *BarChart) bars(c *Canvas, r Rect) {
	a := b.app
	pad, lh := a.padX(), c.LineHeight(13, false)
	cats, shown := b.onlyCat.shown(len(b.Categories)), b.onlySeries.shown(len(b.Series))
	n, ns := int32(len(cats)), int32(len(shown))
	var names, values int32
	for _, cat := range cats {
		names = max(names, c.TextWidth(b.Categories[cat], 13, false))
		values = max(values, c.TextWidth(b.label(cat), 13, false))
	}
	names = min(names, r.W/3)
	unit, row := int32(1), int32(1)
	if a.rd.cell {
		unit, row = cellW, cellH
	}
	x := r.X + names + pad
	room := r.X + r.W - x - values - pad
	lanes := ns
	if b.stacked() {
		lanes = 1
	}
	band := max(r.H/n/row*row, row)
	thick := max(min(band*3/4/lanes, lh)/row*row, row)
	reach := a.either(a.metrics().PadSmall, cellW) // the least a segment of a stack is found by
	peak := b.peak()
	var items []barItem
	for k, cat := range cats {
		top := r.Y + int32(k)*band
		y := top + (band-thick*lanes)/2/row*row
		b.category(c, cat, r.X, y+(thick*lanes-lh)/2/row*row, names, a.theme.Text)
		at, end := x, x
		for j, s := range shown {
			w := barLen(b.value(cat, s), peak, room, unit)
			if b.stacked() {
				seg := Rect{at, y, w, thick}
				b.bar(c, cat, s, j, seg)
				if w > 0 {
					items = append(items, barItem{cat, s, seg, Rect{at, top, max(w, reach), band}})
				}
				at += w
				end = at
			} else {
				seg := Rect{x, y + int32(j)*thick, w, thick}
				b.bar(c, cat, s, j, seg)
				items = append(items, barItem{cat, s, seg, Rect{x, seg.Y, room, thick}})
				end = max(end, x+w)
			}
		}
		c.Text(b.label(cat), end+pad, y+(thick*lanes-lh)/2/row*row, 13, false, a.theme.Muted)
	}
	b.tips(c, items)
}

// columns draws one stack or group of columns per category.
func (b *BarChart) columns(c *Canvas, r Rect) {
	a := b.app
	lh := c.LineHeight(13, false)
	cats, shown := b.onlyCat.shown(len(b.Categories)), b.onlySeries.shown(len(b.Series))
	n, ns := int32(len(cats)), int32(len(shown))
	unit, col := int32(1), int32(1)
	if a.rd.cell {
		unit, col = cellH, cellW
	}
	peak := b.peak()
	c.Text(b.format(peak), r.X, r.Y, 13, false, a.theme.Muted)
	base := r.Y + r.H - lh
	room := base - r.Y - lh
	band := max(r.W/n/col*col, col)
	lanes := ns
	if b.stacked() {
		lanes = 1
	}
	wide := max(band*3/4/lanes/col*col, col)
	var names int32
	for _, cat := range cats {
		names = max(names, c.TextWidth(b.Categories[cat], 13, false))
	}
	// Name every skip-th category, so that the names do not run together.
	skip := max((names+a.padX()+band-1)/band, 1)
	reach := a.either(a.metrics().PadSmall, cellH)
	var items []barItem
	for k, cat := range cats {
		left := r.X + int32(k)*band
		x := left + max(band-wide*lanes, 0)/2/col*col
		if int32(k)%skip == 0 {
			b.category(c, cat, left, base, band*skip, a.theme.Muted)
		}
		y := base
		for j, s := range shown {
			h := barLen(b.value(cat, s), peak, room, unit)
			if b.stacked() {
				y -= h
				seg := Rect{x, y, wide, h}
				b.bar(c, cat, s, j, seg)
				if h > 0 {
					grow := max(reach-h, 0)
					items = append(items, barItem{cat, s, seg, Rect{left, y - grow, band, h + grow}})
				}
			} else {
				seg := Rect{x + int32(j)*wide, base - h, wide, h}
				b.bar(c, cat, s, j, seg)
				items = append(items, barItem{cat, s, seg, Rect{seg.X, r.Y + lh, wide, room}})
			}
		}
	}
	if !a.rd.cell {
		c.Fill(Rect{r.X, base, r.W, a.halo() / 2}, a.theme.Line)
	}
	b.tips(c, items)
}

// bar draws one value at seg, place in its stack or group, with its click and
// accessibility.
func (b *BarChart) bar(c *Canvas, cat, s, place int, seg Rect) {
	a := b.app
	fill := seg
	// Flat colours of a stack are parted by a gap: at the start of a lying
	// segment, at the foot of a standing one.
	if gap := a.halo(); b.solid() && b.stacked() && place > 0 {
		if b.Columns && fill.H > 2*gap {
			fill.H -= gap
		} else if !b.Columns && fill.W > 2*gap {
			fill.X, fill.W = fill.X+gap, fill.W-gap
		}
	}
	b.swatch(c, s, fill)
	i := cat*len(b.Series) + s
	act := func() { b.press(cat, s) }
	node := Node{Role: RoleText, Name: strings.TrimSuffix(b.Categories[cat]+", "+b.Series[s].Name, ", "), Value: b.format(b.value(cat, s)), R: seg, Invoke: act}
	if b.OnClick != nil {
		node.Role = RoleButton
	}
	node.Focused = b.kbOn && i == b.at
	if seg.W > 0 && seg.H > 0 {
		c.HandCursor(seg)
		c.OnClick(seg, func(bool) { act() })
	}
	if node.Focused {
		mark, d := b.mark(seg), a.halo()
		a.focusFrame(Rect{mark.X - d, mark.Y - d, mark.W + 2*d, mark.H + 2*d}, a.theme.Text)
	}
	a.note(node)
}

// Event moves between bars with the arrows, Home and End; Enter and Space
// click the current one. + zooms in on it and - zooms out. Pass it the View's
// events.
func (b *BarChart) Event(e Event) bool {
	if !b.focused || b.app.popup != nil {
		return false
	}
	ns := len(b.Series)
	n := len(b.Categories) * ns
	if n == 0 {
		return false
	}
	if e.Kind == EventText {
		switch e.Text {
		case "+":
			b.zoomIn(b.at/ns, b.at%ns)
		case "-":
			b.zoomOut()
		default:
			return false
		}
		return true
	}
	if e.Kind != EventKey {
		return false
	}
	// move goes to the first bar in view from i, stepping by d.
	move := func(i, d int) {
		for ; i >= 0 && i < n; i += d {
			if b.onlyCat.has(i/ns) && b.onlySeries.has(i%ns) {
				b.at = i
				return
			}
		}
	}
	switch e.Key {
	case scLeft, scUp:
		move(b.at-1, -1)
	case scRight, scDown:
		move(b.at+1, 1)
	case scHome:
		move(0, 1)
	case scEnd:
		move(n-1, -1)
	default:
		return false
	}
	b.app.Invalidate()
	return true
}
