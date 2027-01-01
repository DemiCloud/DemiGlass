package ui

import (
	"maps"
	"math"
	"slices"
)

// tableArrange is a table's columns being arranged from the keyboard: the
// column chosen, and what Esc puts back.
type tableArrange struct {
	col    int // an index into Columns
	order  []int
	widths []float64
	fixed  map[int]bool
}

func (t *Table) arrange() {
	if len(t.cols) == 0 {
		return
	}
	s := &tableArrange{col: t.cols[0].idx, order: slices.Clone(t.colOrder), fixed: maps.Clone(t.fixed)}
	if t.place(t.curCol) >= 0 {
		s.col = t.curCol
	}
	for _, c := range t.Columns {
		s.widths = append(s.widths, c.Width)
	}
	t.arr = s
	t.showColumn(s.col)
}

// place is where a column is shown, or -1.
func (t *Table) place(col int) int {
	return slices.IndexFunc(t.cols, func(c colPos) bool { return c.idx == col })
}

// arrangeKey takes every key while the columns are arranged: the arrows choose
// a column, with Ctrl size it and with Shift move it; Enter keeps the result
// and Esc puts it back.
func (t *Table) arrangeKey(e Event) {
	s := t.arr
	k := t.place(s.col)
	d := 0
	switch e.Key {
	case scLeft:
		d = -1
	case scRight:
		d = 1
	case scReturn:
		t.arr = nil
	case scEscape:
		t.arr = nil
		t.colOrder, t.fixed = s.order, s.fixed
		for i := range min(len(s.widths), len(t.Columns)) {
			t.Columns[i].Width = s.widths[i]
		}
		t.layout()
		t.clamp()
	}
	if d == 0 || k < 0 {
		return
	}
	switch {
	case e.Ctrl: // from the width shown, which may be stretched
		scale := t.app.win.scale * t.app.rd.tscale()
		t.size(s.col, max(math.Round(float64(t.cols[k].w)/scale)+float64(10*d), 24))
		t.layout()
	case e.Shift:
		if to := k + d; to >= 0 && to < len(t.cols) {
			if d > 0 {
				to++ // moveColumn takes the place to go before
			}
			t.moveColumn(s.col, to)
		}
	default:
		s.col = t.cols[max(0, min(k+d, len(t.cols)-1))].idx
	}
	t.showColumn(s.col)
}

// showColumn scrolls sideways until the column is in sight.
func (t *Table) showColumn(col int) {
	if k := t.place(col); k >= 0 {
		c := t.cols[k]
		t.scrollX = min(max(t.scrollX, c.x+c.w-t.rect.W), c.x)
	}
	t.clamp()
}
