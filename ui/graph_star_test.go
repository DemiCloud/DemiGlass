package ui

import (
	"fmt"
	"testing"
)

func starGraph(hub, leaf float64) ([]GraphNode, []GraphEdge) {
	nodes := []GraphNode{{ID: "R", Label: "gateway.example.com", Size: hub}}
	var edges []GraphEdge
	for i := range 8 {
		id := fmt.Sprintf("h%d", i)
		nodes = append(nodes, GraphNode{ID: id, Label: "host-" + id + ".example.com", Size: leaf})
		edges = append(edges, GraphEdge{From: "R", To: id})
	}
	return nodes, edges
}

func TestGraphStar(t *testing.T) {
	for _, sc := range []float64{1, 1.5} {
		for _, sz := range [][2]float64{{0, 0}, {48, 40}, {56, 56}, {72, 48}, {64, 64}} {
			g := &Graph{}
			g.SetGraph(starGraph(sz[0], sz[1]))
			s := NewSim(Config{Root: graphView{g}}, 1100, 540)
			s.SetTextScale(sc)
			settle(s, g)
			x0, y0, x1, y1 := int32(1<<30), int32(1<<30), int32(-1), int32(-1)
			for i := range g.nodes {
				a := g.nodes[i].sr
				x0, y0, x1, y1 = min(x0, a.X), min(y0, a.Y), max(x1, a.X+a.W), max(y1, a.Y+a.H)
				for j := i + 1; j < len(g.nodes); j++ {
					b := g.nodes[j].sr
					if a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
						t.Errorf("%v: %s and %s overlap %v %v", sz, g.nodes[i].ID, g.nodes[j].ID, a, b)
					}
				}
			}
			if !s.Has("gateway.example.com") {
				t.Errorf("%v: hub label clipped", sz)
			}
			t.Logf("%v zoom=%.2f extent %dx%d", sz, g.zoom, x1-x0, y1-y0)
		}
	}
}
