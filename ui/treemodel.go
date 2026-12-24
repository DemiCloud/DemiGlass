package ui

import "sync"

// TreeModel is the nodes a tree shows, owned by the app. Like ListModel,
// nodes are named by key and changes are reported by key, so the open nodes
// and the chosen node stay put while others come and go.
type TreeModel[K comparable, T any] interface {
	// Len, Key and At describe the nodes as the views last saw them. parent
	// is nil for the top level. They are for the UI goroutine.
	Len(parent *K) int
	Key(parent *K, i int) K
	At(k K) T
	// Subscribe calls fn on the UI goroutine with the changes since the last
	// call; changes between two frames arrive together. It returns a
	// function that stops the calls.
	Subscribe(fn func([]Change[K])) (cancel func())
}

type treeEntry[K comparable, T any] struct {
	row    T
	parent K
	root   bool
}

// treeSnap is a consistent copy of the nodes.
type treeSnap[K comparable, T any] struct {
	rows  map[K]T
	kids  map[K][]K
	roots []K
}

// Nodes is the standard TreeModel: a keyed tree that any goroutine may
// change. Views read a copy made when the changes are delivered, so a frame
// always sees a consistent tree.
type Nodes[K comparable, T any] struct {
	app  *App
	key  func(T) K
	mu   sync.Mutex
	live map[K]treeEntry[K, T]
	kids map[K][]K
	root []K
	pend []Change[K]
	subs map[int]func([]Change[K])
	next int

	shown treeSnap[K, T]
}

// NewNodes makes an empty tree; key names a node.
func NewNodes[K comparable, T any](app *App, key func(T) K) *Nodes[K, T] {
	return &Nodes[K, T]{app: app, key: key, live: map[K]treeEntry[K, T]{}, kids: map[K][]K{}, subs: map[int]func([]Change[K]){}}
}

func (n *Nodes[K, T]) queue(c Change[K]) {
	post := len(n.pend) == 0
	n.pend = append(n.pend, c)
	if post {
		n.app.Post(n.deliver)
	}
}

func drop[K comparable](ks []K, k K) []K {
	for i, v := range ks {
		if v == k {
			return append(ks[:i], ks[i+1:]...)
		}
	}
	return ks
}

// detach takes k out of its parent's list of children.
func (n *Nodes[K, T]) detach(k K, e treeEntry[K, T]) {
	if e.root {
		n.root = drop(n.root, k)
	} else {
		n.kids[e.parent] = drop(n.kids[e.parent], k)
	}
}

func (n *Nodes[K, T]) attach(k K, e treeEntry[K, T]) {
	if e.root {
		n.root = append(n.root, k)
	} else {
		n.kids[e.parent] = append(n.kids[e.parent], k)
	}
}

// Upsert adds row under parent (nil for the top level), or replaces the node
// with its key, moving it under parent if it was somewhere else. The parent
// must already be in the tree or the call does nothing. Safe from any
// goroutine.
func (n *Nodes[K, T]) Upsert(parent *K, row T) {
	k := n.key(row)
	n.mu.Lock()
	defer n.mu.Unlock()
	if parent != nil {
		if _, ok := n.live[*parent]; !ok {
			return
		}
	}
	e := treeEntry[K, T]{row: row, root: parent == nil}
	if parent != nil {
		e.parent = *parent
	}
	if old, ok := n.live[k]; ok {
		if old.root != e.root || old.parent != e.parent {
			n.detach(k, old)
			n.attach(k, e)
		}
		n.live[k] = e
		n.queue(Change[K]{ChangeUpdated, k})
		return
	}
	n.live[k] = e
	n.attach(k, e)
	n.queue(Change[K]{ChangeInserted, k})
}

// Remove drops the node with key k and everything under it, if there is
// one. Safe from any goroutine.
func (n *Nodes[K, T]) Remove(k K) {
	n.mu.Lock()
	defer n.mu.Unlock()
	e, ok := n.live[k]
	if !ok {
		return
	}
	n.detach(k, e)
	var gone func(k K)
	gone = func(k K) {
		for _, c := range n.kids[k] {
			gone(c)
		}
		delete(n.kids, k)
		delete(n.live, k)
	}
	gone(k)
	n.queue(Change[K]{ChangeRemoved, k})
}

// Reset replaces the whole tree with roots and, under each node,
// children(node). Safe from any goroutine.
func (n *Nodes[K, T]) Reset(roots []T, children func(T) []T) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.live, n.kids, n.root = map[K]treeEntry[K, T]{}, map[K][]K{}, nil
	var add func(rows []T, parent *K)
	add = func(rows []T, parent *K) {
		for _, r := range rows {
			k := n.key(r)
			if _, dup := n.live[k]; dup {
				continue
			}
			e := treeEntry[K, T]{row: r, root: parent == nil}
			if parent != nil {
				e.parent = *parent
			}
			n.live[k] = e
			n.attach(k, e)
			if children != nil {
				add(children(r), &k)
			}
		}
	}
	add(roots, nil)
	n.queue(Change[K]{Kind: ChangeReset})
}

// Lookup is the current node with key k, whether or not a view has seen it
// yet. Safe from any goroutine.
func (n *Nodes[K, T]) Lookup(k K) (T, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	e, ok := n.live[k]
	return e.row, ok
}

// deliver runs on the UI goroutine: the views' copy catches up, then the
// subscribers hear what changed.
func (n *Nodes[K, T]) deliver() {
	n.mu.Lock()
	s := treeSnap[K, T]{rows: make(map[K]T, len(n.live)), kids: make(map[K][]K, len(n.kids)), roots: append([]K(nil), n.root...)}
	for k, e := range n.live {
		s.rows[k] = e.row
	}
	for k, c := range n.kids {
		s.kids[k] = append([]K(nil), c...)
	}
	n.shown = s
	changes := n.pend
	n.pend = nil
	fns := make([]func([]Change[K]), 0, len(n.subs))
	for id := 0; id < n.next; id++ {
		if fn, ok := n.subs[id]; ok {
			fns = append(fns, fn)
		}
	}
	n.mu.Unlock()
	for _, fn := range fns {
		fn(changes)
	}
}

// Len is the number of nodes under parent (nil for the top level) as the
// views last saw them.
func (n *Nodes[K, T]) Len(parent *K) int {
	if parent == nil {
		return len(n.shown.roots)
	}
	return len(n.shown.kids[*parent])
}

// Key is the key of the i'th node under parent.
func (n *Nodes[K, T]) Key(parent *K, i int) K {
	if parent == nil {
		return n.shown.roots[i]
	}
	return n.shown.kids[*parent][i]
}

// At is the node with key k.
func (n *Nodes[K, T]) At(k K) T { return n.shown.rows[k] }

// Subscribe calls fn with each delivery of changes.
func (n *Nodes[K, T]) Subscribe(fn func([]Change[K])) (cancel func()) {
	n.mu.Lock()
	defer n.mu.Unlock()
	id := n.next
	n.next++
	n.subs[id] = fn
	return func() {
		n.mu.Lock()
		delete(n.subs, id)
		n.mu.Unlock()
	}
}

// BindTree shows m in t, one line of text(node) each. The tree is rebuilt on
// every change to m; which nodes are open and which is chosen carry over by
// key, and if the chosen node is removed nothing is chosen. New nodes start
// closed.
func BindTree[K comparable, T any](t *Tree, m TreeModel[K, T], text func(T) string) {
	open := map[K]bool{}
	var chosen K
	have := false
	all := map[*TreeNode]K{}
	byKey := map[K]*TreeNode{}
	var build func(parent *K) []*TreeNode
	build = func(parent *K) []*TreeNode {
		var out []*TreeNode
		for i := 0; i < m.Len(parent); i++ {
			k := m.Key(parent, i)
			n := &TreeNode{Text: text(m.At(k)), Open: open[k]}
			all[n], byKey[k] = k, n
			n.Children = build(&k)
			out = append(out, n)
		}
		return out
	}
	rebuild := func() {
		for n, k := range all { // what the user opened, before the nodes are replaced
			open[k] = n.Open
		}
		all, byKey = map[*TreeNode]K{}, map[K]*TreeNode{}
		t.Roots = build(nil)
		t.Selected = nil
		if have {
			t.Selected = byKey[chosen]
			have = t.Selected != nil
		}
		if t.app != nil {
			t.app.dirty = true
		}
	}
	prev := t.OnChange
	t.OnChange = func(n *TreeNode) {
		if k, ok := all[n]; ok {
			chosen, have = k, true
		} else {
			have = false
		}
		if prev != nil {
			prev(n)
		}
	}
	rebuild()
	m.Subscribe(func([]Change[K]) { rebuild() })
}
