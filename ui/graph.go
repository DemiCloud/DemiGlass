package ui

import (
	"fmt"
	"image"
	"math"
	"slices"
)

// GraphLayout is how a Graph places the nodes that are not pinned.
type GraphLayout int

const (
	// GraphForce is a force-directed layout: linked nodes attract, all nodes
	// repel. It settles and then stops moving.
	GraphForce GraphLayout = iota
	// GraphRadial puts Graph.Root in the centre and the other nodes in rings
	// by their distance from it, each node's subtree in its own sector.
	GraphRadial
)

// GraphNode is one node of a Graph.
type GraphNode struct {
	ID    string // unique; SetNode, SetEdge and the callbacks address nodes by it
	Label string
	// Color is the fill; a zero alpha uses the theme accent.
	Color RGBA
	// Icon, when set, is drawn in the node instead of Glyph.
	Icon image.Image
	// Glyph is a short text (a letter, an emoji, a Nerd Font glyph) drawn in
	// the node.
	Glyph string
	// Size is the diameter in dp at zoom 1; zero is 28.
	Size float64
	// Dashed draws the outline dashed, say for a guessed device class.
	Dashed bool
	// Badge is the colour of a small dot at the node's top right corner, say
	// up or down; a zero alpha draws none.
	Badge RGBA
	// Pinned fixes the node at X, Y (in dp from the origin, y down) and takes
	// it out of the layout. SetNode keeps the pin of a node that has one;
	// use Unpin to release it.
	Pinned bool
	X, Y   float64
	// Data is for the application; the Graph does not look at it.
	Data any
}

// GraphEdge is a line between two nodes, by ID. The edge is undirected: From
// and To in either order name the same edge. An edge whose node does not exist
// yet is kept and drawn once it does.
type GraphEdge struct {
	From, To string
	// Color is the line colour; a zero alpha uses the theme's line colour.
	Color RGBA
	// Width is the line width in dp; zero is 1.
	Width  float64
	Dashed bool
}

// Graph is an interactive node-link diagram, for a network map say. Call Draw
// from the View's Draw and Event from its Event.
//
// Dragging the background pans, the wheel zooms about the pointer, and
// dragging a node moves it and pins it there. A click selects a node, a
// double click activates it and a right click asks for its context menu.
// Once the Graph has the keyboard, the arrow keys select the nearest node in
// that direction, Enter activates the selected node, Menu or Shift+F10 asks
// for its context menu, + and - zoom and 0 or Home fits all nodes.
//
// Until the user pans or zooms, the view fits all nodes, also as they are
// added. After that the view stays put, wherever nodes come and go.
//
// SetNode, SetEdge and the other changes are cheap, so call them as results
// arrive; the layout reacts incrementally.
type Graph struct {
	// Layout places the nodes that are not pinned.
	Layout GraphLayout
	// Root is the centre node for GraphRadial; empty or unknown uses the node
	// with the most links.
	Root string
	// OnChange is called when the selection changes, by the user or Select;
	// id is empty for none.
	OnChange func(id string)
	// OnActivate is called on a double click or Enter on a node.
	OnActivate func(id string)
	// OnContext is called on a right click (id is empty on the background) or
	// the Menu key: x, y is where, in pixels, to open a menu.
	OnContext func(id string, x, y int32)
	// OnHover returns the tooltip text for the node under the pointer; nil
	// shows the label.
	OnHover func(id string) string
	// OnMove is called when the user has dragged a node and let go; the node
	// is pinned at x, y.
	OnMove func(id string, x, y float64)

	nodes []gnode
	idx   map[string]int
	edges []gedge
	emap  map[[2]string]int
	unres int  // edges with a missing node
	stale bool // edge indexes need recomputing
	sel   string

	vx, vy  float64 // world point at the centre of the view
	zoom    float64
	zoomed  bool    // the user changed the view: stop fitting
	running bool    // the force layout has not settled
	heat    float64 // force layout temperature, cools to settle
	moving  bool    // radial targets not reached yet
	lastLay GraphLayout
	relay   bool
	app     *App
	rect    Rect
	focused bool
	kbOn    bool
	hover   int

	down     bool
	downNode int
	dragged  bool
	downX    int32
	downY    int32
	downVX   float64
	downVY   float64
	offX     float64
	offY     float64
}

type gnode struct {
	GraphNode
	x, y   float64
	vx, vy float64
	tx, ty float64 // radial target
	fresh  bool    // not yet placed by a step
	sr     Rect    // screen rectangle of the last draw, empty if not shown
}

type gedge struct {
	GraphEdge
	a, b int // node indexes, -1 if missing
}

const (
	gDefaultSize = 28.0
	gSpring      = 60.0  // force layout length scale, dp
	gRingGap     = 120.0 // radial ring spacing, dp
	gMinZoom     = 0.05
	gMaxZoom     = 8.0
	gUnit        = 100.0 // dp measured to find the pixel scale
)

// SetGraph replaces the nodes and edges. Nodes whose ID is kept keep their
// position and pin, and the view is untouched.
func (g *Graph) SetGraph(nodes []GraphNode, edges []GraphEdge) {
	keep := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		keep[n.ID] = true
	}
	removed := false
	out := g.nodes[:0]
	for _, n := range g.nodes {
		if keep[n.ID] {
			out = append(out, n)
		} else {
			removed = true
		}
	}
	clear(g.nodes[len(out):])
	g.nodes = out
	if removed {
		g.reindex()
		if g.sel != "" && !keep[g.sel] {
			g.setSel("")
		}
	}
	for _, n := range nodes {
		g.SetNode(n)
	}
	g.edges, g.emap, g.unres = g.edges[:0], nil, 0
	for _, e := range edges {
		g.SetEdge(e)
	}
	g.wake()
}

// SetNode adds the node, or updates the one with the same ID. An existing
// node keeps its place and pin unless n is Pinned.
func (g *Graph) SetNode(n GraphNode) {
	if i, ok := g.idx[n.ID]; ok {
		p := &g.nodes[i]
		pinned, px, py := p.Pinned, p.X, p.Y
		p.GraphNode = n
		switch {
		case n.Pinned:
			p.x, p.y = n.X, n.Y
			p.vx, p.vy = 0, 0
		case pinned:
			p.Pinned, p.X, p.Y = true, px, py
		}
		g.wake()
		return
	}
	if g.idx == nil {
		g.idx = map[string]int{}
	}
	gn := gnode{GraphNode: n, fresh: true}
	if n.Pinned {
		gn.x, gn.y, gn.fresh = n.X, n.Y, false
	} else {
		gn.x, gn.y = g.spawn(len(g.nodes))
	}
	gn.tx, gn.ty = gn.x, gn.y
	g.idx[n.ID] = len(g.nodes)
	g.nodes = append(g.nodes, gn)
	if g.unres > 0 {
		g.stale = true
	}
	g.wake()
}

// RemoveNode removes the node and its edges.
func (g *Graph) RemoveNode(id string) {
	i, ok := g.idx[id]
	if !ok {
		return
	}
	g.nodes = slices.Delete(g.nodes, i, i+1)
	g.edges = slices.DeleteFunc(g.edges, func(e gedge) bool { return e.From == id || e.To == id })
	g.emap = nil
	g.reindex()
	if g.sel == id {
		g.setSel("")
	}
	g.wake()
}

// SetEdge adds the edge, or updates the one between the same two nodes.
func (g *Graph) SetEdge(e GraphEdge) {
	if e.From == e.To {
		return
	}
	k := gkey(e.From, e.To)
	if g.emap == nil {
		g.emap = make(map[[2]string]int, len(g.edges))
		for i, x := range g.edges {
			g.emap[gkey(x.From, x.To)] = i
		}
	}
	if i, ok := g.emap[k]; ok {
		g.edges[i].GraphEdge = e
		g.touch()
		return
	}
	a, b := g.at(e.From), g.at(e.To)
	if a < 0 || b < 0 {
		g.unres++
	}
	g.emap[k] = len(g.edges)
	g.edges = append(g.edges, gedge{e, a, b})
	if a >= 0 && b >= 0 {
		g.near(a, b)
		g.near(b, a)
	}
	g.wake()
}

// RemoveEdge removes the edge between the two nodes.
func (g *Graph) RemoveEdge(from, to string) {
	k := gkey(from, to)
	g.edges = slices.DeleteFunc(g.edges, func(e gedge) bool { return gkey(e.From, e.To) == k })
	g.emap = nil
	g.stale = true
	g.wake()
}

// SetPos moves the node to x, y (dp from the origin, y down) and pins it.
func (g *Graph) SetPos(id string, x, y float64) {
	if i, ok := g.idx[id]; ok {
		n := &g.nodes[i]
		n.x, n.y, n.X, n.Y, n.Pinned, n.fresh = x, y, x, y, true, false
		n.vx, n.vy = 0, 0
		g.wake()
	}
}

// Unpin lets the layout move the node again.
func (g *Graph) Unpin(id string) {
	if i, ok := g.idx[id]; ok && g.nodes[i].Pinned {
		g.nodes[i].Pinned = false
		g.wake()
	}
}

// Select selects the node, or none for an unknown or empty id, and scrolls it
// into view. It calls OnChange if the selection changed.
func (g *Graph) Select(id string) {
	if _, ok := g.idx[id]; !ok {
		id = ""
	}
	g.setSel(id)
	if id != "" {
		g.reveal(g.idx[id])
	}
}

// Selected is the selected node's ID, or empty.
func (g *Graph) Selected() string { return g.sel }

// Fit zooms to show every node, and keeps fitting as nodes come and go until
// the user pans or zooms again.
func (g *Graph) Fit() {
	g.zoomed = false
	g.touch()
}

// Relayout runs the layout again for the nodes that are not pinned.
func (g *Graph) Relayout() {
	for i := range g.nodes {
		g.nodes[i].vx, g.nodes[i].vy = 0, 0
	}
	g.wake()
}

func gkey(a, b string) [2]string {
	if a > b {
		a, b = b, a
	}
	return [2]string{a, b}
}

func (g *Graph) at(id string) int {
	if i, ok := g.idx[id]; ok {
		return i
	}
	return -1
}

func (g *Graph) touch() {
	if g.app != nil {
		g.app.dirty = true
	}
}

func (g *Graph) wake() {
	g.running, g.moving, g.relay = true, true, true
	g.heat = 1
	g.touch()
}

func (g *Graph) setSel(id string) {
	if id == g.sel {
		return
	}
	g.sel = id
	g.touch()
	if g.OnChange != nil {
		g.OnChange(id)
	}
}

// reindex rebuilds the ID map and the edge indexes after nodes moved in the
// slice.
func (g *Graph) reindex() {
	g.idx = make(map[string]int, len(g.nodes))
	for i := range g.nodes {
		g.idx[g.nodes[i].ID] = i
	}
	g.stale = true
}

// resolve recomputes the edges' node indexes.
func (g *Graph) resolve() {
	if !g.stale {
		return
	}
	g.stale, g.unres = false, 0
	for i := range g.edges {
		e := &g.edges[i]
		e.a, e.b = g.at(e.From), g.at(e.To)
		if e.a < 0 || e.b < 0 {
			g.unres++
		}
	}
}

// spawn is where the k-th node starts: on a golden-angle spiral round the
// centre of the others, so that no two start on the same spot.
func (g *Graph) spawn(k int) (float64, float64) {
	var cx, cy float64
	for i := range g.nodes {
		cx += g.nodes[i].x
		cy += g.nodes[i].y
	}
	if n := len(g.nodes); n > 0 {
		cx, cy = cx/float64(n), cy/float64(n)
	}
	a := float64(k) * 2.399963
	r := gSpring * (0.5 + math.Sqrt(float64(k+1))*0.3)
	return cx + r*math.Cos(a), cy + r*math.Sin(a)
}

// near moves the node a, if it has not been placed yet, next to b.
func (g *Graph) near(a, b int) {
	n := &g.nodes[a]
	if !n.fresh || n.Pinned || g.nodes[b].fresh && !g.nodes[b].Pinned {
		return
	}
	k := 0
	for _, e := range g.edges {
		if e.a == a || e.b == a {
			k++
		}
	}
	ang := float64(a+k) * 2.399963
	n.x = g.nodes[b].x + gSpring*math.Cos(ang)
	n.y = g.nodes[b].y + gSpring*math.Sin(ang)
	n.tx, n.ty = n.x, n.y
}

// ---- layout ----

// step advances the layout one frame and reports whether it still moves.
func (g *Graph) step() bool {
	g.resolve()
	if g.lastLay != g.Layout {
		g.lastLay = g.Layout
		g.wake()
	}
	if !g.running && !g.moving {
		return false
	}
	for i := range g.nodes {
		g.nodes[i].fresh = false
	}
	if g.Layout == GraphRadial {
		if g.relay {
			g.radial()
			g.relay = false
		}
		return g.ease()
	}
	g.relay = false
	rounds := 3
	if len(g.nodes) > 800 {
		rounds = 1
	}
	for range rounds {
		g.heat *= 0.992
		if g.force()*g.heat < 0.02 || g.heat < 0.02 {
			g.running, g.moving = false, false
			return false
		}
	}
	return true
}

// force is one round of the force layout; it returns the largest move.
func (g *Graph) force() float64 {
	n := len(g.nodes)
	const cut = 3 * gSpring
	type cell struct{ x, y int }
	grid := make(map[cell][]int, n)
	for i := range g.nodes {
		k := cell{int(math.Floor(g.nodes[i].x / cut)), int(math.Floor(g.nodes[i].y / cut))}
		grid[k] = append(grid[k], i)
	}
	fx := make([]float64, n)
	fy := make([]float64, n)
	for i := range g.nodes {
		a := &g.nodes[i]
		cx, cy := int(math.Floor(a.x/cut)), int(math.Floor(a.y/cut))
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for _, j := range grid[cell{cx + dx, cy + dy}] {
					if j <= i {
						continue
					}
					b := &g.nodes[j]
					ox, oy := a.x-b.x, a.y-b.y
					d2 := ox*ox + oy*oy
					if d2 < 1e-4 { // on top of each other: split by index
						ox, oy, d2 = math.Cos(float64(i)), math.Sin(float64(i)), 1
					}
					if d2 > cut*cut {
						continue
					}
					f := 0.05 * gSpring * gSpring / d2 // force over distance
					if gap := (a.size()+b.size())/2 + 14; d2 < gap*gap {
						f += 0.4 * (gap/math.Sqrt(d2) - 1) // the nodes must not touch
					}
					fx[i] += ox * f
					fy[i] += oy * f
					fx[j] -= ox * f
					fy[j] -= oy * f
				}
			}
		}
	}
	for _, e := range g.edges {
		if e.a < 0 || e.b < 0 {
			continue
		}
		a, b := &g.nodes[e.a], &g.nodes[e.b]
		ox, oy := b.x-a.x, b.y-a.y
		d := math.Hypot(ox, oy)
		if d < 1e-6 {
			continue
		}
		rest := gSpring + (a.size()+b.size())/2 - gDefaultSize // big nodes need room for labels
		f := 0.1 * (d - rest) / d
		fx[e.a] += ox * f
		fy[e.a] += oy * f
		fx[e.b] -= ox * f
		fy[e.b] -= oy * f
	}
	var big float64
	for i := range g.nodes {
		a := &g.nodes[i]
		if a.Pinned || g.down && g.downNode == i {
			a.vx, a.vy = 0, 0
			continue
		}
		fx[i] -= 0.01 * a.x // gravity keeps unlinked parts together
		fy[i] -= 0.01 * a.y
		a.vx = (a.vx + fx[i]) * 0.7
		a.vy = (a.vy + fy[i]) * 0.7
		if m := math.Hypot(a.vx, a.vy); m > 30 {
			a.vx, a.vy = a.vx*30/m, a.vy*30/m
		}
		a.x += a.vx * g.heat
		a.y += a.vy * g.heat
		big = max(big, math.Abs(a.vx), math.Abs(a.vy))
	}
	return big
}

// radial computes each unpinned node's target on its ring.
func (g *Graph) radial() {
	n := len(g.nodes)
	if n == 0 {
		return
	}
	adj := make([][]int, n)
	for _, e := range g.edges {
		if e.a >= 0 && e.b >= 0 {
			adj[e.a] = append(adj[e.a], e.b)
			adj[e.b] = append(adj[e.b], e.a)
		}
	}
	root, ok := g.idx[g.Root]
	if !ok {
		root = 0
		for i := range adj {
			if len(adj[i]) > len(adj[root]) {
				root = i
			}
		}
	}
	depth := make([]int, n)
	parent := make([]int, n)
	for i := range depth {
		depth[i], parent[i] = -1, -1
	}
	order := []int{root}
	depth[root] = 0
	for h := 0; h < len(order); h++ {
		for _, j := range adj[order[h]] {
			if depth[j] < 0 {
				depth[j], parent[j] = depth[order[h]]+1, order[h]
				order = append(order, j)
			}
		}
	}
	w := make([]float64, n)
	for h := len(order) - 1; h >= 0; h-- {
		i := order[h]
		w[i] = max(w[i], 1)
		if p := parent[i]; p >= 0 {
			w[p] += w[i]
		}
	}
	perDepth := map[int]int{}
	for _, i := range order {
		perDepth[depth[i]]++
	}
	maxD := depth[order[len(order)-1]]
	rad := make([]float64, maxD+1)
	for d := 1; d <= maxD; d++ {
		rad[d] = max(rad[d-1]+gRingGap, float64(perDepth[d])*70/(2*math.Pi))
	}
	lo := make([]float64, n)
	hi := make([]float64, n)
	hi[root] = 2 * math.Pi
	for _, i := range order {
		a := lo[i]
		for _, j := range adj[i] {
			if parent[j] == i {
				span := (hi[i] - lo[i]) * w[j] / w[i]
				lo[j], hi[j] = a, a+span
				a += span
			}
		}
		g.nodes[i].tx, g.nodes[i].ty = 0, 0
		if d := depth[i]; d > 0 {
			mid := (lo[i] + hi[i]) / 2
			g.nodes[i].tx, g.nodes[i].ty = rad[d]*math.Cos(mid), rad[d]*math.Sin(mid)
		}
	}
	var rest []int
	for i := range depth {
		if depth[i] < 0 {
			rest = append(rest, i)
		}
	}
	outer := rad[maxD] + gRingGap
	if len(rest) > 1 {
		outer = max(outer, float64(len(rest))*70/(2*math.Pi))
	}
	for k, i := range rest {
		a := 2 * math.Pi * float64(k) / float64(len(rest))
		g.nodes[i].tx, g.nodes[i].ty = outer*math.Cos(a), outer*math.Sin(a)
	}
}

// ease moves unpinned nodes towards their radial targets.
func (g *Graph) ease() bool {
	moving := false
	for i := range g.nodes {
		n := &g.nodes[i]
		if n.Pinned || g.down && g.downNode == i {
			continue
		}
		dx, dy := n.tx-n.x, n.ty-n.y
		if math.Abs(dx) < 0.3 && math.Abs(dy) < 0.3 {
			n.x, n.y = n.tx, n.ty
			continue
		}
		n.x += dx * 0.25
		n.y += dy * 0.25
		moving = true
	}
	g.moving = moving
	g.running = moving
	return moving
}

// ---- view ----

// ppd is pixels per dp, as the app has it now.
func (g *Graph) ppd() float64 {
	if g.app == nil {
		return 1
	}
	return float64(g.app.px(gUnit)) / gUnit
}

func (g *Graph) sx(r Rect, sc, x float64) float64 {
	return float64(r.X) + float64(r.W)/2 + (x-g.vx)*sc
}

func (g *Graph) sy(r Rect, sc, y float64) float64 {
	return float64(r.Y) + float64(r.H)/2 + (y-g.vy)*sc
}

func (g *Graph) worldX(px int32) float64 {
	return g.vx + (float64(px)-float64(g.rect.X)-float64(g.rect.W)/2)/(g.zoom*g.ppd())
}

func (g *Graph) worldY(py int32) float64 {
	return g.vy + (float64(py)-float64(g.rect.Y)-float64(g.rect.H)/2)/(g.zoom*g.ppd())
}

func (g *Graph) fit(r Rect, ppd float64) {
	if len(g.nodes) == 0 {
		g.vx, g.vy, g.zoom = 0, 0, 1
		return
	}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := range g.nodes {
		n := &g.nodes[i]
		h := n.size() / 2
		x0, y0 = min(x0, n.x-h), min(y0, n.y-h)
		x1, y1 = max(x1, n.x+h), max(y1, n.y+h)
	}
	const pad = 40.0 // dp, room for labels and the frame
	bw, bh := (x1-x0)+2*pad, (y1-y0)+2*pad+16
	g.vx, g.vy = (x0+x1)/2, (y0+y1)/2+8
	w, h := float64(r.W)/ppd, float64(r.H)/ppd
	g.zoom = min(max(min(w/bw, h/bh), gMinZoom), 2.5)
}

func (n *gnode) size() float64 {
	if n.Size > 0 {
		return n.Size
	}
	return gDefaultSize
}

func (g *Graph) zoomAbout(px, py int32, f float64) {
	wx, wy := g.worldX(px), g.worldY(py)
	g.zoom = min(max(g.zoom*f, gMinZoom), gMaxZoom)
	g.zoomed = true
	g.vx = wx - (float64(px)-float64(g.rect.X)-float64(g.rect.W)/2)/(g.zoom*g.ppd())
	g.vy = wy - (float64(py)-float64(g.rect.Y)-float64(g.rect.H)/2)/(g.zoom*g.ppd())
	g.touch()
}

// reveal pans so node i is inside the view.
func (g *Graph) reveal(i int) {
	if i < 0 || i >= len(g.nodes) || g.rect.W <= 0 || g.zoom == 0 {
		return
	}
	n := &g.nodes[i]
	sc := g.zoom * g.ppd()
	hw, hh := float64(g.rect.W)/2/sc, float64(g.rect.H)/2/sc
	m := n.size()
	nx, ny := g.vx, g.vy
	if n.x < g.vx-hw+m {
		nx = n.x - m + hw
	} else if n.x > g.vx+hw-m {
		nx = n.x + m - hw
	}
	if n.y < g.vy-hh+m {
		ny = n.y - m + hh
	} else if n.y > g.vy+hh-m {
		ny = n.y + m - hh
	}
	if nx != g.vx || ny != g.vy {
		g.vx, g.vy, g.zoomed = nx, ny, true
	}
	g.touch()
}

// ---- drawing ----

// Draw draws the graph filling r.
func (g *Graph) Draw(c *Canvas, r Rect) {
	a := c.a
	g.app = a
	th := a.theme
	g.rect = r
	on := a.stop(g, r, nil, nil)
	if on {
		g.focused = true
	} else if g.kbOn {
		g.focused = false
	}
	g.kbOn = on

	if g.zoom == 0 {
		g.zoom = 1
	}
	if g.step() {
		a.dirty = true
	}
	if !g.zoomed {
		g.fit(r, g.ppd())
	}
	c.Fill(r, th.Surface)
	if len(g.nodes) == 0 {
		c.Text("No nodes", r.X+c.Px(8), r.Y+c.Px(6), 13, false, th.Muted)
		a.note(Node{Role: RoleText, Name: "Graph", Value: "no nodes", R: r, Focused: on})
		return
	}

	c.PushClip(r)
	sc := g.zoom * g.ppd()
	g.drawEdges(c, r, sc)
	g.hover = -1
	if mx, my := c.Mouse(); !g.dragged && c.Hovered(r) {
		g.hover = g.hitAt(mx, my) // from the last frame's rectangles
	}
	for i := range g.nodes {
		g.drawNode(c, r, sc, i)
	}
	if c.Cells() {
		g.drawLabelsCell(c)
	} else {
		g.drawLabels(c)
	}
	c.PopClip()

	tlFrame(c, r, 1, th.ControlLine.orSurface(th.Line))
	if on {
		tlFrame(c, r, c.Px(2), th.Accent)
	}
	if g.hover >= 0 && g.hover < len(g.nodes) {
		n := &g.nodes[g.hover]
		tip := n.Label
		if g.OnHover != nil {
			tip = g.OnHover(n.ID)
		}
		c.Tooltip(n.sr, tip)
	}
	val := fmt.Sprintf("%d nodes, %d edges", len(g.nodes), len(g.edges))
	if g.sel != "" {
		val += ", selected " + g.sel
	}
	a.note(Node{Role: RoleText, Name: "Graph", Value: val, R: r, Focused: on})
	if a.ax.on {
		shown := 0
		for i := range g.nodes {
			n := &g.nodes[i]
			if n.sr.W == 0 {
				continue
			}
			if shown++; shown > 200 {
				break
			}
			id := n.ID
			a.note(Node{Role: RoleListItem, Name: n.name(), R: n.sr, Selected: id == g.sel,
				Invoke: func() { g.pick(id) }})
		}
	}
}

func (n *gnode) name() string {
	if n.Label != "" {
		return n.Label
	}
	return n.ID
}

func (g *Graph) drawEdges(c *Canvas, r Rect, sc float64) {
	if c.Cells() {
		g.drawEdgesCell(c, r, sc)
		return
	}
	th := c.a.theme
	line := th.ControlLine.orSurface(th.Line)
	for _, e := range g.edges {
		if e.a < 0 || e.b < 0 {
			continue
		}
		a, b := &g.nodes[e.a], &g.nodes[e.b]
		x0, y0 := g.sx(r, sc, a.x), g.sy(r, sc, a.y)
		x1, y1 := g.sx(r, sc, b.x), g.sy(r, sc, b.y)
		if max(x0, x1) < float64(r.X) || min(x0, x1) > float64(r.X+r.W) ||
			max(y0, y1) < float64(r.Y) || min(y0, y1) > float64(r.Y+r.H) {
			continue
		}
		col := e.Color
		if col.A == 0 {
			col = line
		}
		w := c.Px(1)
		if e.Width > 0 {
			w = c.Px(e.Width)
		}
		gLine(c, int32(math.Round(x0)), int32(math.Round(y0)), int32(math.Round(x1)), int32(math.Round(y1)),
			max(w, 1), col, e.Dashed, c.Px(6))
	}
}

// gLine draws a line of thickness t from (x0,y0) to (x1,y1) as runs of
// rectangles, which is few fills per line; dashes are dash long when set.
func gLine(c *Canvas, x0, y0, x1, y1, t int32, col RGBA, dashed bool, dash int32) {
	dx, dy := x1-x0, y1-y0
	n := max(absInt32(dx), absInt32(dy))
	if n == 0 {
		c.Fill(Rect{x0 - t/2, y0 - t/2, t, t}, col)
		return
	}
	horiz := absInt32(dx) >= absInt32(dy)
	length := math.Hypot(float64(dx), float64(dy))
	dash = max(dash, 1)
	on := func(k int32) bool { // k steps along the major axis
		return !dashed || int32(float64(k)*length/float64(n))/dash%2 == 0
	}
	minor := func(k int32) int32 {
		if horiz {
			return y0 + int32(math.Round(float64(dy)*float64(k)/float64(n)))
		}
		return x0 + int32(math.Round(float64(dx)*float64(k)/float64(n)))
	}
	flush := func(s, e int32) { // major steps s..e inclusive
		m := minor(s)
		if horiz {
			xs, xe := x0+sgn32(dx)*s, x0+sgn32(dx)*e
			c.Fill(Rect{min(xs, xe), m - t/2, absInt32(xe-xs) + 1, t}, col)
		} else {
			ys, ye := y0+sgn32(dy)*s, y0+sgn32(dy)*e
			c.Fill(Rect{m - t/2, min(ys, ye), t, absInt32(ye-ys) + 1}, col)
		}
	}
	start, cur := int32(0), minor(0)
	for k := int32(1); k <= n+1; k++ {
		if k > n || minor(k) != cur || !on(k) || !on(k-1) {
			if on(k - 1) {
				flush(start, k-1)
			}
			start = k
			if k <= n {
				cur = minor(k)
			}
		}
	}
}

func sgn32(v int32) int32 {
	if v < 0 {
		return -1
	}
	return 1
}

// gContrast is black or white, whichever reads better on col.
func gContrast(col RGBA) RGBA {
	l := 0.299*float64(col.R) + 0.587*float64(col.G) + 0.114*float64(col.B)
	if l > 150 {
		return RGBA{0, 0, 0, 255}
	}
	return RGBA{255, 255, 255, 255}
}

func (g *Graph) drawNode(c *Canvas, r Rect, sc float64, i int) {
	if c.Cells() {
		g.drawNodeCell(c, r, sc, i)
		return
	}
	n := &g.nodes[i]
	th := c.a.theme
	d := max(int32(math.Round(n.size()*sc)), 4)
	cx, cy := int32(math.Round(g.sx(r, sc, n.x))), int32(math.Round(g.sy(r, sc, n.y)))
	nr := Rect{cx - d/2, cy - d/2, d, d}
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
		p := max(c.Px(3), 2)
		halo := th.Line
		if sel {
			halo = th.Accent
		}
		c.Round(Rect{nr.X - p, nr.Y - p, d + 2*p, d + 2*p}, (d+2*p)/2, halo)
	}
	t := max(c.Px(1.5), 1)
	if n.Dashed {
		c.Round(nr, d/2, fill)
		gDashRing(c, cx, cy, d, t, ink)
	} else {
		c.Outline(nr, d/2, t, ink, fill)
	}
	if d >= 14 {
		g.drawFace(c, n, nr, ink)
	}
	if n.Badge.A != 0 {
		bd := max(d*34/100, c.Px(6))
		bx, by := cx+d*35/100, cy-d*35/100
		ring := max(c.Px(1.5), 1)
		c.Round(Rect{bx - bd/2 - ring, by - bd/2 - ring, bd + 2*ring, bd + 2*ring}, (bd+2*ring)/2, th.Surface)
		c.Round(Rect{bx - bd/2, by - bd/2, bd, bd}, bd/2, n.Badge)
	}
}

// gDashRing draws a dashed circle outline of diameter d round (cx, cy).
func gDashRing(c *Canvas, cx, cy, d, t int32, col RGBA) {
	rad := float64(d)/2 - float64(t)/2
	k := max(int(math.Pi*float64(d)/float64(max(c.Px(5), 2))), 8) &^ 1
	for i := 0; i < k; i += 2 {
		for s := 0; s < 4; s++ {
			a := 2 * math.Pi * (float64(i) + float64(s)/3) / float64(k)
			x := cx + int32(math.Round(rad*math.Cos(a)))
			y := cy + int32(math.Round(rad*math.Sin(a)))
			c.Fill(Rect{x - t/2, y - t/2, t, t}, col)
		}
	}
}

// drawFace draws the node's icon or glyph.
func (g *Graph) drawFace(c *Canvas, n *gnode, nr Rect, ink RGBA) {
	if n.Icon != nil {
		s := nr.W * 6 / 10
		c.Image(n.Icon, nr.X+(nr.W-s)/2, nr.Y+(nr.H-s)/2, s, RGBA{})
		return
	}
	if n.Glyph == "" {
		return
	}
	fs := float64(nr.W) / g.ppd() * 0.45
	if fs < 7 {
		return
	}
	w := c.TextWidth(n.Glyph, fs, true)
	h := c.LineHeight(fs, true)
	c.Text(n.Glyph, nr.X+(nr.W-w)/2, nr.Y+(nr.H-h)/2, fs, true, ink)
}

// countTop is how many nodes are selected or hovered.
func countTop(g *Graph) int {
	k := 0
	for i := range g.nodes {
		if g.nodes[i].ID == g.sel || i == g.hover {
			k++
		}
	}
	return k
}

// drawLabels places every label where it touches no node and no other
// label: below its node, else above, right or left, else shorter. The
// selected and hovered nodes go first and always get a place; the others
// are left out when there is none.
func (g *Graph) drawLabels(c *Canvas) {
	th := c.a.theme
	pad, lh := c.Px(3), c.Px(16)
	var taken []Rect
	for i := range g.nodes {
		if r := g.nodes[i].sr; r.W > 0 {
			taken = append(taken, Rect{r.X - pad, r.Y - pad, r.W + 2*pad, r.H + 2*pad})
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
	for pass := 0; pass < 2; pass++ {
		for i := range g.nodes {
			if (g.nodes[i].ID == g.sel || i == g.hover) == (pass == 0) {
				order = append(order, i)
			}
		}
	}
	// after those, the big nodes (hubs) first: they matter most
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
		var str string
		found := false
		r := n.sr
		full := min(c.TextWidth(n.Label, 12, false), c.Px(280)) // follows the font scale
		for _, maxW := range []int32{full, full * 3 / 4, full / 2, c.Px(60)} {
			str = c.Ellipsize(n.Label, maxW, 12, false)
			w := c.TextWidth(str, 12, false)
			for _, t := range [...]Rect{
				{r.X + r.W/2 - w/2, r.Y + r.H + pad, w, lh},
				{r.X + r.W/2 - w/2, r.Y - pad - lh, w, lh},
				{r.X + r.W + pad, r.Y + r.H/2 - lh/2, w, lh},
				{r.X - pad - w, r.Y + r.H/2 - lh/2, w, lh},
			} {
				if free(t) {
					at, found = t, true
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
			w := c.TextWidth(str, 12, false)
			at = Rect{r.X + r.W/2 - w/2, r.Y + r.H + pad, w, lh}
		}
		taken = append(taken, Rect{at.X - pad, at.Y, at.W + 2*pad, at.H})
		c.Text(str, at.X, at.Y, 12, false, col)
	}
}

// hitAt is the node under the pixel, or -1; later nodes are on top.
func (g *Graph) hitAt(x, y int32) int {
	for i := len(g.nodes) - 1; i >= 0; i-- {
		r := g.nodes[i].sr
		if r.W == 0 {
			continue
		}
		if g.app != nil && g.app.rd.cell {
			if x >= r.X-gcw && x < r.X+r.W+gcw && y >= r.Y && y < r.Y+r.H {
				return i
			}
			continue
		}
		dx, dy := float64(x-r.X)-float64(r.W)/2, float64(y-r.Y)-float64(r.H)/2
		rad := float64(r.W) / 2
		if dx*dx+dy*dy <= rad*rad {
			return i
		}
	}
	return -1
}

// pick selects the node as the user's choice.
func (g *Graph) pick(id string) {
	g.setSel(id)
	if i := g.at(id); i >= 0 {
		g.reveal(i)
	}
}

// ---- input ----

func (g *Graph) inRect(x, y int32) bool {
	r := g.rect
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Event handles the pointer and the keys; it reports whether it used the
// event.
func (g *Graph) Event(e Event) bool {
	a := g.app
	if a == nil {
		return false
	}
	switch e.Kind {
	case EventMouseDown:
		if a.popup != nil {
			return false
		}
		in := g.inRect(e.X, e.Y)
		g.focused = in
		if !in {
			return false
		}
		i := g.hitAt(e.X, e.Y)
		switch e.Button {
		case 1:
			if i >= 0 && e.Clicks >= 2 {
				g.pick(g.nodes[i].ID)
				if g.OnActivate != nil {
					g.OnActivate(g.nodes[i].ID)
				}
				return true
			}
			g.down, g.dragged = true, false
			g.downX, g.downY = e.X, e.Y
			g.downVX, g.downVY = g.vx, g.vy
			g.downNode = i
			if i >= 0 {
				g.offX, g.offY = g.nodes[i].x-g.worldX(e.X), g.nodes[i].y-g.worldY(e.Y)
			}
			return true
		case 3:
			id := ""
			if i >= 0 {
				id = g.nodes[i].ID
				g.pick(id)
			}
			if g.OnContext != nil {
				g.OnContext(id, e.X, e.Y)
			}
			return true
		}
	case EventMouseMove:
		if !g.down {
			return false
		}
		if !g.dragged && absInt32(e.X-g.downX) < 4 && absInt32(e.Y-g.downY) < 4 {
			return true
		}
		g.dragged = true
		if i := g.downNode; i >= 0 && i < len(g.nodes) {
			n := &g.nodes[i]
			n.x, n.y = g.worldX(e.X)+g.offX, g.worldY(e.Y)+g.offY
			n.X, n.Y, n.Pinned, n.fresh = n.x, n.y, true, false
			n.vx, n.vy = 0, 0
			g.running = true
		} else {
			sc := g.zoom * g.ppd()
			g.vx = g.downVX - float64(e.X-g.downX)/sc
			g.vy = g.downVY - float64(e.Y-g.downY)/sc
			g.zoomed = true
		}
		g.touch()
		return true
	case EventMouseUp:
		if !g.down || e.Button != 1 {
			return false
		}
		g.down = false
		i := g.downNode
		switch {
		case i >= 0 && g.dragged && i < len(g.nodes):
			if g.OnMove != nil {
				g.OnMove(g.nodes[i].ID, g.nodes[i].x, g.nodes[i].y)
			}
		case i >= 0 && i < len(g.nodes):
			g.pick(g.nodes[i].ID)
		case !g.dragged:
			g.setSel("")
		}
		g.dragged = false
		g.touch()
		return true
	case EventWheel:
		if !g.inRect(e.X, e.Y) || a.popup != nil {
			return false
		}
		g.zoomAbout(e.X, e.Y, math.Pow(1.25, float64(e.Wheel)))
		return true
	case EventText:
		if !g.focused || a.popup != nil {
			return false
		}
		cx, cy := g.rect.X+g.rect.W/2, g.rect.Y+g.rect.H/2
		switch e.Text {
		case "+", "=":
			g.zoomAbout(cx, cy, 1.25)
		case "-":
			g.zoomAbout(cx, cy, 0.8)
		case "0":
			g.Fit()
		default:
			return false
		}
		return true
	case EventKey:
		if !g.focused || a.popup != nil || len(g.nodes) == 0 {
			return false
		}
		switch {
		case e.Key == scLeft:
			g.nav(-1, 0)
		case e.Key == scRight:
			g.nav(1, 0)
		case e.Key == scUp:
			g.nav(0, -1)
		case e.Key == scDown:
			g.nav(0, 1)
		case e.Key == scHome:
			g.Fit()
		case e.Key == scReturn || e.Key == scKPEnter:
			if g.sel == "" {
				return false
			}
			if g.OnActivate != nil {
				g.OnActivate(g.sel)
			}
		case e.Key == KeyMenu || e.Key == scF10 && e.Shift:
			x, y := g.rect.X+g.rect.W/2, g.rect.Y+g.rect.H/2
			if i := g.at(g.sel); i >= 0 && g.nodes[i].sr.W > 0 {
				x, y = g.nodes[i].sr.X+g.nodes[i].sr.W/2, g.nodes[i].sr.Y+g.nodes[i].sr.H/2
			}
			if g.OnContext != nil {
				g.OnContext(g.sel, x, y)
			}
		default:
			return false
		}
		return true
	}
	return false
}

// nav selects the node nearest to the selected one in direction (dx, dy), or
// the one nearest the centre of the view when none is selected.
func (g *Graph) nav(dx, dy float64) {
	from := g.at(g.sel)
	if from < 0 {
		best, bd := 0, math.Inf(1)
		for i := range g.nodes {
			if d := math.Hypot(g.nodes[i].x-g.vx, g.nodes[i].y-g.vy); d < bd {
				best, bd = i, d
			}
		}
		g.pick(g.nodes[best].ID)
		return
	}
	f := &g.nodes[from]
	best, bs := -1, math.Inf(1)
	for i := range g.nodes {
		if i == from {
			continue
		}
		ox, oy := g.nodes[i].x-f.x, g.nodes[i].y-f.y
		along := ox*dx + oy*dy
		if along <= 0 {
			continue
		}
		across := math.Abs(ox*dy - oy*dx)
		if s := along + 2*across; s < bs {
			best, bs = i, s
		}
	}
	if best >= 0 {
		g.pick(g.nodes[best].ID)
	}
}
