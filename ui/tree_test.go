package ui

import (
	"fmt"
	"testing"
)

type treeView struct{ tr *Tree }

func (v treeView) Draw(c *Canvas, r Rect) { v.tr.Draw(c, Rect{r.X + 10, r.Y + 10, 200, 150}) }
func (v treeView) Event(e Event) bool     { return v.tr.Event(e) }

func newTreeSim() (*Sim, *Tree, map[string]*TreeNode, *[]string, *[]string) {
	var changed, activated []string
	m := map[string]*TreeNode{}
	mk := func(text string, kids ...*TreeNode) *TreeNode {
		n := &TreeNode{Text: text, Children: kids}
		m[text] = n
		return n
	}
	tr := &Tree{
		Roots: []*TreeNode{
			mk("A", mk("A1"), mk("A2")),
			mk("B", mk("B1", mk("B1a"))),
			mk("C"),
		},
		OnChange:   func(n *TreeNode) { changed = append(changed, n.Text) },
		OnActivate: func(n *TreeNode) { activated = append(activated, n.Text) },
	}
	return NewSim(Config{Root: treeView{tr}}, 300, 200), tr, m, &changed, &activated
}

func shown(tr *Tree) string {
	var s string
	for _, r := range tr.rows {
		s += r.n.Text + " "
	}
	return s
}

func TestTreeClickAndToggle(t *testing.T) {
	s, tr, m, changed, _ := newTreeSim()
	if shown(tr) != "A B C " {
		t.Fatalf("closed: %q", shown(tr))
	}
	s.ClickText("B")
	if tr.Selected != m["B"] || m["B"].Open || len(*changed) != 1 {
		t.Fatalf("click: %v open %v %v", tr.Selected, m["B"].Open, *changed)
	}
	_, y, _ := s.centre("A")
	s.Click(tr.rect.X+1+6+8, y) // the arrow
	if !m["A"].Open || shown(tr) != "A A1 A2 B C " || tr.Selected != m["A"] {
		t.Fatalf("arrow: %q sel %v", shown(tr), tr.Selected)
	}
	s.Click(tr.rect.X+1+6+8, y)
	if m["A"].Open || shown(tr) != "A B C " {
		t.Fatalf("arrow again: %q", shown(tr))
	}
}

func TestTreeDoubleClick(t *testing.T) {
	s, tr, m, _, activated := newTreeSim()
	x, y, _ := s.centre("B")
	s.Move(x, y)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 2})
	if !m["B"].Open || len(*activated) != 1 || (*activated)[0] != "B" {
		t.Fatalf("double click: open %v %v", m["B"].Open, *activated)
	}
	if shown(tr) != "A B B1 C " {
		t.Fatalf("%q", shown(tr))
	}
}

func TestTreeKeys(t *testing.T) {
	s, tr, m, _, activated := newTreeSim()
	s.Key(scDown)
	if tr.Selected != nil {
		t.Fatal("keys work before the tree has focus")
	}
	s.Key(scTab)
	s.Key(scDown)
	if tr.Selected != m["A"] {
		t.Fatalf("down from nothing: %v", tr.Selected)
	}
	s.Key(scRight) // open
	s.Key(scRight) // first child
	if tr.Selected != m["A1"] || !m["A"].Open {
		t.Fatalf("right right: %v", tr.Selected)
	}
	s.Key(scRight) // leaf: nothing
	s.Key(scDown)
	s.Key(scDown)
	if tr.Selected != m["B"] {
		t.Fatalf("down: %v", tr.Selected)
	}
	s.Key(scLeft) // closed: nothing above it
	if tr.Selected != m["B"] {
		t.Fatalf("left at a closed root: %v", tr.Selected)
	}
	s.Key(scUp)
	s.Key(scUp)
	s.Key(scLeft) // A2 -> parent A
	if tr.Selected != m["A"] {
		t.Fatalf("left to parent: %v", tr.Selected)
	}
	s.Key(scLeft) // closes A
	if m["A"].Open {
		t.Fatal("left did not close")
	}
	s.Key(scEnd)
	if tr.Selected != m["C"] {
		t.Fatalf("end: %v", tr.Selected)
	}
	s.Key(scHome)
	s.Key(scReturn)
	if tr.Selected != m["A"] || len(*activated) != 1 || (*activated)[0] != "A" {
		t.Fatalf("home, enter: %v %v", tr.Selected, *activated)
	}
	s.Key(scEscape)
	s.Key(scDown)
	if tr.Selected != m["A"] {
		t.Fatal("key after Esc moved it")
	}
}

func TestTreeCloseParentOfSelection(t *testing.T) {
	s, tr, m, _, _ := newTreeSim()
	m["B"].Open, m["B1"].Open = true, true
	s.Frame()
	tr.Select(m["B1a"])
	tr.Toggle(m["B"])
	if tr.Selected != m["B"] || shown(tr) != "A B C " {
		t.Fatalf("selected %v shown %q", tr.Selected, shown(tr))
	}
}

func TestTreeScrollKeepsSelectionVisible(t *testing.T) {
	var roots []*TreeNode
	for i := 0; i < 50; i++ {
		roots = append(roots, &TreeNode{Text: fmt.Sprintf("N%d", i)})
	}
	tr := &Tree{Roots: roots}
	s := NewSim(Config{Root: treeView{tr}}, 300, 200)
	s.Key(scTab)
	s.Key(scEnd)
	if tr.Selected != roots[49] || tr.top+tr.pageRows() != 50 {
		t.Fatalf("end: top %d", tr.top)
	}
	s.Key(scHome)
	if tr.top != 0 {
		t.Fatalf("home: top %d", tr.top)
	}
	s.Move(50, 50)
	s.send(Event{Kind: EventWheel, X: 50, Y: 50, Wheel: -2})
	if tr.top != 6 {
		t.Fatalf("wheel: top %d", tr.top)
	}
	s.Move(250, 190)
	s.send(Event{Kind: EventWheel, X: 250, Y: 190, Wheel: 2})
	if tr.top != 6 {
		t.Fatalf("wheel outside: top %d", tr.top)
	}
	s.Key(scPageDown)
	if i := tr.index(tr.Selected); i < tr.top || i >= tr.top+tr.pageRows() {
		t.Fatalf("pgdn: sel %d top %d", i, tr.top)
	}
}

func TestTreeEmpty(t *testing.T) {
	tr := &Tree{}
	s := NewSim(Config{Root: treeView{tr}}, 300, 200)
	s.Click(50, 50)
	s.Key(scTab)
	for _, k := range []int32{scDown, scUp, scLeft, scRight, scPageDown, scPageUp, scHome, scEnd, scReturn} {
		s.Key(k)
	}
	s.send(Event{Kind: EventWheel, X: 50, Y: 50, Wheel: -3})
	if tr.Selected != nil || len(s.App().stops) != 0 {
		t.Fatalf("empty tree reacted: %v stops %d", tr.Selected, len(s.App().stops))
	}
	tr.Roots = []*TreeNode{nil, {Text: "X"}} // nil nodes are skipped
	s.Frame()
	if shown(tr) != "X " {
		t.Fatalf("%q", shown(tr))
	}
}

func TestTreeContextMenu(t *testing.T) {
	s, tr, m, _, _ := newTreeSim()
	var asked []string
	tr.OnMenu = func(n *TreeNode) []MenuItem {
		if n == nil {
			asked = append(asked, "")
			return nil
		}
		asked = append(asked, n.Text)
		return []MenuItem{{Label: "Rename " + n.Text}}
	}
	_, y, _ := s.centre("C")
	s.send(Event{Kind: EventMouseDown, X: 30, Y: y, Button: 3, Clicks: 1})
	if len(asked) != 1 || asked[0] != "C" || tr.Selected != m["C"] {
		t.Fatalf("asked %v selected %v", asked, tr.Selected)
	}
	if !s.Has("Rename C") {
		t.Fatal("menu not shown")
	}
}

func TestTreeLazyExpand(t *testing.T) {
	s, tr, m, _, _ := newTreeSim()
	lazy := &TreeNode{Text: "L", Lazy: true}
	tr.Roots = append(tr.Roots, lazy)
	var asked []string
	tr.OnExpand = func(n *TreeNode) {
		asked = append(asked, n.Text)
		n.Children = []*TreeNode{{Text: "L1"}}
	}
	s.Frame()
	if shown(tr) != "A B C L " {
		t.Fatalf("closed: %q", shown(tr))
	}
	s.Key(scTab)
	tr.Select(lazy)
	s.Key(scRight)
	if len(asked) != 1 || asked[0] != "L" || !lazy.Open || lazy.Lazy || shown(tr) != "A B C L L1 " {
		t.Fatalf("asked %v open %v lazy %v shown %q", asked, lazy.Open, lazy.Lazy, shown(tr))
	}
	s.Key(scLeft)
	s.Key(scRight)
	if len(asked) != 1 {
		t.Fatalf("asked again: %v", asked)
	}
	_ = m
}

func TestMenuItemDot(t *testing.T) {
	s, tr, _, _, _ := newTreeSim()
	green := RGBA{R: 40, G: 170, B: 70, A: 255}
	tr.OnMenu = func(n *TreeNode) []MenuItem {
		return []MenuItem{{Label: "Online", Dot: green}, {Label: "Plain"}, {Label: "Ticked", Checked: true, Dot: green}}
	}
	_, y, _ := s.centre("C")
	s.send(Event{Kind: EventMouseDown, X: 30, Y: y, Button: 3, Clicks: 1})
	p := s.App().popup
	if p == nil || p.dot[0] != green || len(p.dot) != 2 {
		t.Fatalf("popup dots %v", p)
	}
}
