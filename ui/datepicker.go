package ui

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DatePicker is a box showing a date that opens a month calendar under it.
// Value is the chosen day, or the zero Time for none, which shows the format
// as a faint template such as YYYY-MM-DD.
//
// Format is the app's choice of how the date is written, a Go time layout.
// The default, "2006-01-02", is ISO 8601 (2016-12-19). Others: "02/01/2006"
// for DD/MM/YYYY, "01/02/2006" for the US MM/DD/YYYY, "2006.01.02" for
// YYYY.MM.DD, "2/1/2006" for unpadded days and months, and "2 Jan 2006" or
// "Jan 2, 2006" with a month name.
//
// Call Draw from the View's Draw and Event from its Event. The text is
// editable: clicking it starts an edit and opens the calendar, which follows
// what is typed; typing once the box has the keyboard (Tab) edits without
// opening it. In a numeric Format (only 2006, 06, 01, 1, 02, 2 and
// separators) the template shows behind the text, and each typed digit
// replaces the template character in its place. The separators are not
// typed: they are added as a field fills, and a typed separator (/ . -) ends
// the field being typed, padding a single digit with a zero if the layout
// does. Backspace removes the last digit; other characters, and digits past
// the template, are ignored. A Format with month or day names is edited as
// plain text instead, read with Format (the separators / . - are
// interchangeable and leading zeros optional).
//
// Enter, or the box losing the focus, reads the text and sets the date as Set
// does; text that is not a date, or is outside MinDate and MaxDate, is shown
// in red while typed and dropped when committed. Esc cancels, and an empty
// text clears the date.
//
// Clicking the arrow, or F4, Alt+Down, Enter or Space once the box has the
// keyboard, opens the calendar; Delete or Backspace clears the date. In the
// calendar the arrows move the day (Up and Down by a week), PageUp and
// PageDown the month, Enter or Space picks, Esc closes. Clicking the
// "Month Year" title shows the year's months, and clicking the year there
// shows a page of 20 years, so a date far back takes a few clicks: pick the
// year, then the month, then the day. In those views the arrows move, Enter
// or Space picks, and Esc goes back one level. Weeks start on Sunday.
type DatePicker struct {
	Value    time.Time
	Format   string    // the Go time layout of the text; "2006-01-02" (ISO 8601) if empty
	MinDate  time.Time // the earliest day allowed; the zero Time for none
	MaxDate  time.Time // the latest day allowed; the zero Time for none
	Disabled bool
	OnChange func(t time.Time) // the user (or Set) changed Value; the zero Time when cleared
	// OnInvalid is called when typed text that is no date (or one outside
	// MinDate and MaxDate) is committed. The text stays, drawn as invalid, and
	// Value keeps its old day; Invalid and InvalidText report it.
	OnInvalid func(text string)

	app     *App
	rect    Rect
	focused bool
	kbOn    bool // had the Tab focus last frame

	wasOpen  bool // the calendar was open last frame
	keepEdit bool // the calendar was closed by the keyboard: the edit goes on

	editing bool   // the text is being typed
	always  bool   // Set reports a pick of the day already held (a Table cell commits on any pick)
	buf     string // what has been typed
	fresh   bool   // buf is untouched: the next character replaces it
	bad     string // committed text that is no date; kept and shown as invalid
}

// Invalid reports whether the box holds committed text that is no date, which
// Value does not reflect.
func (dp *DatePicker) Invalid() bool { return dp.bad != "" }

// InvalidText is that text, or "".
func (dp *DatePicker) InvalidText() string { return dp.bad }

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

func (dp *DatePicker) layout() string {
	if dp.Format == "" {
		return "2006-01-02"
	}
	return dp.Format
}

// allowed reports whether day d is within MinDate and MaxDate.
func (dp *DatePicker) allowed(d time.Time) bool {
	if lo := dateOnly(dp.MinDate); !lo.IsZero() && d.Before(lo) {
		return false
	}
	if hi := dateOnly(dp.MaxDate); !hi.IsZero() && d.After(hi) {
		return false
	}
	return true
}

// clamp is d moved into MinDate and MaxDate.
func (dp *DatePicker) clamp(d time.Time) time.Time {
	if lo := dateOnly(dp.MinDate); !lo.IsZero() && d.Before(lo) {
		return lo
	}
	if hi := dateOnly(dp.MaxDate); !hi.IsZero() && d.After(hi) {
		return hi
	}
	return d
}

// anyIn reports whether some allowed day lies from first up to, not
// including, end.
func (dp *DatePicker) anyIn(first, end time.Time) bool {
	c := dp.clamp(first)
	return !c.Before(first) && c.Before(end)
}

var lenientLayout = strings.NewReplacer("01", "1", "02", "2")
var lenientSeps = strings.NewReplacer("/", "-", ".", "-")

// parse reads s as a date in Format. The zero Time with ok is empty text.
func (dp *DatePicker) parse(s string) (t time.Time, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, true
	}
	l := dp.layout()
	t, err := time.ParseInLocation(l, s, time.Local)
	if err != nil {
		t, err = time.ParseInLocation(lenientSeps.Replace(lenientLayout.Replace(l)), lenientSeps.Replace(s), time.Local)
	}
	if err != nil {
		return time.Time{}, false
	}
	t = dateOnly(t)
	return t, dp.allowed(t)
}

// Set makes t's day the value (the zero Time clears it) and calls OnChange.
// A day outside MinDate and MaxDate is ignored.
func (dp *DatePicker) Set(t time.Time) {
	dp.editing = false
	dp.bad = ""
	t = dateOnly(t)
	if !t.IsZero() && !dp.allowed(t) {
		return
	}
	if dp.app != nil {
		dp.app.dirty = true
	}
	if !dp.always && t.Equal(dateOnly(dp.Value)) && t.IsZero() == dp.Value.IsZero() {
		return
	}
	dp.Value = t
	if dp.OnChange != nil {
		dp.OnChange(t)
	}
}

// begin starts typing, with the current text selected.
func (dp *DatePicker) begin() {
	dp.editing, dp.fresh = true, true
	dp.buf = ""
	if dp.bad != "" {
		dp.buf = dp.bad
	} else if !dp.Value.IsZero() {
		dp.buf = dp.Value.Format(dp.layout())
	}
	dp.app.dirty = true
}

// commit ends typing, setting the date if the text is one; otherwise the
// old value stays.
func (dp *DatePicker) commit() {
	if !dp.editing {
		return
	}
	dp.editing = false
	dp.app.dirty = true
	if dp.fresh {
		return
	}
	if t, ok := dp.parse(dp.buf); ok {
		dp.Set(t)
	} else if txt := strings.TrimSpace(dp.buf); txt != "" {
		dp.bad = txt
		if dp.OnInvalid != nil {
			dp.OnInvalid(txt)
		}
	}
}

// edited follows the typed text with an open calendar.
func (dp *DatePicker) edited() {
	dp.app.dirty = true
	if !dp.isOpen() {
		return
	}
	cal := dp.app.popup.cal
	if t, ok := dp.parse(dp.buf); ok && !t.IsZero() {
		cal.cur, cal.mode = t, calDays
		return
	}
	// Each field, once finished, moves the calendar to it.
	toks, masked := maskTokens(dp.layout())
	if !masked {
		return
	}
	_, _, vals, done := maskScan(toks, dp.buf)
	y, m, d := cal.cur.Year(), int(cal.cur.Month()), cal.cur.Day()
	for i, t := range toks {
		if t.width == 0 || !done[i] || vals[i] == "" {
			continue
		}
		n, _ := strconv.Atoi(vals[i])
		switch t.field {
		case 'y':
			if t.width == 2 {
				n += 2000
				if n > 2068 {
					n -= 100
				}
			}
			y = n
		case 'm':
			if n >= 1 && n <= 12 {
				m = n
			}
		case 'd':
			if n >= 1 && n <= 31 {
				d = n
			}
		}
	}
	d = min(d, time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day())
	cal.cur, cal.mode = dp.clamp(time.Date(y, time.Month(m), d, 0, 0, 0, 0, cal.cur.Location())), calDays
}

// editKey handles a key while typing; it reports whether it used it.
func (dp *DatePicker) editKey(sc int32) bool {
	switch sc {
	case scReturn, scKPEnter:
		dp.commit()
		dp.app.popup = nil
	case scEscape:
		dp.editing = false
		dp.bad = ""
		dp.app.dirty = true
		if dp.isOpen() && dp.app.popup.cal.mode == calDays {
			dp.app.popup = nil
		}
	case scBackspace:
		if dp.fresh {
			dp.buf, dp.fresh = "", false
		} else if _, masked := maskTokens(dp.layout()); masked {
			dp.buf = maskBack(dp.buf)
		} else if dp.buf != "" {
			_, n := utf8.DecodeLastRuneInString(dp.buf)
			dp.buf = dp.buf[:len(dp.buf)-n]
		}
		dp.edited()
	case scDelete:
		dp.buf, dp.fresh = "", false
		dp.edited()
	default:
		return false
	}
	return true
}

// arrowW is the width of the arrow area that opens the calendar.
func (dp *DatePicker) arrowW() int32 { return dp.app.either(28, 2*cellW) }

// Draw draws the box at x, y, w wide (ControlH tall) and returns its width.
func (dp *DatePicker) Draw(c *Canvas, x, y, w int32) int32 {
	a := c.a
	dp.app = a
	th := a.theme
	h := a.uy(a.metrics().ControlH)
	dp.rect = Rect{x, y, w, h}
	if !dp.Disabled {
		on := a.stop(dp, dp.rect, dp.open, nil)
		if on {
			dp.focused = true
		} else if dp.kbOn {
			dp.focused = false
		}
		dp.kbOn = on
	}
	open := dp.isOpen()
	if dp.wasOpen && !open && dp.editing && !dp.keepEdit {
		// The calendar was dismissed by a click: away from the box, that
		// ends the edit.
		r := dp.rect
		if a.mx < r.X || a.mx >= r.X+r.W || a.my < r.Y || a.my >= r.Y+r.H {
			dp.focused = false
		}
	}
	dp.wasOpen, dp.keepEdit = open, false
	if dp.Disabled {
		dp.editing = false
	} else if !dp.focused && dp.editing {
		dp.commit()
	}
	border, tcol := a.controlLine(), th.Text
	switch {
	case dp.Disabled:
		border, tcol = th.Disabled, th.Faint
	case open || dp.focused:
		border = th.Accent
	case c.Hovered(dp.rect):
		border = th.Muted
	}
	a.border(x, y, w, h, a.deco(6), a.hair(), border, th.Field, !dp.Disabled && (open || dp.focused))
	padL := a.either(12, cellW)
	room := w - padL - dp.arrowW()
	lh := c.LineHeight(13, false)
	ty := y + (h-lh)/2
	if dp.bad != "" && !dp.editing {
		tcol = th.ButtonDanger
	}
	if dp.editing {
		bad := false
		if toks, masked := maskTokens(dp.layout()); masked {
			if i, _, _, _ := maskScan(toks, dp.buf); i < len(toks) {
				bad = maskBad(toks, dp.buf)
			} else {
				_, ok := dp.parse(dp.buf)
				bad = !ok
			}
		} else {
			_, ok := dp.parse(dp.buf)
			bad = !ok
		}
		if bad {
			tcol = th.ButtonDanger
		}
	}
	cx, caret := x+padL, x+padL
	rs := dp.runs()
	{
		v := ""
		for _, r := range rs {
			if !r.Ghost {
				v += r.Text
			}
		}
		a.note(Node{Role: RoleEdit, Name: lang.Date, Value: v, R: dp.rect, Focused: dp.kbOn && !dp.Disabled, Disabled: dp.Disabled, Invoke: dp.open})
	}
	_, masked := maskTokens(dp.layout())
	mono := masked // numeric layouts: fixed-width, so a digit replaces its ghost in place
	if mono {
		lh = c.MonoHeight()
		ty = y + (h-lh)/2
	}
	for _, r := range rs {
		col, txt := tcol, r.Text
		if r.Ghost {
			col = a.placeholder()
		}
		var tw int32
		if mono {
			tw = c.MonoWidth(txt)
		} else {
			if !r.Ghost && len(rs) == 1 {
				txt = c.Ellipsize(txt, room, 13, false)
			}
			tw = c.TextWidth(txt, 13, false)
		}
		if dp.editing && dp.fresh && !r.Ghost {
			c.Fill(Rect{cx, ty, tw, lh}, th.Highlight)
		}
		if mono {
			c.MonoText(txt, cx, ty, col)
		} else {
			c.Text(txt, cx, ty, 13, false, col)
		}
		cx += tw
		if !r.Ghost {
			caret = cx
		}
	}
	if dp.editing && (!dp.fresh || dp.buf == "") {
		a.caret(Rect{caret, ty, a.hair(), lh}, tcol)
	}
	ac := th.Muted
	if dp.Disabled {
		ac = th.Faint
	}
	c.Text("▼", x+w-a.either(22, 2*cellW), y+(h-c.LineHeight(9, false))/2, 9, false, ac)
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
	if dp.editing {
		if t, ok := dp.parse(dp.buf); ok && !t.IsZero() {
			cur = t
		}
	}
	if cur.IsZero() {
		cur = dateOnly(a.now())
	}
	cal := &calendar{owner: dp, box: dp.rect, cur: dp.clamp(cur)}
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
		if !in {
			dp.commit()
			return false
		}
		if e.Button != 1 {
			return false
		}
		if e.X >= r.X+r.W-dp.arrowW() {
			dp.open()
		} else {
			if !dp.editing {
				dp.begin()
			}
			dp.open()
		}
		return true
	case EventText:
		if !dp.focused || a.popup != nil && !dp.isOpen() {
			return false
		}
		ok := false
		toks, masked := maskTokens(dp.layout())
		for _, r := range e.Text {
			if masked {
				switch {
				case r >= '0' && r <= '9':
					if !dp.editing {
						dp.begin()
					}
					if dp.fresh {
						dp.buf, dp.fresh = "", false
					}
					dp.buf = maskDigit(toks, dp.buf, byte(r))
					ok = true
				case dp.editing && !dp.fresh && isMaskSep(toks, r):
					dp.buf = maskSep(toks, dp.buf)
					ok = true
				}
				continue
			}
			if r < 0x20 || r == 0x7f || r == ' ' && !dp.editing {
				continue
			}
			if !dp.editing {
				dp.begin()
			}
			if dp.fresh {
				dp.buf, dp.fresh = "", false
			}
			dp.buf += string(r)
			ok = true
		}
		if ok {
			dp.edited()
		}
		return ok
	case EventKey:
		if !dp.focused || a.popup != nil {
			return false
		}
		if dp.editing && dp.editKey(e.Key) {
			return true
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

// Views of the calendar.
const (
	calDays = iota
	calMonths
	calYears
)

// calendar is the month grid a DatePicker opens, kept in a popup.
type calendar struct {
	owner *DatePicker
	box   Rect      // the box it hangs from
	cur   time.Time // the day the keyboard is on; its month is the one shown
	mode  int       // calDays, calMonths or calYears
}

// Calendar sizes in logical pixels.
const (
	calCellW = 32
	calCellH = 28
	calPad   = 8
	calHeadH = 32
	calDaysH = 22

	calYearCols = 4
	calYearRows = 5
	calYearsPer = calYearCols * calYearRows
)

// calDims is the calendar's cell width and height, its padding either way
// and the height of its header and weekday row, in device pixels. In a
// terminal every row is one cell row.
func (a *App) calDims() (cw, ch, padX, padY, headH, daysH int32) {
	if a.rd.cell {
		return 4 * cellW, cellH, cellW, 0, cellH, cellH
	}
	return a.px(calCellW), a.px(calCellH), a.px(calPad), a.px(calPad), a.px(calHeadH), a.px(calDaysH)
}

func (cal *calendar) width(a *App) int32 {
	if a.rd.cell {
		cw, _, padX, _, _, _ := a.calDims()
		return 7*cw + 2*padX
	}
	return a.px(7*calCellW + 2*calPad)
}

func (cal *calendar) height(a *App) int32 {
	if a.rd.cell {
		_, ch, _, padY, headH, daysH := a.calDims()
		return 2*padY + headH + daysH + 6*ch
	}
	return a.px(2*calPad + calHeadH + calDaysH + 6*calCellH)
}

// pick chooses d for the owner and closes the calendar.
func (cal *calendar) pick(a *App, d time.Time) {
	if !cal.owner.allowed(d) {
		return
	}
	a.popup = nil
	cal.owner.focused = true
	cal.owner.Set(d)
}

// move puts the keyboard on d, kept within the allowed days.
func (cal *calendar) move(a *App, d time.Time) {
	cal.cur = cal.owner.clamp(d)
	a.dirty = true
}

// yearStart is the first year of the page of years that holds y.
func yearStart(y int) int { return y - ((y%calYearsPer)+calYearsPer)%calYearsPer }

// back goes up one level, or closes from the day view.
func (cal *calendar) back(a *App) {
	if cal.mode == calDays {
		a.popup = nil
		cal.owner.focused = true
		return
	}
	cal.mode--
	a.dirty = true
}

func (cal *calendar) key(a *App, sc int32) {
	if dp := cal.owner; dp.editing {
		if dp.editKey(sc) {
			return
		}
		switch sc {
		case scLeft, scRight, scUp, scDown, scPageUp, scPageDown:
			dp.editing = false // the arrows take over
		case scF4:
		default:
			return // a character key: its text event types it
		}
	}
	switch sc {
	case scF4:
		a.popup = nil
		cal.owner.focused = true
		cal.owner.keepEdit = true
		return
	case scEscape:
		cal.back(a)
		return
	case scReturn, scKPEnter, scSpace:
		switch cal.mode {
		case calDays:
			cal.pick(a, cal.cur)
		default:
			cal.mode--
			a.dirty = true
		}
		return
	}
	// Steps in days, months and years for the horizontal, vertical and paging keys.
	var h, v, pg int
	switch cal.mode {
	case calDays:
		h, v, pg = 1, 7, 0
	case calMonths:
		h, v, pg = 1, 3, 12
	default:
		h, v, pg = 12, 12*calYearCols, 12*calYearsPer
	}
	step := func(n int) {
		if cal.mode == calDays {
			cal.move(a, addDays(cal.cur, n))
		} else {
			cal.move(a, addMonths(cal.cur, n))
		}
	}
	switch sc {
	case scLeft:
		step(-h)
	case scRight:
		step(h)
	case scUp:
		step(-v)
	case scDown:
		step(v)
	case scHome, scEnd:
		// The first or last day of the month, or month of the year; the year
		// grid has no such edge.
		c := cal.cur
		switch {
		case cal.mode == calDays && sc == scHome:
			cal.move(a, addDays(c, 1-c.Day()))
		case cal.mode == calDays:
			cal.move(a, addDays(c, daysIn(c.Year(), c.Month())-c.Day()))
		case cal.mode == calMonths:
			to := time.December
			if sc == scHome {
				to = time.January
			}
			cal.move(a, addMonths(c, int(to-c.Month())))
		}
	case scPageUp:
		if cal.mode == calDays {
			cal.move(a, addMonths(cal.cur, -1))
		} else {
			step(-pg)
		}
	case scPageDown:
		if cal.mode == calDays {
			cal.move(a, addMonths(cal.cur, 1))
		} else {
			step(pg)
		}
	}
}

// draw draws the calendar under (or, short of room, over) its box.
func (cal *calendar) draw(a *App) {
	th := a.theme
	dp := cal.owner
	w, h := cal.width(a), cal.height(a)
	edge, gap := a.deco(8), a.deco(2)
	x := max(min(cal.box.X, a.win.w-w-edge), edge)
	y := cal.box.Y + cal.box.H + gap
	if y+h > a.win.h && cal.box.Y-h-gap >= 0 {
		y = cal.box.Y - h - gap
	}
	rad, b := a.deco(4), a.hair()
	a.dropShadow(x, y, w, h, rad)
	a.round(x-b, y-b, w+2*b, h+2*b, rad, th.Line)
	a.round(x, y, w, h, rad, th.Popup)
	a.onClick(x, y, w, h, func(bool) {}) // a click between cells doesn't close it

	cw, ch, padX, pad, headH, daysH := a.calDims()
	hr := a.deco(3)

	// Header: ‹ title ›
	hy, hh := y+pad, headH-a.deco(4)
	for i, g := range []string{"‹", "›"} {
		bx := x + padX
		step := -1
		if i == 1 {
			bx, step = x+w-padX-cw, 1
		}
		btn := Rect{bx, hy, cw, hh}
		if a.hovered(btn.X, btn.Y, btn.W, btn.H) {
			a.round(btn.X, btn.Y, btn.W, btn.H, hr, th.Highlight)
		}
		name := [2]string{lang.Previous, lang.Next}[i]
		a.note(Node{Role: RoleButton, Name: name, R: btn, Invoke: func() {
			switch cal.mode {
			case calDays:
				cal.move(a, addMonths(cal.cur, step))
			case calMonths:
				cal.move(a, addMonths(cal.cur, 12*step))
			default:
				cal.move(a, addMonths(cal.cur, 12*calYearsPer*step))
			}
		}})
		gw := a.textWidth(g, 16, false)
		a.text(g, btn.X+(btn.W-gw)/2, btn.Y+(btn.H-a.lineHeight(16, false))/2, 16, false, th.Text)
		a.onClick(btn.X, btn.Y, btn.W, btn.H, func(bool) {
			switch cal.mode {
			case calDays:
				cal.move(a, addMonths(cal.cur, step))
			case calMonths:
				cal.move(a, addMonths(cal.cur, 12*step))
			default:
				cal.move(a, addMonths(cal.cur, 12*calYearsPer*step))
			}
		})
	}
	var title string
	switch cal.mode {
	case calDays:
		title = lang.Calendar.format(cal.cur, lang.Calendar.Title)
	case calMonths:
		title = itoa(cal.cur.Year())
	default:
		ys := yearStart(cal.cur.Year())
		title = itoa(ys) + "–" + itoa(ys+calYearsPer-1)
	}
	tw := a.textWidth(title, 13, true)
	if cal.mode != calYears {
		tr := Rect{x + padX + cw, hy, w - 2*padX - 2*cw, hh}
		if a.hovered(tr.X, tr.Y, tr.W, tr.H) {
			a.round(tr.X, tr.Y, tr.W, tr.H, hr, th.Highlight)
		}
		a.onClick(tr.X, tr.Y, tr.W, tr.H, func(bool) { cal.mode++; a.dirty = true })
	}
	a.text(title, x+(w-tw)/2, hy+(hh-a.lineHeight(13, true))/2, 13, true, th.Text)

	body := Rect{x + padX, y + pad + headH, 7 * cw, daysH + 6*ch}
	switch cal.mode {
	case calMonths:
		cal.drawGrid(a, body, 3, 4, func(i int) (string, bool, bool, func()) {
			first := time.Date(cal.cur.Year(), time.Month(i+1), 1, 0, 0, 0, 0, time.Local)
			sel := !dp.Value.IsZero() && dp.Value.Year() == first.Year() && dp.Value.Month() == first.Month()
			ok := dp.anyIn(first, first.AddDate(0, 1, 0))
			return lang.Calendar.MonthsAbb[i], sel, ok, func() { cal.move(a, addMonths(cal.cur, i+1-int(cal.cur.Month()))); cal.mode = calDays }
		}, func(i int) bool { return i+1 == int(cal.cur.Month()) })
		return
	case calYears:
		ys := yearStart(cal.cur.Year())
		cal.drawGrid(a, body, calYearCols, calYearRows, func(i int) (string, bool, bool, func()) {
			yr := ys + i
			first := time.Date(yr, 1, 1, 0, 0, 0, 0, time.Local)
			sel := !dp.Value.IsZero() && dp.Value.Year() == yr
			ok := dp.anyIn(first, first.AddDate(1, 0, 0))
			return itoa(yr), sel, ok, func() { cal.move(a, addMonths(cal.cur, 12*(yr-cal.cur.Year()))); cal.mode = calMonths }
		}, func(i int) bool { return ys+i == cal.cur.Year() })
		return
	}

	// Weekday names.
	dy := y + pad + headH
	for i, n := range lang.Calendar.WeekAbb {
		nw := a.textWidth(n, 11, false)
		a.text(n, x+padX+int32(i)*cw+(cw-nw)/2, dy+(daysH-a.lineHeight(11, false))/2, 11, false, th.Muted)
	}

	// Day cells: six weeks from the Sunday on or before the 1st.
	first := time.Date(cal.cur.Year(), cal.cur.Month(), 1, 0, 0, 0, 0, time.Local)
	start := addDays(first, -int(first.Weekday()))
	gy := dy + daysH
	today := a.now()
	sel := cal.owner.Value
	for i := range 42 {
		d := addDays(start, i)
		ok := dp.allowed(d)
		cell := Rect{x + padX + int32(i%7)*cw, gy + int32(i/7)*ch, cw, ch}
		in := a.deco(2)
		box := Rect{cell.X + in, cell.Y + in, cell.W - 2*in, cell.H - 2*in}
		tcol := th.Text
		if d.Month() != cal.cur.Month() {
			tcol = th.Faint
		}
		if !ok {
			tcol = th.Disabled
		}
		hover := ok && a.hovered(cell.X, cell.Y, cell.W, cell.H)
		switch {
		case !sel.IsZero() && sameDay(d, sel):
			a.round(box.X, box.Y, box.W, box.H, hr, th.Accent)
			tcol = a.onAccent()
		case sameDay(d, cal.cur):
			a.round(box.X, box.Y, box.W, box.H, hr, th.Highlight)
		case hover:
			a.round(box.X, box.Y, box.W, box.H, hr, th.SurfaceHover)
		}
		if sameDay(d, today) { // a ring in Accent (white when the day is also the filled one)
			inside, ring := th.Popup, th.Accent
			switch {
			case !sel.IsZero() && sameDay(d, sel):
				inside, ring = th.Accent, a.onAccent()
			case sameDay(d, cal.cur):
				inside = th.Highlight
			case hover:
				inside = th.SurfaceHover
			}
			a.outline(box.X, box.Y, box.W, box.H, hr, b, ring, inside)
		}
		s := itoa(d.Day())
		{
			d := d
			var inv func()
			if ok {
				inv = func() { cal.pick(a, d) }
			}
			a.note(Node{Role: RoleListItem, Name: lang.Calendar.format(d, lang.Calendar.Long), R: cell, Focused: sameDay(d, cal.cur), Selected: !sel.IsZero() && sameDay(d, sel), Disabled: !ok, Invoke: inv})
		}
		a.text(s, cell.X+(cell.W-a.textWidth(s, 13, false))/2, cell.Y+(cell.H-a.lineHeight(13, false))/2, 13, false, tcol)
		if ok {
			a.onClick(cell.X, cell.Y, cell.W, cell.H, func(bool) { cal.pick(a, d) })
		}
	}
}

// drawGrid draws a cols x rows grid of labelled cells over body, for the
// month and year views. item gives cell i's label, whether it is the chosen
// one, whether it may be picked, and what picking does; kb says which cell
// the keyboard is on.
func (cal *calendar) drawGrid(a *App, body Rect, cols, rows int, item func(i int) (string, bool, bool, func()), kb func(i int) bool) {
	th := a.theme
	cw, ch := body.W/int32(cols), body.H/int32(rows)
	hr := a.deco(3)
	for i := range cols * rows {
		label, sel, ok, pick := item(i)
		cell := Rect{body.X + int32(i%cols)*cw, body.Y + int32(i/cols)*ch, cw, ch}
		in := a.deco(3)
		box := Rect{cell.X + in, cell.Y + in, cell.W - 2*in, cell.H - 2*in}
		tcol := th.Text
		if !ok {
			tcol = th.Disabled
		}
		switch {
		case sel:
			a.round(box.X, box.Y, box.W, box.H, hr, th.Accent)
			tcol = a.onAccent()
		case kb(i):
			a.round(box.X, box.Y, box.W, box.H, hr, th.Highlight)
		case ok && a.hovered(cell.X, cell.Y, cell.W, cell.H):
			a.round(box.X, box.Y, box.W, box.H, hr, th.SurfaceHover)
		}
		a.note(Node{Role: RoleListItem, Name: label, R: cell, Focused: kb(i), Selected: sel, Disabled: !ok, Invoke: pick})
		a.text(label, cell.X+(cell.W-a.textWidth(label, 13, false))/2, cell.Y+(cell.H-a.lineHeight(13, false))/2, 13, false, tcol)
		if ok {
			a.onClick(cell.X, cell.Y, cell.W, cell.H, func(bool) { pick(); a.dirty = true })
		}
	}
}
