package ui

// GroupBox is a titled frame around related controls: a 1px outline with
// Title breaking its top edge on the left. It takes no input.
//
// Call Draw from the View's Draw, then draw the controls in the rectangle it
// returns.
type GroupBox struct {
	Title string
	Fill  RGBA // what the frame sits on; zero alpha is the theme's Background
}

// Draw draws the frame in r and returns the rectangle inside it for the
// controls, padded from the edge and below the title.
func (g *GroupBox) Draw(c *Canvas, r Rect) Rect {
	a := c.a
	th := a.theme
	inside := th.Background
	if g.Fill.A != 0 {
		inside = g.Fill
	}
	lh := c.LineHeight(12, false)
	top := r.Y + lh/2 // the frame's top edge runs through the title's middle
	a.groupFrame(Rect{r.X, top, r.W, max(r.H-lh/2, 0)}, a.px(6), a.hair(), th.Line, inside)
	if g.Title != "" {
		pad := a.either(6, 0) // none in cells: the title sits right after the corner
		inset := a.either(12, cellW)
		tx := r.X + inset
		room := r.W - 2*inset - 2*pad
		title := c.Ellipsize(g.Title, room, 12, false)
		tw := c.TextWidth(title, 12, false)
		c.Fill(Rect{tx - pad, top, tw + 2*pad, max(a.px(1), 1)}, inside)
		c.Text(title, tx, r.Y, 12, false, th.Muted)
	}
	p, pv, gap := a.either(12, cellW), a.either(12, cellH), a.either(6, 0)
	return Rect{r.X + p, r.Y + lh + gap, max(r.W-2*p, 0), max(r.H-lh-gap-pv, 0)}
}
