package ui

import (
	"strings"
	"sync"
)

// Role is what a control is, as a screen reader says it.
type Role int

// The roles.
const (
	RoleText Role = iota
	RoleButton
	RoleCheckBox
	RoleEdit
	RoleTab
	RoleListItem
	RoleMenuItem
	RoleSlider
	RoleProgress
	RoleLink
	RoleRadio
	RoleSwitch
	RoleColumnHeader
	RoleCustom   // a focusable control with no better role
	RoleSplitter // a draggable divider; Value is its position
	RoleAlert    // a live message, spoken when it appears (see App.Announce)
)

// Node describes one control for assistive technology (see A11Y_DESIGN.md).
type Node struct {
	Role       Role
	Name       string
	ID         string // set by Canvas.ID; empty if none
	Value      string
	Describe   string // longer help, from a tooltip
	R          Rect
	Focused    bool
	Checked    bool
	Disabled   bool
	Selected   bool
	Expandable bool // has a disclosed state; Expanded says which
	Expanded   bool
	Invoke     func() // default action, run on the UI goroutine; nil if none
}

// a11yState is the accessibility tree: the frame being drawn and the last
// whole frame, which assistive technology reads from other threads.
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
	foc   int          // index of the focused node in last, -1 none
}

type a11yRegion struct {
	r    Rect
	name string
}

// Region marks r as one block of text for a screen reader: the lines drawn
// inside it become a single node, named name, whose value is the lines
// joined by newlines, instead of one stop per line.
func (c *Canvas) Region(r Rect, name string) {
	if c.a.ax.on {
		c.a.ax.regs = append(c.a.ax.regs, a11yRegion{r, name})
	}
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

// a11yBridge joins an App to a backend's accessibility provider.
type a11yBridge struct {
	enable func()               // a client connected: start recording (UI thread)
	nodes  func() ([]Node, int) // the last whole frame (any thread)
	post   func(fn func())      // run fn on the UI goroutine (any thread)
	focus  func(i int)          // set by the backend: the focused node changed (UI thread)
	alert  func(text string)    // set by the backend: speak text now (UI thread)
}

// newBridge makes the App's side of the bridge.
func (a *App) newBridge() *a11yBridge {
	a.ax.br = &a11yBridge{enable: a.a11yEnable, nodes: a.a11yNodes, post: a.Post}
	a.ax.foc = -1
	return a.ax.br
}

// Announce has an active screen reader speak text without moving the focus,
// as a status change or a toast should. It does nothing when none is
// listening. Call it on the UI goroutine (see Post).
func (a *App) Announce(text string) {
	if a.ax.on && text != "" && a.ax.br != nil && a.ax.br.alert != nil {
		a.ax.br.alert(text)
	}
}

// note records a node for this frame when a screen reader is listening.
func (a *App) note(n Node) {
	id, label := a.ax.id, a.ax.label
	a.ax.id, a.ax.label = "", ""
	if !a.ax.on {
		return
	}
	n.ID = id
	if label != "" {
		n.Name = label
	}
	a.ax.cur = append(a.ax.cur, n)
}

// a11yBegin starts a frame's tree.
func (a *App) a11yBegin() {
	a.ax.id, a.ax.label = "", ""
	a.ax.cur, a.ax.regs, a.ax.tips = a.ax.cur[:0], a.ax.regs[:0], a.ax.tips[:0]
}

// a11yEnd publishes the frame: plain text inside a control is dropped.
func (a *App) a11yEnd() {
	if !a.ax.on {
		return
	}
	var out []Node
	for _, n := range a.ax.cur {
		if n.Role == RoleText && a.inControl(n.R) {
			continue
		}
		out = append(out, n)
	}
	out = mergeRegions(out, a.ax.regs)
	describe(out, a.ax.tips)
	out = a.a11yFocusFallback(out)
	a.ax.mu.Lock()
	a.ax.last = out
	a.ax.seq++
	a.ax.mu.Unlock()
	f := -1
	for i, n := range out {
		if n.Focused {
			f = i
		}
	}
	if f != a.ax.foc {
		a.ax.foc = f
		if f >= 0 && a.ax.br != nil && a.ax.br.focus != nil {
			a.ax.br.focus(f)
		}
	}
}

// inControl reports whether r lies inside a recorded non-text node.
func (a *App) inControl(r Rect) bool {
	for _, c := range a.ax.cur {
		if c.Role != RoleText && r.X >= c.R.X && r.Y >= c.R.Y && r.X+r.W <= c.R.X+c.R.W && r.Y+r.H <= c.R.Y+c.R.H {
			return true
		}
	}
	return false
}

// A11yNodes returns the last frame's tree (nil until a backend enables
// recording). Safe from any goroutine.
func (a *App) a11yNodes() ([]Node, int) {
	a.ax.mu.Lock()
	defer a.ax.mu.Unlock()
	return a.ax.last, a.ax.seq
}

// a11yEnable turns recording on; the next frame fills the tree.
func (a *App) a11yEnable() {
	if !a.ax.on {
		a.ax.on = true
		a.dirty = true
	}
}

// a11yFocusFallback makes sure the keyboard focus is somewhere in the tree:
// when the focused tab stop is a control that records no node of its own
// (tabs, tables, lists, sliders), a generic one named from the text inside
// it stands in, so a screen reader still announces it.
func (a *App) a11yFocusFallback(out []Node) []Node {
	for _, n := range out {
		if n.Focused {
			return out
		}
	}
	if a.focusKey == nil {
		return out
	}
	for _, s := range a.stops {
		if s.key != a.focusKey {
			continue
		}
		var name string
		for _, n := range a.ax.cur {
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
