package ui

import (
	"math"
	"strings"
)

// ListCell is a column of a List row after its name. A chip's Style.Closable
// and Style.MaxWidth are ignored: the column sets its width.
type ListCell struct {
	Text  string
	Chip  bool      // draws Text as a chip
	Style ChipStyle // of that chip
}

// columns splits the w pixels at x into the name and n more columns, a gap
// apart, as Widths says. Only X and W are set.
func (l *List) columns(x, w int32, n int) []Rect {
	a := l.app
	gap := a.padX()
	cols := make([]Rect, n+1)
	left, flex := w-int32(n)*gap, int32(0)
	for i := range cols {
		if i < len(l.Widths) && l.Widths[i] > 0 {
			v := int32(math.Round(l.Widths[i] * a.win.scale * a.rd.tscale()))
			if a.rd.cell {
				v = (v + cellW/2) / cellW * cellW
			}
			cols[i].W, left = max(v, 1), left-v
		} else {
			flex++
		}
	}
	share := max(left, 0) / max(flex, 1)
	if a.rd.cell {
		share = share / cellW * cellW
	}
	for i, at := 0, x; i <= n; i++ {
		if cols[i].W == 0 {
			cols[i].W = share
		}
		cols[i].X, cols[i].W = at, max(0, min(cols[i].W, x+w-at))
		at += cols[i].W + gap
	}
	return cols
}

// drawCell draws one column of a row: cell's text or chip, cut short with an
// ellipsis, and then in full on hover.
func (l *List) drawCell(c *Canvas, col, row Rect, cell ListCell) {
	if col.W <= 0 || cell.Text == "" {
		return
	}
	cut := c.TextWidth(cell.Text, 13, false) > col.W
	if cell.Chip {
		st := cell.Style
		st.Closable, st.MaxWidth = false, 0
		_, h := c.ChipSize(cell.Text, col.W, st)
		y := row.Y + (l.rowH-h)/2
		full, _ := c.ChipSize(cell.Text, 0, st)
		cut = full > col.W
		c.Chip(col.X, y, col.W, cell.Text, st)
	} else {
		s := c.Ellipsize(cell.Text, col.W, 13, false)
		c.Text(s, col.X, row.Y+(l.rowH-c.LineHeight(13, false))/2, 13, false, l.app.theme.Text)
	}
	if cut && !l.moving {
		c.Tooltip(Rect{col.X, row.Y, col.W, l.rowH}, cell.Text)
	}
}

// cellValue is what a screen reader hears after a row's name.
func cellValue(cells []ListCell) string {
	var s []string
	for _, c := range cells {
		if c.Text != "" {
			s = append(s, c.Text)
		}
	}
	return strings.Join(s, ", ")
}
