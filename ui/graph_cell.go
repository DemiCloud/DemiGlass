package ui

import (
	"math"
	"slices"
)

// Graph on a character grid: nodes are one-row blocks, edges are box lines
// where level or upright and braille dots where slanted, and the pixel scale only decides which cell a node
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
	var dots gDots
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
		gCellLine(c, &dots, c0, r0, c1, r1, col, e.Dashed, e.Width >= 2)
	}
	dots.draw(c)
}

// gDots gathers the braille dots of the slanted edges, two across and four down
// in each cell, so that edges sharing a cell merge instead of covering each
// other.
type gDots struct {
	cells map[[2]int32]int // cell to its place in order
	order []gDot
}

type gDot struct {
	col, row int32
	bits     rune
	ink      RGBA
}

// gBraille is the dot bit at [row][column] of a braille pattern.
var gBraille = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// set lights the dot at x, y, counted in dots from the screen's corner.
func (d *gDots) set(x, y int32, ink RGBA) {
	if x < 0 || y < 0 {
		return
	}
	k := [2]int32{x / 2, y / 4}
	i, ok := d.cells[k]
	if !ok {
		if d.cells == nil {
			d.cells = map[[2]int32]int{}
		}
		i = len(d.order)
		d.cells[k] = i
		d.order = append(d.order, gDot{col: k[0], row: k[1]})
	}
	d.order[i].bits |= gBraille[y%4][x%2]
	d.order[i].ink = ink
}

func (d *gDots) draw(c *Canvas) {
	for _, p := range d.order {
		c.a.rd.text(string(0x2800+p.bits), p.col*gcw, p.row*gch, 12, false, p.ink)
	}
}

// gCellLine draws from cell (c0,r0) to (c1,r1). A level or upright edge is box
// lines, drawn at once; a slanted one is braille dots added to d, which box
// glyphs cannot draw without steps.
func gCellLine(c *Canvas, d *gDots, c0, r0, c1, r1 int32, col RGBA, dashed, heavy bool) {
	dc, dr := c1-c0, r1-r0
	if dc == 0 && dr == 0 {
		return
	}
	if dc == 0 || dr == 0 {
		s := "─"
		switch {
		case dc == 0 && dashed && heavy:
			s = "╏"
		case dc == 0 && dashed:
			s = "╎"
		case dc == 0 && heavy:
			s = "┃"
		case dc == 0:
			s = "│"
		case dashed && heavy:
			s = "╍"
		case dashed:
			s = "╌"
		case heavy:
			s = "━"
		}
		n := max(absInt32(dc), absInt32(dr))
		for k := int32(0); k <= n; k++ {
			if !dashed || k%2 == 0 {
				c.a.rd.text(s, (c0+dc/n*k)*gcw, (r0+dr/n*k)*gch, 12, false, col)
			}
		}
		return
	}
	// From the middle of one cell to the middle of the other.
	x0, y0 := c0*2+1, r0*4+2
	dx, dy := dc*2, dr*4
	n := max(absInt32(dx), absInt32(dy))
	for k := int32(0); k <= n; k++ {
		if dashed && k/3%2 == 1 {
			continue
		}
		f := float64(k) / float64(n)
		x := x0 + int32(math.Round(float64(dx)*f))
		y := y0 + int32(math.Round(float64(dy)*f))
		d.set(x, y, col)
		if heavy {
			if absInt32(dx) > absInt32(dy) {
				d.set(x, y+1, col)
			} else {
				d.set(x+1, y, col)
			}
		}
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

// drawLabelsCell places every label where it touches no node and no other
// label: below its node, else above, right or left, else shorter. The
// selected and hovered nodes go first and always get a place.
func (g *Graph) drawLabelsCell(c *Canvas) {
	th := c.a.theme
	var taken []Rect
	for i := range g.nodes {
		if r := g.nodes[i].sr; r.W > 0 {
			taken = append(taken, Rect{r.X - gcw, r.Y, r.W + 2*gcw, gch})
		}
	}
	free := func(r Rect) bool {
		for _, t := range taken {
			if r.X < t.X+t.W && t.X < r.X+r.W && r.Y < t.Y+t.H && t.Y < r.Y+r.H {
				return false
			}
		}
		return true
	}
	order := make([]int, 0, len(g.nodes))
	for i := range g.nodes {
		if g.nodes[i].ID == g.sel || i == g.hover {
			order = append(order, i)
		}
	}
	for i := range g.nodes {
		if g.nodes[i].ID != g.sel && i != g.hover {
			order = append(order, i)
		}
	}
	if k := countTop(g); k < len(order) {
		slices.SortStableFunc(order[k:], func(a, b int) int {
			return int(g.nodes[b].size()*10) - int(g.nodes[a].size()*10)
		})
	}
	for _, i := range order {
		n := &g.nodes[i]
		if n.sr.W == 0 || n.Label == "" {
			continue
		}
		sel := n.ID == g.sel
		top := sel || i == g.hover
		if g.zoom < 0.5 && !top {
			continue
		}
		col := th.Text
		if sel {
			col = th.Accent
		}
		var at Rect
		var s string
		found := false
		for _, maxCols := range []int32{24, 12} {
			s = c.Ellipsize(n.Label, maxCols*gcw, 12, false)
			w := c.TextWidth(s, 12, false) / gcw * gcw
			mid := n.sr.X + (n.sr.W/gcw-w/gcw)/2*gcw
			for _, r := range [...]Rect{
				{mid, n.sr.Y + gch, w, gch},
				{mid, n.sr.Y - gch, w, gch},
				{n.sr.X + n.sr.W + gcw, n.sr.Y, w, gch},
				{n.sr.X - gcw - w, n.sr.Y, w, gch},
			} {
				if free(r) {
					at, found = r, true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			if !top {
				continue
			}
			w := c.TextWidth(s, 12, false) / gcw * gcw
			at = Rect{n.sr.X + (n.sr.W/gcw-w/gcw)/2*gcw, n.sr.Y + gch, w, gch}
		}
		taken = append(taken, Rect{at.X - gcw, at.Y, at.W + 2*gcw, gch})
		c.Text(s, at.X, at.Y, 12, false, col)
	}
}
