package ui

import "sync"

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
	RoleCustom // a focusable control with no better role
)

// Node describes one control for assistive technology (see A11Y_DESIGN.md).
type Node struct {
	Role     Role
	Name     string
	Value    string
	R        Rect
	Focused  bool
	Checked  bool
	Disabled bool
	Selected bool
	Invoke   func() // default action, run on the UI goroutine; nil if none
}

// a11yState is the accessibility tree: the frame being drawn and the last
// whole frame, which assistive technology reads from other threads.
type a11yState struct {
	on   bool // recording; set by a backend when a client connects
	cur  []Node
	mu   sync.Mutex
	last []Node
	seq  int // bumped when last changes
	br   *a11yBridge
	foc  int // index of the focused node in last, -1 none
}

// a11yBridge joins an App to a backend's accessibility provider.
type a11yBridge struct {
	enable func()               // a client connected: start recording (UI thread)
	nodes  func() ([]Node, int) // the last whole frame (any thread)
	post   func(fn func())      // run fn on the UI goroutine (any thread)
	focus  func(i int)          // set by the backend: the focused node changed (UI thread)
}

// newBridge makes the App's side of the bridge.
func (a *App) newBridge() *a11yBridge {
	a.ax.br = &a11yBridge{enable: a.a11yEnable, nodes: a.a11yNodes, post: a.Post}
	a.ax.foc = -1
	return a.ax.br
}

// note records a node for this frame when a screen reader is listening.
func (a *App) note(n Node) {
	if !a.ax.on {
		return
	}
	a.ax.cur = append(a.ax.cur, n)
}

// a11yBegin starts a frame's tree.
func (a *App) a11yBegin() { a.ax.cur = a.ax.cur[:0] }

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
