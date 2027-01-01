package ui

import (
	"strings"
	"time"
)

// Strings holds the text the toolkit itself shows. Set Config.Strings to
// translate it; a zero field keeps the English text.
type Strings struct {
	Undo, Redo, Cut, Copy, Paste, Delete, SelectAll string
	CopyAll                                         string // the read-only text menu's second item
	OpenFile, SaveFile                              string // file dialog titles when the app gives none
	OK, Cancel, Close, About                        string // buttons and title of Alert, Confirm and About
	BillOfMaterials                                 string // the title of App.BillOfMaterials

	SortBy, Columns, ArrangeColumns string // submenus of a table's menu from the keyboard

	// Names the screen reader speaks for parts the app cannot label.
	Date, Splitter, Previous, Next string

	Calendar Calendar
}

// Calendar holds the date picker's names and layouts.
type Calendar struct {
	Months    [12]string // January first
	MonthsAbb [12]string // the month grid's short names
	Weekdays  [7]string  // Sunday first, long names for the screen reader
	WeekAbb   [7]string  // Sunday first, the column heads
	Title     string     // the day view's header, a time.Format layout using the names above
	Long      string     // a day's spoken name, a time.Format layout using the names above
}

// EnglishStrings is the built-in English text; copy it and change fields.
func EnglishStrings() Strings {
	var c Calendar
	for i := range c.Months {
		m := time.Month(i + 1)
		c.Months[i], c.MonthsAbb[i] = m.String(), m.String()[:3]
	}
	for i := range c.Weekdays {
		d := time.Weekday(i)
		c.Weekdays[i], c.WeekAbb[i] = d.String(), d.String()[:2]
	}
	c.Title, c.Long = "January 2006", "Monday 2 January 2006"
	return Strings{
		Undo: "Undo", Redo: "Redo", Cut: "Cut", Copy: "Copy", Paste: "Paste",
		Delete: "Delete", SelectAll: "Select All", CopyAll: "Copy all",
		OpenFile: "Open File", SaveFile: "Save File",
		OK: "OK", Cancel: "Cancel", Close: "Close", About: "About",
		BillOfMaterials: "Software Bill of Materials",
		SortBy:          "Sort by", Columns: "Columns", ArrangeColumns: "Arrange columns",
		Date: "Date", Splitter: "Splitter", Previous: "Previous", Next: "Next",
		Calendar: c,
	}
}

// lang is the text in use, set from Config.Strings by Run.
var lang = EnglishStrings()

// withDefaults returns s with every empty field taken from English.
func (s Strings) withDefaults() Strings {
	e := EnglishStrings()
	fill := func(dst *string, src string) {
		if *dst == "" {
			*dst = src
		}
	}
	fill(&s.Undo, e.Undo)
	fill(&s.Redo, e.Redo)
	fill(&s.Cut, e.Cut)
	fill(&s.Copy, e.Copy)
	fill(&s.Paste, e.Paste)
	fill(&s.Delete, e.Delete)
	fill(&s.SelectAll, e.SelectAll)
	fill(&s.CopyAll, e.CopyAll)
	fill(&s.SortBy, e.SortBy)
	fill(&s.Columns, e.Columns)
	fill(&s.ArrangeColumns, e.ArrangeColumns)
	fill(&s.OpenFile, e.OpenFile)
	fill(&s.SaveFile, e.SaveFile)
	fill(&s.OK, e.OK)
	fill(&s.Cancel, e.Cancel)
	fill(&s.Close, e.Close)
	fill(&s.About, e.About)
	fill(&s.BillOfMaterials, e.BillOfMaterials)
	fill(&s.Date, e.Date)
	fill(&s.Splitter, e.Splitter)
	fill(&s.Previous, e.Previous)
	fill(&s.Next, e.Next)
	fill(&s.Calendar.Title, e.Calendar.Title)
	fill(&s.Calendar.Long, e.Calendar.Long)
	for i := range s.Calendar.Months {
		fill(&s.Calendar.Months[i], e.Calendar.Months[i])
		fill(&s.Calendar.MonthsAbb[i], e.Calendar.MonthsAbb[i])
	}
	for i := range s.Calendar.Weekdays {
		fill(&s.Calendar.Weekdays[i], e.Calendar.Weekdays[i])
		fill(&s.Calendar.WeekAbb[i], e.Calendar.WeekAbb[i])
	}
	return s
}

// format renders t with a time.Format layout, taking the month and weekday
// names (the layout words January, Jan and Monday) from c.
func (c Calendar) format(t time.Time, layout string) string {
	m, wd := int(t.Month())-1, int(t.Weekday())
	var out strings.Builder
	for len(layout) > 0 {
		switch {
		case strings.HasPrefix(layout, "January"):
			out.WriteString(c.Months[m])
			layout = layout[7:]
		case strings.HasPrefix(layout, "Monday"):
			out.WriteString(c.Weekdays[wd])
			layout = layout[6:]
		case strings.HasPrefix(layout, "Jan"):
			out.WriteString(c.MonthsAbb[m])
			layout = layout[3:]
		default:
			n := 1
			for n < len(layout) && !strings.HasPrefix(layout[n:], "Jan") && !strings.HasPrefix(layout[n:], "Monday") {
				n++
			}
			out.WriteString(t.Format(layout[:n]))
			layout = layout[n:]
		}
	}
	return out.String()
}
