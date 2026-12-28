package ui

import "testing"

const tablePlaceholder = "Nothing has been found yet. Start a scan to fill this table with the hosts on the network."

func emptyTable(msg string) View {
	tbl := &Table{Columns: []Column{{Title: "Name"}}, Len: func() int { return 0 }, Placeholder: msg}
	return &wrapView{func(c *Canvas, r Rect) { tbl.Draw(c, r) }}
}

func TestTablePlaceholderWrapsAndCentres(t *testing.T) {
	s := NewSim(Config{Root: emptyTable(tablePlaceholder)}, 200, 300)
	defer s.Close()
	var lines []Seen
	var head Seen
	for _, seen := range s.Texts() {
		if seen.Text == "Name" {
			head = seen
		} else {
			lines = append(lines, seen)
		}
	}
	if len(lines) < 3 {
		t.Fatalf("not wrapped: %v", lines)
	}
	for _, l := range lines {
		if l.Rect.X < 0 || l.Rect.X+l.Rect.W > 200 || absW(2*l.Rect.X+l.Rect.W-200) > 1 {
			t.Fatalf("not centred across: %+v", l)
		}
	}
	last := lines[len(lines)-1].Rect
	above, below := lines[0].Rect.Y-(head.Rect.Y+head.Rect.H), 300-(last.Y+last.H)
	if absW(above-below) > head.Rect.H {
		t.Fatalf("not centred down: %d above, %d below", above, below)
	}
	checkGolden(t, "table-placeholder", s.Image())
}

// A body too short for the text shows its start.
func TestTablePlaceholderTallerThanBody(t *testing.T) {
	s := NewSim(Config{Root: emptyTable(tablePlaceholder)}, 120, 60)
	defer s.Close()
	first, ok := s.Find("Nothing")
	head, _ := s.Find("Name")
	if !ok || first.Rect.Y < head.Rect.Y+head.Rect.H/2 {
		t.Fatalf("first line %+v under header %+v", first, head)
	}
}
