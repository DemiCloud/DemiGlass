//go:build tui

package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestTUITablePlaceholder(t *testing.T) {
	r := newTUIRig(t, emptyTable(tablePlaceholder), 30, 12)
	if err := r.scr.PostEvent(tcell.NewEventResize(30, 12)); err != nil {
		t.Fatal(err)
	}
	screen := r.has("Nothing", "network.")
	t.Logf("\n%s", screen)
	for _, line := range strings.Split(screen, "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.Contains(s, "Name") {
			continue
		}
		left := len([]rune(line)) - len([]rune(strings.TrimLeft(line, " ")))
		right := 30 - len([]rune(strings.TrimRight(line, " ")))
		if absW(int32(left-right)) > 1 {
			t.Fatalf("not centred (%d, %d): %q", left, right, line)
		}
	}
}
