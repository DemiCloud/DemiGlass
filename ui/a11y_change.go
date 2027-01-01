package ui

// A node has no identity of its own beyond its place in the frame, so the
// changes a screen reader is told about are found by comparing the frame with
// the one before it, index by index.

// axChange says which properties of a node differ, as a bit set.
type axChange uint8

const (
	axName axChange = 1 << iota
	axValue
	axChecked
	axSelected
	axExpanded
	axEnabled
	axCaret
	axSelection
)

// a11yChange is node i before and after a frame.
type a11yChange struct {
	i        int
	what     axChange
	old, now Node
}

// sameObject reports whether index i is the same object in two frames: it has
// the same role, container and ID, and kept its name or its place. Anything
// else is another widget that took the index.
func sameObject(o, n Node) bool {
	return o.Role == n.Role && o.up == n.up && o.ID == n.ID &&
		(o.Name == n.Name || o.R.X == n.R.X && o.R.Y == n.R.Y)
}

// restructured reports whether nodes appeared, went or changed places.
func restructured(old, now []Node) bool {
	if len(old) != len(now) {
		return true
	}
	for i := range old {
		if !sameObject(old[i], now[i]) {
			return true
		}
	}
	return false
}

// compare says which properties of a node differ.
func compare(o, n Node) (what axChange) {
	flag := func(differs bool, c axChange) {
		if differs {
			what |= c
		}
	}
	flag(o.Name != n.Name, axName)
	flag(o.Value != n.Value, axValue)
	flag(o.Checked != n.Checked, axChecked)
	flag(o.Selected != n.Selected, axSelected)
	flag(o.Expanded != n.Expanded, axExpanded)
	flag(o.Disabled != n.Disabled, axEnabled)
	flag(o.caret != n.caret, axCaret)
	// A caret moving with nothing selected is not a change of selection.
	flag((o.from != o.to || n.from != n.to) && (o.from != n.from || o.to != n.to), axSelection)
	return what
}

// diffNodes lists what changed in the objects both frames hold.
func diffNodes(old, now []Node) []a11yChange {
	var out []a11yChange
	for i := range min(len(old), len(now)) {
		o, n := old[i], now[i]
		if !sameObject(o, n) {
			continue
		}
		if what := compare(o, n); what != 0 {
			out = append(out, a11yChange{i, what, o, n})
		}
	}
	return out
}

// textEdit is the one replacement that turns old into now: at rune pos, del
// comes out and ins goes in.
func textEdit(old, now string) (pos int, del, ins string) {
	a, b := []rune(old), []rune(now)
	for pos < len(a) && pos < len(b) && a[pos] == b[pos] {
		pos++
	}
	i, j := len(a), len(b)
	for i > pos && j > pos && a[i-1] == b[j-1] {
		i--
		j--
	}
	return pos, string(a[pos:i]), string(b[pos:j])
}
