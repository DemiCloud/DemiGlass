package main

import (
	"strings"
	"testing"

	"github.com/DemiCloud/DemiGlass/ui"
)

const gridCols, gridRows = 100, 32

// realGallery runs the real gallery example on a character grid, on its tab page.
func realGallery(tab int) (*gallery, *ui.CellSim) {
	s := &gallery{}
	sim := ui.NewCellSim(ui.Config{Root: lazy{s}}, gridCols, gridRows)
	s.app = sim.App()
	s.app.SetTheme(ui.DarkTheme()) // the thumb check assumes a dark track, whatever the system theme is
	s.page, s.tabs.Selected = 2, tab
	sim.Frame()
	return s, sim
}

// rowOf is the first grid row whose text contains sub, or -1.
func rowOf(sim *ui.CellSim, sub string) int {
	for r := 0; r < gridRows; r++ {
		if strings.Contains(sim.Line(r), sub) {
			return r
		}
	}
	return -1
}

// colOf is the rune column of sub on row (grid text is one rune per cell, bar
// the wide runes the gallery does not use).
func colOf(sim *ui.CellSim, row int, sub string) int {
	l := []rune(sim.Line(row))
	i := strings.Index(string(l), sub)
	if i < 0 {
		return -1
	}
	return len([]rune(string(l)[:i]))
}

func TestGalleryDump(t *testing.T) {
	for i, n := range []string{"overview", "details", "split", "controls"} {
		_, sim := realGallery(i)
		t.Logf("%s\n%s", n, sim.Grid())
	}
}

func TestGalleryTableRows(t *testing.T) {
	s, sim := realGallery(1)
	h := rowOf(sim, "Name")
	if h < 0 {
		t.Fatalf("no header row:\n%s", sim.Grid())
	}
	for _, col := range []string{"Name", "PID", "CPU", "Memory (KB)"} {
		if colOf(sim, h, col) < 0 {
			t.Errorf("header lacks %q: %q", col, sim.Line(h))
		}
	}
	// data rows follow directly, one cell row each
	names := []string{"agent-0", "browser-0", "compiler-0", "daemon-0", "editor-0"}
	for i, n := range names {
		if got := rowOf(sim, n); got != h+1+i {
			t.Errorf("%s on row %d, want %d", n, got, h+1+i)
		}
	}
	// the last column is right aligned: its numbers end where the title does
	end := func(row int, sub string) int { return colOf(sim, row, sub) + len(sub) }
	if a, b := end(h, "Memory (KB)"), end(rowOf(sim, "agent-0"), "1024"); b < a-1 || b > a+1 {
		t.Errorf("last column: title ends at %d, numbers at %d", a, b)
	}
	_ = s
}

func TestGalleryTableSortArrowAndScrollbar(t *testing.T) {
	_, sim := realGallery(1)
	h := rowOf(sim, "Name")
	if strings.ContainsAny(sim.Line(h), "▲▼") {
		t.Fatalf("sort arrow before any sort: %q", sim.Line(h))
	}
	sim.Click(colOf(sim, h, "PID")+1, h)
	if l := sim.Line(h); !strings.ContainsAny(l, "▲▼") {
		t.Errorf("no sort arrow after a click on PID: %q", l)
	}
	// scrollbar: the column right of the rows, thumb at the top, then moved
	bar := gridCols - 1
	thumbRow := func() int {
		for r := h + 1; r < gridRows-2; r++ { // the thumb is much brighter than the bare row beside it
			if int(sim.Bg(bar, r).R)-int(sim.Bg(bar-1, r).R) > 40 {
				return r
			}
		}
		return -1
	}
	if r := thumbRow(); r != h+1 {
		t.Errorf("thumb starts on row %d, want %d (header %d)", r, h+1, h)
	}
	sim.Wheel(10, h+3, -60)
	if r := thumbRow(); r <= h+3 {
		t.Errorf("thumb did not move down after scrolling: row %d", r)
	}
}
