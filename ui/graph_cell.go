package ui

import "math"

// Graph on a character grid: nodes are one-row blocks, edges are line glyphs
// walked cell by cell, and the pixel scale only decides which cell a node
// lands on.

const gcw, gch = int32(cellW), int32(cellH)

// gCols is the width of a node's block in cells.
func gCols(n *gnode) int32 {
	if n.size() >= gDefaultSize*1.5 {
		return 5
	}
	return 3
}

func (g *Graph) cellAt(r Rect, sc float64, n *gnode) (int32, int32) {
	return int32(math.Floor(g.sx(r, sc, n.x) / float64(gcw))), int32(math.Floor(g.sy(r, sc, n.y) / float64(gch)))
}

func (g *Graph) drawEdgesCell(c *Canvas, r Rect, sc float64) {
	th := c.a.theme
	line := th.ControlLine.orSurface(th.Line)
	for _, e := range g.edges {
		if e.a < 0 || e.b < 0 {
			continue
		}
		c0, r0 := g.cellAt(r, sc, &g.nodes[e.a])
		c1, r1 := g.cellAt(r, sc, &g.nodes[e.b])
		col := e.Color
		if col.A == 0 {
			col = line
		}
		gCellLine(c, c0, r0, c1, r1, col, e.Dashed, e.Width >= 2)
	}
}

// gCellLine walks from cell (c0,r0) to (c1,r1), one glyph a cell, the glyph
// following each step: across, down or diagonal.
func gCellLine(c *Canvas, c0, r0, c1, r1 int32, col RGBA, dashed, heavy bool) {
	dc, dr := c1-c0, r1-r0
	n := max(absInt32(dc), absInt32(dr))
	if n == 0 {
		return
	}
	at := func(k int32) (int32, int32) {
		return c0 + int32(math.Round(float64(dc)*float64(k)/float64(n))),
			r0 + int32(math.Round(float64(dr)*float64(k)/float64(n)))
	}
	h, v := "─", "│"
	switch {
	case dashed && heavy:
		h, v = "╍", "╏"
	case dashed:
		h, v = "╌", "╎"
	case heavy:
		h, v = "━", "┃"
	}
	for k := int32(0); k <= n; k++ {
		if dashed && k%2 == 1 {
			continue
		}
		x, y := at(k)
		nx, ny := at(k + 1)
		if k == n {
			nx, ny = at(k - 1)
		}
		s := h
		switch {
		case nx != x && ny != y:
			s = "╲"
			if (nx-x)*(ny-y) < 0 {
				s = "╱"
			}
		case ny != y:
			s = v
		}
		c.a.rd.text(s, x*gcw, y*gch, 12, false, col)
	}
}

func (g *Graph) drawNodeCell(c *Canvas, r Rect, sc float64, i int) {
	n := &g.nodes[i]
	th := c.a.theme
	cc, rr := g.cellAt(r, sc, n)
	w := gCols(n)
	nr := Rect{(cc - w/2) * gcw, rr * gch, w * gcw, gch}
	if nr.X+nr.W < r.X || nr.X > r.X+r.W || nr.Y+nr.H < r.Y || nr.Y > r.Y+r.H {
		n.sr = Rect{}
		return
	}
	n.sr = nr
	fill := n.Color
	if fill.A == 0 {
		fill = th.Accent
	}
	ink := gContrast(fill)
	sel := n.ID == g.sel
	if sel || i == g.hover {
		halo := th.Line
		if sel {
			halo = th.Accent
		}
		c.Fill(Rect{nr.X - gcw, nr.Y, nr.W + 2*gcw, gch}, halo)
	}
	face := ink
	if n.Dashed {
		c.Fill(nr, th.Surface)
		face = fill
		c.a.rd.text("(", nr.X, nr.Y, 12, false, fill)
		c.a.rd.text(")", nr.X+nr.W-gcw, nr.Y, 12, false, fill)
	} else {
		c.Fill(nr, fill)
	}
	if n.Glyph != "" {
		s, cells := "", int32(0)
		for _, ch := range n.Glyph {
			rw := int32(runeCells(ch))
			if cells+rw > w-2 {
				break
			}
			s, cells = s+string(ch), cells+rw
		}
		c.a.rd.text(s, nr.X+(w-cells)/2*gcw, nr.Y, 12, false, face)
	}
	if n.Badge.A != 0 {
		c.a.rd.text("●", nr.X+nr.W-gcw, nr.Y-gch, 12, false, n.Badge)
	}
}

func (g *Graph) drawLabelCell(c *Canvas, i int, col RGBA) {
	n := &g.nodes[i]
	s := c.Ellipsize(n.Label, 24*gcw, 12, false)
	cells := c.TextWidth(s, 12, false) / gcw
	c.Text(s, n.sr.X+(n.sr.W/gcw-cells)/2*gcw, n.sr.Y+gch, 12, false, col)
}
