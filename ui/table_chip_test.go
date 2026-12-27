package ui

import "testing"

type tableView struct{ t *Table }

func (v *tableView) Draw(c *Canvas, r Rect) { v.t.Draw(c, r) }
func (v *tableView) Event(e Event) bool     { return v.t.Event(e) }

func TestTableChipClick(t *testing.T) {
	var got []string
	activated := 0
	tb := &Table{
		Columns:    []Column{{Title: "Name", Width: 120}, {Title: "Seen by", Width: 260}},
		Len:        func() int { return 2 },
		Cell:       func(r, c int) string { return []string{"alpha", "beta"}[r] },
		Chips:      func(r, c int) []string { return map[int][]string{1: {"mdns", "arp"}}[c] },
		OnActivate: func(int) { activated++ },
		OnChipClick: func(row, col int, label string) {
			got = append(got, label)
		},
	}
	s := NewSim(Config{Root: &tableView{tb}}, 480, 200)
	defer s.Close()

	if err := s.ClickText("arp"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "arp" {
		t.Fatalf("chip clicks %v, want [arp]", got)
	}
	if len(tb.sel) != 0 {
		t.Errorf("a chip click selected rows %v", tb.sel)
	}
	if err := s.ClickText("alpha"); err != nil || len(tb.sel) != 1 || len(got) != 1 {
		t.Errorf("click on plain text: err %v sel %v chips %v", err, tb.sel, got)
	}
	x, y, _ := s.centre("mdns")
	s.send(Event{Kind: EventMouseDown, Button: 1, X: x, Y: y, Clicks: 2})
	s.send(Event{Kind: EventMouseUp, Button: 1, X: x, Y: y})
	if activated != 0 {
		t.Errorf("a double click on a chip activated the row %d times", activated)
	}
}
