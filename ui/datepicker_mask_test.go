package ui

import (
	"reflect"
	"testing"
	"time"
)

func time0() time.Time { return time.Time{} }

func runsOf(dp *DatePicker) []dateRun { return dp.runs() }

func TestDatePickerDefaultGhost(t *testing.T) {
	s, dp, _ := newDateSim(time0())
	if !s.Has("YYYY-MM-DD") {
		t.Fatalf("no ghost: %s", s.Dump())
	}
	if got := runsOf(dp); !reflect.DeepEqual(got, []dateRun{{"YYYY-MM-DD", true}}) {
		t.Fatalf("runs %v", got)
	}
}

func TestDatePickerMaskTyping(t *testing.T) {
	s, dp, _ := newDateSim(time0())
	s.Click(dateArrowX, 20)
	s.Key(scEscape) // the box keeps the keyboard, calendar closed
	s.Type("2016")
	if dp.buf != "2016-" || dp.isOpen() {
		t.Fatalf("buf %q open %v", dp.buf, dp.isOpen())
	}
	s.Type("1")
	want := []dateRun{{"2016-1", false}, {"M-DD", true}}
	if got := runsOf(dp); !reflect.DeepEqual(got, want) {
		t.Fatalf("runs %v", got)
	}
	// Non-digits and a typed separator in the wrong place are ignored.
	s.Type("x ")
	if dp.buf != "2016-1" {
		t.Fatalf("buf %q", dp.buf)
	}
	// A typed separator pads and advances.
	s.Type("-")
	if dp.buf != "2016-01-" {
		t.Fatalf("pad: %q", dp.buf)
	}
	s.Type("23")
	if dp.buf != "2016-01-23" {
		t.Fatalf("buf %q", dp.buf)
	}
	s.Type("99") // past the template
	if dp.buf != "2016-01-23" {
		t.Fatalf("overflow %q", dp.buf)
	}
	if got := runsOf(dp); len(got) != 1 || got[0].Ghost {
		t.Fatalf("runs %v", got)
	}
	s.Key(scReturn)
	if !dp.Value.Equal(day(2016, 1, 23)) {
		t.Fatalf("value %v", dp.Value)
	}
}

func TestDatePickerMaskBackspace(t *testing.T) {
	s, dp, _ := newDateSim(time0())
	s.Click(40, 20)
	s.Type("2016-1")
	s.Key(scBackspace)
	if dp.buf != "2016-" {
		t.Fatalf("buf %q", dp.buf)
	}
	s.Key(scBackspace) // across the separator
	if dp.buf != "201" {
		t.Fatalf("buf %q", dp.buf)
	}
	s.Type("7")
	if dp.buf != "2017-" {
		t.Fatalf("buf %q", dp.buf)
	}
}

func TestDatePickerMaskInvalid(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	s.Click(40, 20)
	s.Type("2016-13")
	if !maskBadFor(dp) {
		t.Fatal("month 13 should be bad")
	}
	s.Type("-01")
	s.Key(scReturn)
	if !dp.Value.Equal(day(2024, 2, 15)) {
		t.Fatalf("reverts: %v", dp.Value)
	}
}

func maskBadFor(dp *DatePicker) bool {
	toks, _ := maskTokens(dp.layout())
	return maskBad(toks, dp.buf)
}

func TestDatePickerMaskSlashFormat(t *testing.T) {
	s, dp, _ := newDateSim(time0())
	dp.Format = "01/02/2006"
	s.Frame()
	if !s.Has("MM/DD/YYYY") {
		t.Fatalf("ghost: %s", s.Dump())
	}
	s.Click(40, 20)
	s.Type("7/4/1985")
	want := "07/04/1985"
	if dp.buf != want {
		t.Fatalf("buf %q", dp.buf)
	}
	s.Key(scReturn)
	if !dp.Value.Equal(day(1985, 7, 4)) {
		t.Fatalf("value %v", dp.Value)
	}
	dp.Format = "2/1/2006"
	dp.Set(time0())
	s.Frame()
	if !s.Has("D/M/YYYY") {
		t.Fatalf("unpadded ghost: %s", s.Dump())
	}
	s.Click(40, 20)
	s.Type("5")
	if dp.buf != "5/" {
		t.Fatalf("auto-advance: %q", dp.buf)
	}
}

func TestDatePickerNamedFormatNoMask(t *testing.T) {
	_, dp, _ := newDateSim(time0())
	dp.Format = "Jan 2, 2006"
	if got := runsOf(dp); len(got) != 0 {
		t.Fatalf("runs %v", got)
	}
}

func TestDatePickerClickOpensCalendar(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	s.Click(40, 20)
	if !dp.editing || !dp.isOpen() || !s.Has("February 2024") {
		t.Fatalf("click: %s", s.Dump())
	}
	s.Type("1985-07-04")
	if !s.Has("July 1985") {
		t.Fatalf("follow: %s", s.Dump())
	}
}

// A real backend sends a key event before each text event; with the calendar
// open that key must not end the edit.
func TestDatePickerOpenCalendarKeepsTyping(t *testing.T) {
	s, dp, _ := newDateSim(time0())
	s.Click(20, 20) // click the text: edit, calendar open
	if !dp.isOpen() {
		t.Fatalf("calendar not open")
	}
	for _, d := range "2016" {
		s.Key(int32(d-'1') + 30)
		s.Type(string(d))
	}
	if dp.buf != "2016-" {
		t.Fatalf("buf %q", dp.buf)
	}
}

func TestDatePickerCalendarFollowsFields(t *testing.T) {
	s, dp, _ := newDateSim(time0())
	s.Click(20, 20)
	s.Type("2002")
	if y := dp.app.popup.cal.cur.Year(); y != 2002 {
		t.Fatalf("year %d", y)
	}
	s.Type("03")
	if m := dp.app.popup.cal.cur.Month(); m != 3 {
		t.Fatalf("month %v", m)
	}
}
