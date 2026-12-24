package ui

// Draw draws the field at x, y, w wide and returns its height. A click
// focuses it.
func (f *Field) Draw(c *Canvas, x, y, w int32) int32 {
	c.a.drawField(f, x, y, w)
	return c.RowHeight()
}

// Draw draws the multi-line editor in r. A click focuses it.
func (t *TextArea) Draw(c *Canvas, r Rect) {
	c.a.drawTextArea(t, r.X, r.Y, r.W, r.H, c.a.focusArea == t)
}
