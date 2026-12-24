package ui

import (
	"fmt"
	"testing"
)

// netGraph is a gateway, two segments and nine big hosts: crowded.
func netGraph() ([]GraphNode, []GraphEdge) {
	nodes, edges := lanGraph(9)
	for i := range nodes {
		nodes[i].Size = float64(48 + 8*(i%3))
		nodes[i].Label = fmt.Sprintf("device-%d.example.com", i)
	}
	nodes[0].Size = 72
	return nodes, edges
}

func TestGraphNodesDoNotOverlapAndFill(t *testing.T) {
	g := &Graph{}
	g.SetGraph(netGraph())
	s := NewSim(Config{Root: graphView{g}}, 1100, 640)
	settle(s, g)
	var x0, y0, x1, y1 int32 = 1 << 30, 1 << 30, -1, -1
	for i := range g.nodes {
		a := g.nodes[i].sr
		x0, y0, x1, y1 = min(x0, a.X), min(y0, a.Y), max(x1, a.X+a.W), max(y1, a.Y+a.H)
		for j := i + 1; j < len(g.nodes); j++ {
			b := g.nodes[j].sr
			if a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
				t.Errorf("nodes %s and %s overlap: %v %v", g.nodes[i].ID, g.nodes[j].ID, a, b)
			}
		}
	}
	if w, h := x1-x0, y1-y0; w < 1100/2 && h < 640/2 {
		t.Errorf("graph fills only %dx%d of 1100x640", w, h)
	}
}
