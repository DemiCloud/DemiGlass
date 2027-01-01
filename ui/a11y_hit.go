//go:build !darwin

package ui

// hitNode is the index of the node under the point, or the one nearest above
// or below it within a few pixels (the gap between two lines of text), or -1.
func hitNode(nodes []Node, px, py int32) int {
	for i := len(nodes) - 1; i >= 0; i-- { // the last drawn is on top
		r := nodes[i].R
		if px >= r.X && py >= r.Y && px < r.X+r.W && py < r.Y+r.H {
			return i
		}
	}
	best, bd := -1, int32(13)
	for i := len(nodes) - 1; i >= 0; i-- {
		r := nodes[i].R
		if px < r.X || px >= r.X+r.W || nodes[i].Role != RoleText {
			continue
		}
		d := r.Y - py
		if py >= r.Y+r.H {
			d = py - (r.Y + r.H) + 1
		}
		if d > 0 && d < bd {
			best, bd = i, d
		}
	}
	return best
}

// uiaID is the AutomationId: the author's ID, else a position-based one.
func uiaID(n Node, idx int) string {
	if n.ID != "" {
		return n.ID
	}
	return "dg" + itoa(idx)
}
