package ui

import (
	"testing"
	"time"
)

func TestCalendarFormat(t *testing.T) {
	d := time.Date(2026, time.March, 4, 0, 0, 0, 0, time.UTC) // a Wednesday
	e := EnglishStrings().Calendar
	if got := e.format(d, e.Long); got != d.Format(e.Long) {
		t.Fatalf("english long %q, want %q", got, d.Format(e.Long))
	}
	if got := e.format(d, e.Title); got != "March 2026" {
		t.Fatalf("english title %q", got)
	}
	fr := Strings{Calendar: Calendar{Title: "January 2006"}}
	fr.Calendar.Months[2] = "mars"
	fr.Calendar.Weekdays[3] = "mercredi"
	fr = fr.withDefaults()
	if got := fr.Calendar.format(d, "Monday 2 January 2006"); got != "mercredi 4 mars 2026" {
		t.Fatalf("translated long %q", got)
	}
	if fr.Undo != "Undo" || fr.Calendar.MonthsAbb[0] != "Jan" {
		t.Fatalf("defaults not filled: %+v", fr.Undo)
	}
}

func TestStringsTranslateEditMenu(t *testing.T) {
	defer func(old Strings) { lang = old }(lang)
	lang = Strings{Undo: "Annuler", Cut: "Couper"}.withDefaults()
	items := editItems(true, false, true, true, false, func(int) {})
	if items[0].Label != "Annuler" || items[3].Label != "Couper" || items[4].Label != "Copy" {
		t.Fatalf("labels %q %q %q", items[0].Label, items[3].Label, items[4].Label)
	}
}
