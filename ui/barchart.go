package ui

import (
	"math"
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
	// OnClick, if set, makes the bars clickable and the chart a Tab stop.
	OnClick func(category, series int)

	app           *App
	at            int // keyboard place: category*len(Series) + series
	focused, kbOn bool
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
	for cat := range b.Categories {
		total := 0.0
		for s := range b.Series {
			v := b.value(cat, s)
			total += v
			if !b.Stacked {
				peak = max(peak, v)
			}
		}
		if b.Stacked {
			peak = max(peak, total)
		}
	}
	return peak
}

// label is the text at the end of a category's bar.
func (b *BarChart) label(cat int) string {
	var parts []string
	total := 0.0
	for s := range b.Series {
		total += b.value(cat, s)
		parts = append(parts, b.format(b.value(cat, s)))
	}
	if b.Stacked {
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

// legend draws the series' names across the top of r and returns its height.
func (b *BarChart) legend(c *Canvas, r Rect) int32 {
	if len(b.Series) < 2 {
		return 0
	}
	a := b.app
	pad, lh := a.padX(), c.LineHeight(13, false)
	box := lh
	if a.rd.cell {
		box = 2 * cellW
	}
	x, y := r.X, r.Y
	for s := range b.Series {
		w := box + pad + c.TextWidth(b.Series[s].Name, 13, false)
		if x > r.X && x+w > r.X+r.W {
			x, y = r.X, y+lh
		}
		b.swatch(c, s, Rect{x, y + a.halo(), box, lh - 2*a.halo()})
		c.Text(b.Series[s].Name, x+box+pad, y, 13, false, a.theme.Muted)
		x += w + 2*pad
	}
	return y + lh - r.Y + a.uy(a.metrics().Gap)
}

// Draw renders the chart into r.
func (b *BarChart) Draw(c *Canvas, r Rect) {
	b.app = c.a
	a := b.app
	b.at = max(0, min(b.at, len(b.Categories)*len(b.Series)-1))
	if b.OnClick != nil {
		a.kbStop(b, r, func() {
			if ns := len(b.Series); ns > 0 && len(b.Categories) > 0 {
				b.OnClick(b.at/ns, b.at%ns)
			}
		}, &b.focused, &b.kbOn)
	}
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

// bars draws one row per category.
func (b *BarChart) bars(c *Canvas, r Rect) {
	a := b.app
	pad, lh := a.padX(), c.LineHeight(13, false)
	n, ns := int32(len(b.Categories)), int32(len(b.Series))
	var names, values int32
	for cat, name := range b.Categories {
		names = max(names, c.TextWidth(name, 13, false))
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
	if b.Stacked {
		lanes = 1
	}
	band := max(r.H/n/row*row, row)
	thick := max(min(band*3/4/lanes, lh)/row*row, row)
	peak := b.peak()
	for cat := range b.Categories {
		top := r.Y + int32(cat)*band
		y := top + (band-thick*lanes)/2/row*row
		c.Text(c.Ellipsize(b.Categories[cat], names, 13, false), r.X, y+(thick*lanes-lh)/2/row*row, 13, false, a.theme.Text)
		at, end := x, x
		for s := range b.Series {
			w := barLen(b.value(cat, s), peak, room, unit)
			if b.Stacked {
				b.bar(c, cat, s, Rect{at, y, w, thick}, Rect{x, top, room, band})
				at += w
				end = at
			} else {
				seg := Rect{x, y + int32(s)*thick, w, thick}
				b.bar(c, cat, s, seg, Rect{x, seg.Y, room, thick})
				end = max(end, x+w)
			}
		}
		c.Text(b.label(cat), end+pad, y+(thick*lanes-lh)/2/row*row, 13, false, a.theme.Muted)
	}
}

// columns draws one stack or group of columns per category.
func (b *BarChart) columns(c *Canvas, r Rect) {
	a := b.app
	lh := c.LineHeight(13, false)
	n, ns := int32(len(b.Categories)), int32(len(b.Series))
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
	if b.Stacked {
		lanes = 1
	}
	wide := max(band*3/4/lanes/col*col, col)
	var names int32
	for _, name := range b.Categories {
		names = max(names, c.TextWidth(name, 13, false))
	}
	// Name every skip-th category, so that the names do not run together.
	skip := max((names+a.padX()+band-1)/band, 1)
	for cat, name := range b.Categories {
		left := r.X + int32(cat)*band
		x := left + max(band-wide*lanes, 0)/2/col*col
		if int32(cat)%skip == 0 {
			c.Text(c.Ellipsize(name, band*skip, 13, false), left, base, 13, false, a.theme.Muted)
		}
		y := base
		for s := range b.Series {
			h := barLen(b.value(cat, s), peak, room, unit)
			if b.Stacked {
				y -= h
				b.bar(c, cat, s, Rect{x, y, wide, h}, Rect{left, r.Y + lh, band, room})
			} else {
				bx := x + int32(s)*wide
				b.bar(c, cat, s, Rect{bx, base - h, wide, h}, Rect{bx, r.Y + lh, wide, room})
			}
		}
	}
	if !a.rd.cell {
		c.Fill(Rect{r.X, base, r.W, a.halo() / 2}, a.theme.Line)
	}
}

// bar draws one value at seg, with its hover, click and accessibility
// over hit: seg's lane, which a stack shares.
func (b *BarChart) bar(c *Canvas, cat, s int, seg, hit Rect) {
	a := b.app
	fill := seg
	// Flat colours of a stack are parted by a gap: at the start of a lying
	// segment, at the foot of a standing one.
	if gap := a.halo(); b.solid() && b.Stacked && s > 0 {
		if b.Columns && fill.H > 2*gap {
			fill.H -= gap
		} else if !b.Columns && fill.W > 2*gap {
			fill.X, fill.W = fill.X+gap, fill.W-gap
		}
	}
	b.swatch(c, s, fill)
	name, series := b.Categories[cat], b.Series[s].Name
	value := b.format(b.value(cat, s))
	if !b.Stacked {
		c.Tooltip(hit, strings.TrimSuffix(name+": "+series, ": ")+" "+value)
	} else if s == 0 {
		var all []string
		for i := range b.Series {
			all = append(all, strings.TrimSpace(b.Series[i].Name+" "+b.format(b.value(cat, i))))
		}
		c.Tooltip(hit, name+": "+strings.Join(all, ", "))
	}
	node := Node{Role: RoleText, Name: strings.TrimSuffix(name+", "+series, ", "), Value: value, R: seg}
	i := cat*len(b.Series) + s
	if click := b.OnClick; click != nil {
		act := func() { b.at = i; click(cat, s) }
		node.Role, node.Invoke = RoleButton, act
		node.Focused = b.kbOn && i == b.at
		if seg.W > 0 && seg.H > 0 {
			c.HandCursor(seg)
			c.OnClick(seg, func(bool) { act() })
		}
		if b.kbOn && i == b.at {
			mark := seg
			// A value of 0 has no bar: mark the place it would start.
			if mark.W <= 0 {
				mark.W = a.either(a.metrics().PadSmall, cellW)
			}
			if mark.H <= 0 {
				mark.H = a.either(a.metrics().PadSmall, cellH)
				mark.Y -= mark.H
			}
			d := a.halo()
			a.focusFrame(Rect{mark.X - d, mark.Y - d, mark.W + 2*d, mark.H + 2*d}, a.theme.Text)
		}
	}
	a.note(node)
}

// Event moves between bars with the arrows, Home and End; Enter and Space
// click the current one. Pass it the View's events.
func (b *BarChart) Event(e Event) bool {
	if !b.focused || b.OnClick == nil || e.Kind != EventKey || b.app.popup != nil {
		return false
	}
	n := len(b.Categories) * len(b.Series)
	if n == 0 {
		return false
	}
	switch e.Key {
	case scLeft, scUp:
		b.at = max(b.at-1, 0)
	case scRight, scDown:
		b.at = min(b.at+1, n-1)
	case scHome:
		b.at = 0
	case scEnd:
		b.at = n - 1
	default:
		return false
	}
	b.app.Invalidate()
	return true
}
