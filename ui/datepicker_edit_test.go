package ui

import (
	"testing"
	"time"
)

// dateArrowX is where the ▼ of newDateSim's box is.
const dateArrowX = 160

// dateText is where to click newDateSim's box to edit the text.
const dateTextX = 40

func TestDatePickerTypedEntry(t *testing.T) {
	s, dp, got := newDateSim(day(2024, 2, 15))
	s.Click(dateTextX, 20)
	if !dp.editing || !dp.isOpen() {
		t.Fatal("clicking the text should edit and open the calendar")
	}
	s.Type("1985-07-04")
	s.Key(scReturn)
	if !dp.Value.Equal(day(1985, 7, 4)) || len(*got) != 1 || dp.editing || !s.Has("1985-07-04") {
		t.Fatalf("typed: %v %v", dp.Value, *got)
	}
	// Lenient separators and no leading zeros.
	s.Click(dateTextX, 20)
	s.Type("1990/3.9")
	s.Key(scReturn)
	if !dp.Value.Equal(day(1990, 3, 9)) {
		t.Fatalf("lenient: %v", dp.Value)
	}
	// Backspace edits the text rather than clearing the value.
	s.Click(dateTextX, 20)
	s.Type("1991-01-0")
	s.Type("2")
	s.Key(scBackspace)
	s.Type("5")
	s.Key(scReturn)
	if !dp.Value.Equal(day(1991, 1, 5)) {
		t.Fatalf("backspace: %v", dp.Value)
	}
}

func TestDatePickerTypedInvalidAndEsc(t *testing.T) {
	s, dp, got := newDateSim(day(2024, 2, 15))
	bad := &[]string{}
	dp.OnInvalid = func(t string) { *bad = append(*bad, t) }
	s.Click(dateTextX, 20)
	s.Type("2024-02-31")
	s.Key(scReturn)
	if !dp.Value.Equal(day(2024, 2, 15)) || len(*got) != 0 || dp.editing || !dp.Invalid() ||
		dp.InvalidText() != "2024-02-31" || !s.Has("2024-02-31") {
		t.Fatalf("invalid should stay as typed: %v %v %q", dp.Value, *got, dp.InvalidText())
	}
	s.Click(dateTextX, 20)
	s.Type("2023-02-29")
	s.Click(250, 300) // loses focus: invalid, kept
	if !dp.Value.Equal(day(2024, 2, 15)) || dp.editing || dp.InvalidText() != "2023-02-29" || len(*bad) != 2 {
		t.Fatalf("blur: %v %q %v", dp.Value, dp.InvalidText(), *bad)
	}
	s.Click(dateTextX, 20)
	s.Type("2000-01-01")
	s.Key(scEscape)
	if !dp.Value.Equal(day(2024, 2, 15)) || dp.editing || len(*got) != 0 || dp.Invalid() || !s.Has("2024-02-15") {
		t.Fatalf("esc: %v", dp.Value)
	}
	// Losing focus with valid text commits.
	s.Click(dateTextX, 20)
	s.Type("2001-02-03")
	s.Click(250, 300)
	if !dp.Value.Equal(day(2001, 2, 3)) || len(*got) != 1 || dp.Invalid() {
		t.Fatalf("blur commit: %v", dp.Value)
	}
	// Clearing the text clears the value.
	s.Click(dateTextX, 20)
	s.Key(scBackspace)
	s.Key(scReturn)
	if !dp.Value.IsZero() || len(*got) != 2 || !s.Has("YYYY-MM-DD") {
		t.Fatalf("clear: %v %v", dp.Value, *got)
	}
}

func TestDatePickerTypeWithKeyboardFocus(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	s.Click(dateArrowX, 20)
	s.Key(scEscape) // closed; the box keeps the keyboard
	s.Type("1999-12-31")
	s.Key(scReturn)
	if !dp.Value.Equal(day(1999, 12, 31)) {
		t.Fatalf("typing with focus: %v", dp.Value)
	}
}

func TestDatePickerFormat(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	dp.Format = "02/01/2006"
	s.Frame()
	if !s.Has("15/02/2024") {
		t.Fatalf("format: %s", s.Dump())
	}
	s.Click(dateTextX, 20)
	s.Type("04-07-1985")
	s.Key(scReturn)
	if !dp.Value.Equal(day(1985, 7, 4)) {
		t.Fatalf("day first: %v", dp.Value)
	}
	dp.Format = "Jan 2, 2006"
	s.Frame()
	if !s.Has("Jul 4, 1985") {
		t.Fatalf("named month: %s", s.Dump())
	}
	s.Click(dateTextX, 20)
	s.Type("Mar 9, 1970")
	s.Key(scReturn)
	if !dp.Value.Equal(day(1970, 3, 9)) {
		t.Fatalf("named month typed: %v", dp.Value)
	}
}

func TestDatePickerCalendarFollowsText(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	s.Click(dateArrowX, 20)
	s.Type("1985-07-04")
	if !dp.isOpen() || !s.Has("July 1985") {
		t.Fatalf("calendar did not follow: %s", s.Dump())
	}
	s.Key(scReturn)
	if !dp.Value.Equal(day(1985, 7, 4)) || s.App().popup != nil {
		t.Fatalf("enter: %v", dp.Value)
	}
}

func TestDatePickerDrilldown(t *testing.T) {
	s, dp, got := newDateSim(day(2024, 2, 15))
	s.Click(dateArrowX, 20)
	if err := s.ClickText("February 2024"); err != nil {
		t.Fatal(err)
	}
	if !s.Has("Jan") || !s.Has("Dec") {
		t.Fatalf("month view: %s", s.Dump())
	}
	if err := s.ClickText("2024"); err != nil {
		t.Fatal(err)
	}
	if !s.Has("2020–2039") {
		t.Fatalf("year view: %s", s.Dump())
	}
	s.ClickText("‹")
	s.ClickText("‹")
	if !s.Has("1980–1999") {
		t.Fatalf("paging: %s", s.Dump())
	}
	s.ClickText("1984")
	if !s.Has("1984") || !s.Has("Jun") {
		t.Fatalf("back to months: %s", s.Dump())
	}
	s.ClickText("Jun")
	if !s.Has("June 1984") {
		t.Fatalf("back to days: %s", s.Dump())
	}
	s.ClickText("9")
	if !dp.Value.Equal(day(1984, 6, 9)) || len(*got) != 1 {
		t.Fatalf("pick: %v", dp.Value)
	}
}

func TestDatePickerDrilldownKeys(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	s.Click(dateArrowX, 20)
	s.ClickText("February 2024")
	s.Key(scRight) // March
	s.Key(scDown)  // June
	s.Key(scPageUp)
	if !s.Has("2023") {
		t.Fatalf("page up a year: %s", s.Dump())
	}
	s.ClickText("2023") // year grid
	s.Key(scLeft)       // 2022
	s.Key(scUp)         // 2018
	s.Key(scReturn)     // months of 2018
	s.Key(scReturn)     // days of June 2018
	if !s.Has("June 2018") {
		t.Fatalf("keys: %s", s.Dump())
	}
	s.ClickText("June 2018")
	s.Key(scEscape) // back to days
	if !s.Has("June 2018") || !dp.isOpen() {
		t.Fatalf("esc from months: %s", s.Dump())
	}
	s.ClickText("June 2018")
	s.ClickText("2018")
	s.Key(scEscape)
	s.Key(scEscape)
	s.Key(scEscape)
	if dp.isOpen() || !dp.Value.Equal(day(2024, 2, 15)) {
		t.Fatal("esc should walk back and close")
	}
}

func TestDatePickerMinMax(t *testing.T) {
	s, dp, got := newDateSim(day(2024, 2, 15))
	dp.MinDate, dp.MaxDate = day(2024, 2, 10), day(2024, 2, 20)
	s.Click(dateTextX, 20)
	s.Type("2024-02-25")
	s.Key(scReturn)
	if !dp.Value.Equal(day(2024, 2, 15)) || len(*got) != 0 {
		t.Fatalf("typed past max: %v", dp.Value)
	}
	s.Click(dateTextX, 20)
	s.Type("2024-02-05")
	s.Key(scReturn)
	if !dp.Value.Equal(day(2024, 2, 15)) {
		t.Fatalf("typed before min: %v", dp.Value)
	}
	s.Click(dateArrowX, 20)
	s.ClickText("25") // greyed: no effect
	if !dp.isOpen() || len(*got) != 0 {
		t.Fatalf("clicked a day past max: %v", dp.Value)
	}
	s.ClickText("20")
	if !dp.Value.Equal(day(2024, 2, 20)) {
		t.Fatalf("pick inside: %v", dp.Value)
	}
	dp.Set(day(2020, 1, 1)) // Set rejects too
	if !dp.Value.Equal(day(2024, 2, 20)) {
		t.Fatalf("Set outside: %v", dp.Value)
	}
	// The keyboard stays inside the range.
	s.Click(dateArrowX, 20)
	for range 20 {
		s.Key(scRight)
	}
	s.Key(scPageDown)
	s.Key(scReturn)
	if !dp.Value.Equal(day(2024, 2, 20)) {
		t.Fatalf("keys past max: %v", dp.Value)
	}
	// Years outside the range cannot be picked.
	s.Click(dateArrowX, 20)
	s.ClickText("February 2024")
	s.ClickText("2024")
	s.ClickText("2022")
	if !s.Has("2020–2039") {
		t.Fatalf("picked a year before min: %s", s.Dump())
	}
	_ = time.Time{}
}

func TestDatePickerInvalidClearsOnValid(t *testing.T) {
	s, dp, got := newDateSim(day(2024, 2, 15))
	s.Click(dateTextX, 20)
	s.Type("2024-02-31")
	s.Key(scReturn)
	if !dp.Invalid() {
		t.Fatal("not invalid")
	}
	s.Click(dateTextX, 20) // editing starts from the invalid text, selected
	s.Type("2024-02-28")
	s.Key(scReturn)
	if dp.Invalid() || !dp.Value.Equal(day(2024, 2, 28)) || len(*got) != 1 {
		t.Fatalf("%v %q %v", dp.Value, dp.InvalidText(), *got)
	}
	dp.bad = "x"
	dp.Set(day(2024, 3, 1))
	if dp.Invalid() {
		t.Fatal("Set keeps the invalid text")
	}
}
