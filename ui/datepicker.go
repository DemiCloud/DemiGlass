package ui

import "time"

// DatePicker is a box showing a date that opens a month calendar under it.
// Value is the chosen day, or the zero Time for none, which shows
// Placeholder.
//
// Call Draw from the View's Draw and Event from its Event. Clicking the box,
// or Enter, Space, F4 or Alt+Down once it has the keyboard, opens the
// calendar; Delete or Backspace clears the date. In the calendar the arrows
// move the day (Up and Down by a week), PageUp and PageDown the month, Enter
// or Space picks, Esc closes. Weeks start on Sunday.
type DatePicker struct {
	Value       time.Time
	Placeholder string
	Disabled    bool
	OnChange    func(t time.Time) // the user (or Set) changed Value; the zero Time when cleared

	app     *App
	rect    Rect
	focused bool
	kbOn    bool // had the Tab focus last frame
}

// dateOnly is t's day at local midnight; the zero Time stays zero.
func dateOnly(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// daysIn is the number of days in month m of year y.
func daysIn(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// addDays is the day n days after t's.
func addDays(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d+n, 0, 0, 0, 0, time.Local)
}

// addMonths is the day n months after t's, kept inside the month it lands in:
// 31 January plus a month is the last day of February.
func addMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.Local) // Date normalises the month
	return time.Date(first.Year(), first.Month(), min(d, daysIn(first.Year(), first.Month())), 0, 0, 0, 0, time.Local)
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// Set makes t's day the value (the zero Time clears it) and calls OnChange.
func (dp *DatePicker) Set(t time.Time) {
	t = dateOnly(t)
	if t.Equal(dateOnly(dp.Value)) && t.IsZero() == dp.Value.IsZero() {
		return
	}
	dp.Value = t
	if dp.OnChange != nil {
		dp.OnChange(t)
	}
	if dp.app != nil {
		dp.app.dirty = true
	}
}

// Draw draws the box at x, y, w wide (ControlH tall) and returns its width.
func (dp *DatePicker) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	dp.app = a
	th := a.theme
	h := a.px(th.ControlH)
	dp.rect = Rect{x, y, w, h}
	if !dp.Disabled {
		on := a.stop(dp.rect, dp.open, nil)
		if on {
			dp.focused = true
		} else if dp.kbOn {
			dp.focused = false
		}
		dp.kbOn = on
	}
	open := dp.isOpen()
	border, tcol := th.Line, th.Text
	switch {
	case dp.Disabled:
		border, tcol = th.Disabled, th.Faint
	case open || dp.focused:
		border = th.Accent
	case c.Hovered(dp.rect):
		border = th.Muted
	}
	a.outline(x, y, w, h, a.px(6), a.px(1), border, th.Field)
	label, lcol := dp.Placeholder, th.Faint
	if !dp.Value.IsZero() {
		label, lcol = dp.Value.Format("2006-01-02"), tcol
	}
	room := w - a.px(12) - a.px(28)
	c.Text(c.Ellipsize(label, room, 13, false), x+a.px(12), y+(h-c.LineHeight(13, false))/2, 13, false, lcol)
	ac := th.Muted
	if dp.Disabled {
		ac = th.Faint
	}
	c.Text("▼", x+w-a.px(22), y+(h-c.LineHeight(9, false))/2, 9, false, ac)
	return w
}

// isOpen reports whether the open popup is this box's calendar.
func (dp *DatePicker) isOpen() bool {
	p := dp.app.popup
	return p != nil && p.cal != nil && p.cal.owner == dp
}

func (dp *DatePicker) open() {
	a := dp.app
	cur := dateOnly(dp.Value)
	if cur.IsZero() {
		cur = dateOnly(a.now())
	}
	cal := &calendar{owner: dp, box: dp.rect, cur: cur}
	a.popup = &popup{x: dp.rect.X, y: dp.rect.Y + dp.rect.H, w: cal.width(a), current: -1, childOf: -1, cal: cal}
}

// Event handles a click on the box and the keys; it reports whether it used
// the event.
func (dp *DatePicker) Event(e Event) bool {
	a := dp.app
	if a == nil || dp.Disabled {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		r := dp.rect
		in := e.X >= r.X && e.X < r.X+r.W && e.Y >= r.Y && e.Y < r.Y+r.H
		dp.focused = in
		if in && e.Button == 1 {
			dp.open()
			return true
		}
	case EventKey:
		if !dp.focused || a.popup != nil {
			return false
		}
		switch {
		case e.Key == scReturn, e.Key == scKPEnter, e.Key == scSpace, e.Key == scF4, e.Alt && e.Key == scDown:
			dp.open()
		case e.Key == scDelete, e.Key == scBackspace:
			dp.Set(time.Time{})
		default:
			return false
		}
		return true
	}
	return false
}

// calendar is the month grid a DatePicker opens, kept in a popup.
type calendar struct {
	owner *DatePicker
	box   Rect      // the box it hangs from
	cur   time.Time // the day the keyboard is on; its month is the one shown
}

// Calendar sizes in logical pixels.
const (
	calCellW = 32
	calCellH = 28
	calPad   = 8
	calHeadH = 32
	calDaysH = 22
)

func (cal *calendar) width(a *App) int32 { return a.px(7*calCellW + 2*calPad) }

func (cal *calendar) height(a *App) int32 {
	return a.px(2*calPad + calHeadH + calDaysH + 6*calCellH)
}

// pick chooses d for the owner and closes the calendar.
func (cal *calendar) pick(a *App, d time.Time) {
	a.popup = nil
	cal.owner.focused = true
	cal.owner.Set(d)
}

// move puts the keyboard on d.
func (cal *calendar) move(a *App, d time.Time) {
	cal.cur = d
	a.dirty = true
}

func (cal *calendar) key(a *App, sc int32) {
	switch sc {
	case scEscape, scF4:
		a.popup = nil
		cal.owner.focused = true
	case scLeft:
		cal.move(a, addDays(cal.cur, -1))
	case scRight:
		cal.move(a, addDays(cal.cur, 1))
	case scUp:
		cal.move(a, addDays(cal.cur, -7))
	case scDown:
		cal.move(a, addDays(cal.cur, 7))
	case scPageUp:
		cal.move(a, addMonths(cal.cur, -1))
	case scPageDown:
		cal.move(a, addMonths(cal.cur, 1))
	case scReturn, scKPEnter, scSpace:
		cal.pick(a, cal.cur)
	}
}

var weekdayNames = [7]string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"}

// draw draws the calendar under (or, short of room, over) its box.
func (cal *calendar) draw(a *App) {
	th := a.theme
	w, h := cal.width(a), cal.height(a)
	x := max(min(cal.box.X, a.w-w-a.px(8)), a.px(8))
	y := cal.box.Y + cal.box.H + a.px(2)
	if y+h > a.h && cal.box.Y-h-a.px(2) >= 0 {
		y = cal.box.Y - h - a.px(2)
	}
	rad, b := a.px(4), max(a.px(1), 1)
	sh := th.Shadow
	if sh.A == 0 {
		sh = RGBA{0, 0, 0, 20}
	}
	for k := int32(1); k <= 3; k++ {
		s := a.px(float64(k))
		a.round(x-s, y-s+a.px(2), w+2*s, h+2*s, rad+s, sh)
	}
	a.round(x-b, y-b, w+2*b, h+2*b, rad, th.Line)
	a.round(x, y, w, h, rad, th.Popup)
	a.onClick(x, y, w, h, func(bool) {}) // a click between cells doesn't close it

	cw, ch, pad := a.px(calCellW), a.px(calCellH), a.px(calPad)
	hr := a.px(3)

	// Header: ‹ Month Year ›
	hy, hh := y+pad, a.px(calHeadH)-a.px(4)
	for i, g := range []string{"‹", "›"} {
		bx := x + pad
		step := -1
		if i == 1 {
			bx, step = x+w-pad-cw, 1
		}
		btn := Rect{bx, hy, cw, hh}
		if a.hovered(btn.X, btn.Y, btn.W, btn.H) {
			a.round(btn.X, btn.Y, btn.W, btn.H, hr, th.Highlight)
		}
		gw := a.textWidth(g, 16, false)
		a.text(g, btn.X+(btn.W-gw)/2, btn.Y+(btn.H-a.lineHeight(16, false))/2, 16, false, th.Text)
		a.onClick(btn.X, btn.Y, btn.W, btn.H, func(bool) { cal.move(a, addMonths(cal.cur, step)) })
	}
	title := cal.cur.Format("January 2006")
	tw := a.textWidth(title, 13, true)
	a.text(title, x+(w-tw)/2, hy+(hh-a.lineHeight(13, true))/2, 13, true, th.Text)

	// Weekday names.
	dy := y + pad + a.px(calHeadH)
	for i, n := range weekdayNames {
		nw := a.textWidth(n, 11, false)
		a.text(n, x+pad+int32(i)*cw+(cw-nw)/2, dy+(a.px(calDaysH)-a.lineHeight(11, false))/2, 11, false, th.Muted)
	}

	// Day cells: six weeks from the Sunday on or before the 1st.
	first := time.Date(cal.cur.Year(), cal.cur.Month(), 1, 0, 0, 0, 0, time.Local)
	start := addDays(first, -int(first.Weekday()))
	gy := dy + a.px(calDaysH)
	today := a.now()
	sel := cal.owner.Value
	for i := range 42 {
		d := addDays(start, i)
		cell := Rect{x + pad + int32(i%7)*cw, gy + int32(i/7)*ch, cw, ch}
		box := Rect{cell.X + a.px(2), cell.Y + a.px(2), cell.W - a.px(4), cell.H - a.px(4)}
		tcol := th.Text
		if d.Month() != cal.cur.Month() {
			tcol = th.Faint
		}
		hover := a.hovered(cell.X, cell.Y, cell.W, cell.H)
		switch {
		case !sel.IsZero() && sameDay(d, sel):
			a.round(box.X, box.Y, box.W, box.H, hr, th.Accent)
			tcol = RGBA{255, 255, 255, 255}
		case sameDay(d, cal.cur):
			a.round(box.X, box.Y, box.W, box.H, hr, th.Highlight)
		case hover:
			a.round(box.X, box.Y, box.W, box.H, hr, th.SurfaceHover)
		}
		if sameDay(d, today) { // a ring in Accent (white when the day is also the filled one)
			inside, ring := th.Popup, th.Accent
			switch {
			case !sel.IsZero() && sameDay(d, sel):
				inside, ring = th.Accent, RGBA{255, 255, 255, 255}
			case sameDay(d, cal.cur):
				inside = th.Highlight
			case hover:
				inside = th.SurfaceHover
			}
			a.outline(box.X, box.Y, box.W, box.H, hr, b, ring, inside)
		}
		s := itoa(d.Day())
		a.text(s, cell.X+(cell.W-a.textWidth(s, 13, false))/2, cell.Y+(cell.H-a.lineHeight(13, false))/2, 13, false, tcol)
		a.onClick(cell.X, cell.Y, cell.W, cell.H, func(bool) { cal.pick(a, d) })
	}
}
