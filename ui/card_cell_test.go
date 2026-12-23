package ui

import "testing"

// A card's 1px outline used to show as a stray grey cell column wherever an
// edge happened to fall on a cell centre.
func TestCellCardsHaveNoStrayBorder(t *testing.T) {
	s := widgetSim(func(c *Canvas, r Rect) {
		for i := range 5 {
			x := int32(i)*(76+13) + 3
			(&Card{Title: "T"}).Draw(c, Rect{x, 0, 76, 5 * cellH})
		}
	})
	th := DarkTheme()
	for row := 0; row < 5; row++ {
		for col := 0; col < 60; col++ {
			if s.Bg(col, row) == th.Line {
				t.Fatalf("cell %d,%d is in the line colour", col, row)
			}
		}
	}
}
