package ui

import (
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.Local) }

func TestDateMaths(t *testing.T) {
	for _, c := range []struct {
		y    int
		m    time.Month
		want int
	}{{2023, 2, 28}, {2024, 2, 29}, {1900, 2, 28}, {2000, 2, 29}, {2024, 4, 30}, {2024, 12, 31}} {
		if got := daysIn(c.y, c.m); got != c.want {
			t.Errorf("daysIn(%d, %v) = %d, want %d", c.y, c.m, got, c.want)
		}
	}
	for _, c := range []struct {
		from time.Time
		n    int
		want time.Time
	}{
		{day(2024, 1, 31), 1, day(2024, 2, 29)},
		{day(2023, 1, 31), 1, day(2023, 2, 28)},
		{day(2024, 12, 15), 1, day(2025, 1, 15)},
		{day(2025, 1, 15), -1, day(2024, 12, 15)},
		{day(2024, 3, 31), -1, day(2024, 2, 29)},
		{day(2024, 5, 31), 13, day(2025, 6, 30)},
		{day(2024, 2, 29), 12, day(2025, 2, 28)},
		{day(2024, 1, 10), -25, day(2021, 12, 10)},
	} {
		if got := addMonths(c.from, c.n); !got.Equal(c.want) {
			t.Errorf("addMonths(%v, %d) = %v, want %v", c.from.Format("2006-01-02"), c.n, got.Format("2006-01-02"), c.want.Format("2006-01-02"))
		}
	}
	if got := addDays(day(2024, 2, 28), 2); !got.Equal(day(2024, 3, 1)) {
		t.Errorf("leap February: %v", got)
	}
	if got := addDays(day(2024, 1, 1), -1); !got.Equal(day(2023, 12, 31)) {
		t.Errorf("year back: %v", got)
	}
	if got := addDays(day(2023, 12, 25), 7); !got.Equal(day(2024, 1, 1)) {
		t.Errorf("year forward: %v", got)
	}
}

type dateView struct{ dp *DatePicker }

func (v dateView) Draw(c *Canvas, r Rect) { v.dp.Draw(c, r.X+10, r.Y+10, 160) }
func (v dateView) Event(e Event) bool     { return v.dp.Event(e) }

func newDateSim(v time.Time) (*Sim, *DatePicker, *[]time.Time) {
	var got []time.Time
	dp := &DatePicker{Value: v, OnChange: func(t time.Time) { got = append(got, t) }}
	return NewSim(Config{Root: dateView{dp}}, 300, 400), dp, &got
}

func TestDatePickerPickWithMouse(t *testing.T) {
	s, dp, got := newDateSim(day(2024, 2, 15))
	if !s.Has("2024-02-15") {
		t.Fatal("value not shown")
	}
	s.Click(dateArrowX, 20)
	if !dp.isOpen() || !s.Has("February 2024") {
		t.Fatalf("click did not open the calendar: %s", s.Dump())
	}
	s.ClickText("20")
	if !dp.Value.Equal(day(2024, 2, 20)) || len(*got) != 1 || !(*got)[0].Equal(day(2024, 2, 20)) {
		t.Fatalf("value %v, changes %v", dp.Value, *got)
	}
	if s.App().popup != nil || !s.Has("2024-02-20") {
		t.Fatal("calendar should close and show the date")
	}
	if h, m, sec := dp.Value.Clock(); h+m+sec != 0 {
		t.Fatal("value is not midnight")
	}
}

func TestDatePickerMonthButtons(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	s.Click(dateArrowX, 20)
	s.ClickText("›")
	if !s.Has("March 2024") || !dp.isOpen() {
		t.Fatalf("next month: %s", s.Dump())
	}
	s.ClickText("‹")
	s.ClickText("‹")
	if !s.Has("January 2024") {
		t.Fatalf("previous month twice: %s", s.Dump())
	}
	s.ClickText("17") // Jan 17; the grid shows no other 17
	if !dp.Value.Equal(day(2024, 1, 17)) {
		t.Fatalf("value %v", dp.Value)
	}
}

func TestDatePickerKeys(t *testing.T) {
	s, dp, got := newDateSim(day(2024, 2, 15))
	s.Key(scF4)
	if dp.isOpen() {
		t.Fatal("keys work before the box has focus")
	}
	s.Click(dateArrowX, 20)
	s.Key(scEscape)
	if s.App().popup != nil || len(*got) != 0 {
		t.Fatal("escape should close without picking")
	}
	s.Key(scDown, "alt")
	if !dp.isOpen() {
		t.Fatal("alt+down should open")
	}
	s.Key(scRight) // 16
	s.Key(scDown)  // 23
	s.Key(scPageDown)
	if !s.Has("March 2024") {
		t.Fatalf("page down: %s", s.Dump())
	}
	s.Key(scReturn)
	if !dp.Value.Equal(day(2024, 3, 23)) || s.App().popup != nil {
		t.Fatalf("enter: %v", dp.Value)
	}
	s.Key(scSpace)
	for range 31 { // from 23 March back past the 1st
		s.Key(scLeft)
	}
	s.Key(scUp)
	s.Key(scPageUp)
	s.Key(scReturn)
	// 23 Mar - 31 days = 21 Feb; - 7 = 14 Feb; - 1 month = 14 Jan
	if !dp.Value.Equal(day(2024, 1, 14)) {
		t.Fatalf("walk back: %v", dp.Value)
	}
	s.Key(scDelete)
	if !dp.Value.IsZero() || !s.Has("YYYY-MM-DD") || len(*got) != 3 || !(*got)[2].IsZero() {
		t.Fatalf("delete: %v %v", dp.Value, *got)
	}
}

func TestDatePickerOpensOnTodayWithoutValue(t *testing.T) {
	s, dp, _ := newDateSim(time.Time{})
	if !s.Has("YYYY-MM-DD") {
		t.Fatal("placeholder not shown")
	}
	s.Click(dateArrowX, 20)
	if want := s.App().now().Format("January 2006"); !s.Has(want) {
		t.Fatalf("calendar should show %q: %s", want, s.Dump())
	}
	s.Key(scEscape)
	if !dp.Value.IsZero() {
		t.Fatal("escape set a value")
	}
}

func TestDatePickerDisabled(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	dp.Disabled = true
	s.Click(dateArrowX, 20)
	if s.App().popup != nil {
		t.Fatal("a disabled box opened")
	}
}

func TestDatePickerLightTheme(t *testing.T) {
	lt := LightTheme()
	dp := &DatePicker{Value: day(2024, 2, 15)}
	s := NewSim(Config{Root: dateView{dp}, Theme: &lt}, 300, 400)
	s.Click(dateArrowX, 20)
	if !s.Has("February 2024") {
		t.Fatal("calendar not shown in the light theme")
	}
}

func TestDatePickerHomeEnd(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	s.Click(dateArrowX, 20)
	s.Key(scEnd)
	s.Key(scReturn)
	if !dp.Value.Equal(day(2024, 2, 29)) {
		t.Fatalf("end: %v", dp.Value)
	}
	s.Key(scSpace)
	s.Key(scHome)
	s.Key(scReturn)
	if !dp.Value.Equal(day(2024, 2, 1)) {
		t.Fatalf("home: %v", dp.Value)
	}
}
