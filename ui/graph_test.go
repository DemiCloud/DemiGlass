package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type graphView struct{ g *Graph }

func (v graphView) Draw(c *Canvas, r Rect) { v.g.Draw(c, r) }
func (v graphView) Event(e Event) bool     { return v.g.Event(e) }

// lanGraph is a gateway, two segments and n hosts spread over them.
func lanGraph(n int) ([]GraphNode, []GraphEdge) {
	nodes := []GraphNode{{ID: "gw", Label: "gateway"}, {ID: "s1", Label: "seg1"}, {ID: "s2", Label: "seg2"}}
	edges := []GraphEdge{{From: "gw", To: "s1"}, {From: "gw", To: "s2"}}
	for i := range n {
		id := fmt.Sprintf("h%d", i)
		nodes = append(nodes, GraphNode{ID: id, Label: "host " + id})
		edges = append(edges, GraphEdge{From: []string{"s1", "s2"}[i%2], To: id})
	}
	return nodes, edges
}

func newGraphSim(n, w, h int) (*Sim, *Graph) {
	g := &Graph{}
	g.SetGraph(lanGraph(n))
	return NewSim(Config{Root: graphView{g}}, w, h), g
}

func settle(s *Sim, g *Graph) {
	for i := 0; i < 600 && (g.running || g.moving); i++ {
		s.Frame()
	}
	s.Frame()
}

func TestGraphIncrementalKeepsView(t *testing.T) {
	s, g := newGraphSim(6, 600, 400)
	settle(s, g)
	if g.running {
		t.Fatal("force layout did not settle")
	}
	g.zoomAbout(300, 200, 2)
	vx, vy, z := g.vx, g.vy, g.zoom
	g.SetNode(GraphNode{ID: "new", Label: "new"})
	g.SetEdge(GraphEdge{From: "s1", To: "new"})
	g.SetEdge(GraphEdge{From: "s1", To: "ghost"}) // unresolved until the node exists
	settle(s, g)
	if g.vx != vx || g.vy != vy || g.zoom != z {
		t.Fatalf("view moved after the user zoomed: %v,%v,%v -> %v,%v,%v", vx, vy, z, g.vx, g.vy, g.zoom)
	}
	g.SetNode(GraphNode{ID: "ghost"})
	s.Frame()
	if e := g.edges[len(g.edges)-1]; e.a < 0 || e.b < 0 {
		t.Fatal("edge to a late node did not resolve")
	}
	g.RemoveNode("s1")
	s.Frame()
	for _, e := range g.edges {
		if e.From == "s1" || e.To == "s1" {
			t.Fatal("edge of a removed node kept")
		}
	}
	if _, ok := g.idx["s1"]; ok || len(g.idx) != len(g.nodes) {
		t.Fatal("index out of step after RemoveNode")
	}
}

func TestGraphEdgeUndirected(t *testing.T) {
	_, g := newGraphSim(0, 300, 200)
	g.SetEdge(GraphEdge{From: "s1", To: "gw"})
	if len(g.edges) != 2 {
		t.Fatalf("want 2 edges, got %d", len(g.edges))
	}
	g.SetEdge(GraphEdge{From: "s1", To: "gw", Dashed: true})
	if len(g.edges) != 2 {
		t.Fatalf("reversed edge duplicated: %d", len(g.edges))
	}
}

func TestGraphPinKeptBySetNode(t *testing.T) {
	_, g := newGraphSim(2, 300, 200)
	g.SetPos("h0", 50, 60)
	g.SetNode(GraphNode{ID: "h0", Label: "renamed"})
	n := g.nodes[g.idx["h0"]]
	if !n.Pinned || n.x != 50 || n.y != 60 || n.Label != "renamed" {
		t.Fatalf("pin lost: %+v", n)
	}
	g.Unpin("h0")
	if g.nodes[g.idx["h0"]].Pinned {
		t.Fatal("Unpin did nothing")
	}
}

func TestGraphRadialRings(t *testing.T) {
	s, g := newGraphSim(6, 600, 400)
	g.Layout, g.Root = GraphRadial, "gw"
	settle(s, g)
	at := func(id string) (float64, float64) { n := g.nodes[g.idx[id]]; return n.x, n.y }
	if x, y := at("gw"); math.Hypot(x, y) > 1 {
		t.Fatalf("root not at the centre: %v,%v", x, y)
	}
	x, y := at("s1")
	if d := math.Hypot(x, y); math.Abs(d-gRingGap) > 1 {
		t.Fatalf("segment at %v, want ring %v", d, gRingGap)
	}
	x, y = at("h0")
	if d := math.Hypot(x, y); d < 2*gRingGap-1 {
		t.Fatalf("host at %v, want the second ring", d)
	}
}

func TestGraphClickSelectActivateContext(t *testing.T) {
	s, g := newGraphSim(4, 600, 400)
	var changed, activated, ctx []string
	g.OnChange = func(id string) { changed = append(changed, id) }
	g.OnActivate = func(id string) { activated = append(activated, id) }
	g.OnContext = func(id string, _, _ int32) { ctx = append(ctx, id) }
	settle(s, g)
	r := g.nodes[g.idx["gw"]].sr
	x, y := r.X+r.W/2, r.Y+r.H/2
	tlDown(s, x, y)
	tlUp(s, x, y)
	if g.Selected() != "gw" || len(changed) != 1 {
		t.Fatalf("click did not select: %q %v", g.Selected(), changed)
	}
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 2})
	s.send(Event{Kind: EventMouseUp, X: x, Y: y, Button: 1})
	if len(activated) != 1 || activated[0] != "gw" {
		t.Fatalf("double click: %v", activated)
	}
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 3, Clicks: 1})
	if len(ctx) != 1 || ctx[0] != "gw" {
		t.Fatalf("right click: %v", ctx)
	}
	tlDown(s, 3, 3) // background
	tlUp(s, 3, 3)
	if g.Selected() != "" {
		t.Fatal("background click kept the selection")
	}
}

func TestGraphDragNodePinsAndPanMovesView(t *testing.T) {
	s, g := newGraphSim(4, 600, 400)
	settle(s, g)
	var movedID string
	g.OnMove = func(id string, _, _ float64) { movedID = id }
	r := g.nodes[g.idx["h1"]].sr
	x, y := r.X+r.W/2, r.Y+r.H/2
	tlDown(s, x, y)
	s.send(Event{Kind: EventMouseMove, X: x + 40, Y: y + 20})
	tlUp(s, x+40, y+20)
	n := g.nodes[g.idx["h1"]]
	if movedID != "h1" || !n.Pinned {
		t.Fatalf("drag: moved %q pinned %v", movedID, n.Pinned)
	}
	if g.zoomed {
		t.Fatal("dragging a node must not stop auto-fit")
	}
	vx := g.vx
	tlDown(s, 5, 5)
	s.send(Event{Kind: EventMouseMove, X: 45, Y: 5})
	tlUp(s, 45, 5)
	if g.vx == vx || !g.zoomed {
		t.Fatal("background drag did not pan")
	}
}

func TestGraphWheelZoomsAboutPointer(t *testing.T) {
	s, g := newGraphSim(4, 600, 400)
	settle(s, g)
	wx, wy := g.worldX(100), g.worldY(80)
	z := g.zoom
	s.send(Event{Kind: EventMouseMove, X: 100, Y: 80})
	s.send(Event{Kind: EventWheel, X: 100, Y: 80, Wheel: 2})
	if g.zoom <= z {
		t.Fatalf("zoom %v -> %v", z, g.zoom)
	}
	if math.Abs(g.worldX(100)-wx) > 0.01 || math.Abs(g.worldY(80)-wy) > 0.01 {
		t.Fatal("point under the pointer moved")
	}
}

func TestGraphKeyboard(t *testing.T) {
	s, g := newGraphSim(4, 600, 400)
	g.Layout, g.Root = GraphRadial, "gw"
	var activated string
	g.OnActivate = func(id string) { activated = id }
	settle(s, g)
	s.send(Event{Kind: EventMouseDown, X: 3, Y: 3, Button: 1, Clicks: 1}) // focus
	tlUp(s, 3, 3)
	s.send(Event{Kind: EventKey, Key: scRight})
	if g.Selected() == "" {
		t.Fatal("arrow did not select")
	}
	first := g.Selected()
	s.send(Event{Kind: EventKey, Key: scReturn})
	if activated != first {
		t.Fatalf("Enter activated %q, want %q", activated, first)
	}
	s.send(Event{Kind: EventText, Text: "+"})
	if !g.zoomed {
		t.Fatal("+ did not zoom")
	}
	s.send(Event{Kind: EventText, Text: "0"})
	if g.zoomed {
		t.Fatal("0 did not refit")
	}
}

func TestGraphPaintsNodeBadgeAndLabel(t *testing.T) {
	g := &Graph{}
	red, blue := RGBA{220, 30, 30, 255}, RGBA{30, 60, 220, 255}
	g.SetGraph([]GraphNode{
		{ID: "a", Label: "alpha", Color: red, Badge: RGBA{0, 220, 0, 255}, Pinned: true, X: -60, Y: 0},
		{ID: "b", Label: "beta", Color: blue, Dashed: true, Pinned: true, X: 60, Y: 0},
	}, []GraphEdge{{From: "a", To: "b"}})
	s := NewSim(Config{Root: graphView{g}}, 400, 240)
	s.Frame()
	if !s.Has("alpha") || !s.Has("beta") {
		t.Fatal("labels not drawn")
	}
	px := func(id string, dx, dy int32) RGBA {
		r := g.nodes[g.idx[id]].sr
		pr, pg, pb, pa := s.Image().At(int(r.X+r.W/2+dx), int(r.Y+r.H/2+dy)).RGBA()
		return RGBA{uint8(pr >> 8), uint8(pg >> 8), uint8(pb >> 8), uint8(pa >> 8)}
	}
	if got := px("a", 0, 0); got != red {
		t.Fatalf("node a centre %v, want %v", got, red)
	}
	if got := px("b", 0, 3); got != blue {
		t.Fatalf("node b centre %v, want %v", got, blue)
	}
	r := g.nodes[g.idx["a"]].sr
	if got := px("a", r.W*35/100, -r.H*35/100); got.G < 180 || got.R > 60 {
		t.Fatalf("badge dot %v, want green", got)
	}
}

func TestGraphManyNodesStepIsCheap(t *testing.T) {
	g := &Graph{}
	nodes, edges := lanGraph(2000)
	g.SetGraph(nodes, edges)
	g.resolve()
	start := time.Now()
	for range 10 {
		g.step()
	}
	if per := time.Since(start) / 10; per > 100*time.Millisecond {
		t.Fatalf("a layout step with 2000 nodes took %v", per)
	}
}

func TestGraphSetNodeIsCheap(t *testing.T) {
	g := &Graph{}
	start := time.Now()
	for i := range 2000 {
		g.SetNode(GraphNode{ID: fmt.Sprint("n", i)})
		if i > 0 {
			g.SetEdge(GraphEdge{From: "n0", To: fmt.Sprint("n", i)})
		}
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("2000 SetNode+SetEdge took %v", d)
	}
}

func TestCellGraphShowsNodesAndEdges(t *testing.T) {
	g := &Graph{}
	g.SetGraph(lanGraph(3))
	s := NewCellSim(Config{Root: graphView{g}, Theme: tuiPtr(DarkTheme())}, 80, 24)
	for i := 0; i < 600 && (g.running || g.moving); i++ {
		s.Frame()
	}
	s.Frame()
	for _, l := range []string{"gateway", "seg1", "seg2", "host h0"} {
		if _, _, ok := s.Find(l); !ok {
			t.Fatalf("label %q not on the grid:\n%s", l, s.Grid())
		}
	}
	lines := 0
	for _, r := range s.Grid() {
		if strings.ContainsRune("─│", r) || r > 0x2800 && r <= 0x28FF {
			lines++
		}
	}
	if lines < 10 {
		t.Fatalf("edges drawn as %d line glyphs, want a visible line:\n%s", lines, s.Grid())
	}
	for _, n := range g.nodes {
		if n.sr.W%gcw != 0 || n.sr.X%gcw != 0 || n.sr.H != gch {
			t.Fatalf("node %s rect %v is not whole cells", n.ID, n.sr)
		}
	}
	t.Log("\n" + s.Grid())
}

func TestCellGraphLabelsDoNotCollide(t *testing.T) {
	g := &Graph{}
	nodes, edges := lanGraph(14)
	for i := range nodes {
		nodes[i].Label = fmt.Sprintf("host-%02d.int.example.com", i)
	}
	g.SetGraph(nodes, edges)
	s := NewCellSim(Config{Root: graphView{g}, Theme: tuiPtr(DarkTheme())}, 100, 30)
	for i := 0; i < 600 && (g.running || g.moving); i++ {
		s.Frame()
	}
	s.Frame()
	grid := s.Grid()
	if strings.Contains(grid, "comhost") || strings.Contains(grid, "com.int") {
		t.Fatalf("labels run together:\n%s", grid)
	}
	if n := strings.Count(grid, "host-"); n < len(nodes)/2 {
		t.Fatalf("only %d of %d labels placed:\n%s", n, len(nodes), grid)
	}
	t.Log("\n" + grid)
}

func TestGraphLabelsAvoidNodes(t *testing.T) {
	g := &Graph{}
	nodes, edges := lanGraph(9)
	for i := range nodes {
		nodes[i].Label = fmt.Sprintf("device-%d.example.com", i)
	}
	g.SetGraph(nodes, edges)
	s := NewSim(Config{Root: graphView{g}}, 1100, 640)
	for i := 0; i < 600 && (g.running || g.moving); i++ {
		s.Frame()
	}
	s.Frame()
	if dir := os.Getenv("SHOTS_DIR"); dir != "" {
		s.PNG(filepath.Join(dir, "graph-labels.png"))
	}
}

// A screenshot shows the braille of slanted edges, which the font lacks.
func TestCellImageDrawsBraille(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, cellW, cellH))
	ink := color.NRGBA{255, 255, 255, 255}
	if !drawCellShape(img, 0x2801, 0, 0, ink) || img.NRGBAAt(1, 1) != ink || img.NRGBAAt(5, 1) == ink {
		t.Error("dot 1 should light the top left only")
	}
}
