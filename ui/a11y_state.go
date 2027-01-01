package ui

import (
	"strings"
	"sync"
)

// a11yState is the accessibility tree: the frame being drawn and the last
// whole frame, which assistive technology reads from other threads. It
// decides what the tree holds; the app reaches it through forwards.
type a11yState struct {
	on    bool   // recording; set by a backend when a client connects
	id    string // Canvas.ID, taken by the next recorded node
	label string // Canvas.Label, the name for the next recorded node
	cur   []Node
	mu    sync.Mutex
	last  []Node
	seq   int // bumped when last changes
	br    *a11yBridge
	tips  []a11yRegion // tooltips recorded this frame (name is the text)
	regs  []a11yRegion // text regions recorded this frame
	ctxs  []a11yRegion // row contexts recorded this frame (name is the context)
	foc   int          // index of the focused node in last, -1 none
}

type a11yRegion struct {
	r    Rect
	name string
}

// note records a node for this frame when a screen reader is listening.
func (x *a11yState) note(n Node) {
	id, label := x.id, x.label
	x.id, x.label = "", ""
	if !x.on {
		return
	}
	n.ID = id
	if label != "" {
		n.Name = label
	}
	x.cur = append(x.cur, n)
}

// begin starts a frame's tree.
func (x *a11yState) begin() {
	x.id, x.label = "", ""
	x.cur, x.regs, x.tips, x.ctxs = x.cur[:0], x.regs[:0], x.tips[:0], x.ctxs[:0]
}

// end publishes the frame: plain text inside a control is dropped.
func (x *a11yState) end(f *focusState) {
	if !x.on {
		return
	}
	var out []Node
	for _, n := range x.cur {
		if n.Role == RoleText && x.inControl(n.R) {
			continue
		}
		out = append(out, n)
	}
	out = mergeRegions(out, x.regs)
	addContext(out, x.ctxs)
	describe(out, x.tips)
	out = x.focusFallback(out, f)
	nest(out)
	reach(out, f.stops)
	x.mu.Lock()
	old := x.last
	x.last = out
	x.seq++
	x.mu.Unlock()
	// The tree and changes go before focus, so a reader has fresh properties to speak.
	if x.br != nil && x.br.restructure != nil && restructured(old, out) {
		x.br.restructure(old, out)
	}
	if x.br != nil && x.br.changed != nil {
		if c := diffNodes(old, out); len(c) > 0 {
			x.br.changed(c)
		}
	}
	at := -1
	for i, n := range out {
		if n.Focused {
			at = i
		}
	}
	// Another widget in the focused place is a new focus too.
	if at != x.foc || at >= 0 && at < len(old) && !sameObject(old[at], out[at]) {
		x.foc = at
		if at >= 0 && x.br != nil && x.br.focus != nil {
			x.br.focus(at)
		}
	}
}

// inControl reports whether r lies inside a recorded non-text node.
func (x *a11yState) inControl(r Rect) bool {
	for _, c := range x.cur {
		if c.Role != RoleText && !c.Role.isContainer() && r.X >= c.R.X && r.Y >= c.R.Y && r.X+r.W <= c.R.X+c.R.W && r.Y+r.H <= c.R.Y+c.R.H {
			return true
		}
	}
	return false
}

// snapshot is the last frame's tree (nil until a backend enables recording)
// and its sequence number. Safe from any goroutine.
func (x *a11yState) snapshot() ([]Node, int) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.last, x.seq
}

// enable turns recording on and reports whether it was off; the next frame
// fills the tree.
func (x *a11yState) enable() bool {
	if x.on {
		return false
	}
	x.on = true
	return true
}

// announce has the listening screen reader speak text.
func (x *a11yState) announce(text string) {
	if x.on && text != "" && x.br != nil && x.br.alert != nil {
		x.br.alert(text)
	}
}

// focusFallback makes sure the keyboard focus is somewhere in the tree:
// when the focused tab stop is a control that records no node of its own
// (tabs, tables, lists, sliders), a generic one named from the text inside
// it stands in, so a screen reader still announces it.
func (x *a11yState) focusFallback(out []Node, f *focusState) []Node {
	for _, n := range out {
		if n.Focused {
			return out
		}
	}
	if f.focusKey == nil {
		return out
	}
	for _, s := range f.stops {
		if s.key != f.focusKey {
			continue
		}
		var name string
		for _, n := range x.cur {
			if n.Role == RoleText && n.Name != "" && n.R.X >= s.r.X && n.R.Y >= s.r.Y &&
				n.R.X+n.R.W <= s.r.X+s.r.W && n.R.Y+n.R.H <= s.r.Y+s.r.H {
				if name != "" {
					name += " "
				}
				name += n.Name
			}
		}
		return append(out, Node{Role: RoleCustom, Name: name, R: s.r, Focused: true, Invoke: s.fn})
	}
	return out
}

// describe gives each tooltip's text to the topmost control whose rectangle
// lies inside the tooltip's.
func describe(nodes []Node, tips []a11yRegion) {
	for _, t := range tips {
		for i := len(nodes) - 1; i >= 0; i-- {
			n := &nodes[i]
			if n.Role != RoleText && n.Describe == "" && n.R.X >= t.r.X && n.R.Y >= t.r.Y &&
				n.R.X+n.R.W <= t.r.X+t.r.W && n.R.Y+n.R.H <= t.r.Y+t.r.H {
				n.Describe = t.name
				break
			}
		}
	}
}

// mergeRegions folds the text nodes inside each region into one.
func mergeRegions(in []Node, regs []a11yRegion) []Node {
	for _, g := range regs {
		var out []Node
		var lines []string
		at := -1
		for _, n := range in {
			if n.Role == RoleText && n.R.X >= g.r.X && n.R.Y >= g.r.Y && n.R.X+n.R.W <= g.r.X+g.r.W && n.R.Y+n.R.H <= g.r.Y+g.r.H {
				if at < 0 {
					at = len(out)
					out = append(out, Node{})
				}
				lines = append(lines, n.Name)
				continue
			}
			out = append(out, n)
		}
		if at >= 0 {
			out[at] = Node{Role: RoleText, Name: g.name, Value: strings.Join(lines, "\n"), R: g.r}
		}
		in = out
	}
	return in
}

// addContext appends each context to the name of the controls inside its
// rectangle, so a row of identical buttons reads "Delete, Alice". A control
// that fills the rectangle (the row itself) is left alone.
func addContext(nodes []Node, ctxs []a11yRegion) {
	for _, g := range ctxs {
		for i := range nodes {
			n := &nodes[i]
			if n.Role == RoleText || n.R == g.r || n.R.X < g.r.X || n.R.Y < g.r.Y ||
				n.R.X+n.R.W > g.r.X+g.r.W || n.R.Y+n.R.H > g.r.Y+g.r.H {
				continue
			}
			if n.Name == "" {
				n.Name = g.name
			} else {
				n.Name += ", " + g.name
			}
		}
	}
}

// reach gives each control the tab stop that takes the keyboard for it: the
// topmost stop holding it (a list for its rows), else one drawn inside it.
func reach(out []Node, stops []tabStop) {
	for i := range out {
		n := &out[i]
		if n.Role == RoleText || n.Role == RoleAlert {
			continue
		}
		for j := len(stops) - 1; j >= 0 && n.stop == nil; j-- {
			if within(n.R, stops[j].r) {
				n.stop = stops[j].key
			}
		}
		for j := len(stops) - 1; j >= 0 && n.stop == nil; j-- {
			if within(stops[j].r, n.R) {
				n.stop = stops[j].key
			}
		}
	}
}

// within reports whether r lies inside o.
func within(r, o Rect) bool {
	return r.X >= o.X && r.Y >= o.Y && r.X+r.W <= o.X+o.W && r.Y+r.H <= o.Y+o.H
}

// nest sets each node's container: the nearest earlier container node whose
// rectangle holds it.
func nest(out []Node) {
	for i := range out {
		out[i].up = 0
		r := out[i].R
		for j := i - 1; j >= 0; j-- {
			c := out[j]
			if c.Role.isContainer() && r.X >= c.R.X && r.Y >= c.R.Y && r.X+r.W <= c.R.X+c.R.W && r.Y+r.H <= c.R.Y+c.R.H {
				out[i].up = j + 1
				break
			}
		}
	}
}
