package ui

import (
	"testing"
	"time"
)

func TestTypeahead(t *testing.T) {
	items := []string{"apple", "Avocado", "banana", "ändra"}
	label := func(i int) string { return items[i] }
	t0 := time.Now()
	steps := []struct {
		after time.Duration // since the first step's time
		text  string
		cur   int
		want  int
	}{
		{0, "b", -1, 2},                                  // first match
		{100 * time.Millisecond, "a", 2, 2},              // "ba" stays on banana
		{2 * time.Second, "a", 2, 0},                     // the buffer was forgotten: back to "a"
		{2*time.Second + 50*time.Millisecond, "a", 0, 1}, // "aa": one letter again, next item
		{2*time.Second + 90*time.Millisecond, "a", 1, 0}, // and around
		{4 * time.Second, "p", 0, -1},                    // "p" alone matches nothing
		{6 * time.Second, "\x01", 0, -1},                 // control text is ignored
		{6 * time.Second, " ", 0, -1},                    // so is a leading space
		{8 * time.Second, "Ä", -1, 3},                    // case and non-ASCII
	}
	var ta typeahead
	for i, s := range steps {
		if got := ta.find(t0.Add(s.after), s.text, s.cur, len(items), label); got != s.want {
			t.Errorf("step %d (%q after %v): got %d, want %d", i, s.text, s.after, got, s.want)
		}
	}
	if got := (&typeahead{}).find(t0, "a", -1, 0, label); got != -1 {
		t.Errorf("empty list: got %d", got)
	}
}
