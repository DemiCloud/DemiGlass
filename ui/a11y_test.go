package ui

import "testing"

type a11yView struct{ f Field }

func (v *a11yView) Draw(c *Canvas, r Rect) {
	c.Button("Save", 10, 10, 0, func() {})
	c.Checkbox(10, 50, true, "Dark", func() {})
	v.f.Draw(c, 10, 90, 200)
	c.Text("Hello", 10, 140, 13, false, c.Theme().Text)
}
func (v *a11yView) Event(Event) bool { return false }

func TestA11yTree(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 400, 300)
	s.Frame()
	if n, _ := s.App().a11yNodes(); len(n) != 0 {
		t.Fatal("recorded while off")
	}
	s.App().a11yEnable()
	s.Frame()
	n, _ := s.App().a11yNodes()
	want := []Role{RoleButton, RoleCheckBox, RoleEdit, RoleText}
	if len(n) != len(want) {
		t.Fatalf("nodes = %+v", n)
	}
	for i, r := range want {
		if n[i].Role != r {
			t.Errorf("node %d role %v, want %v (%+v)", i, n[i].Role, r, n[i])
		}
	}
	if n[0].Name != "Save" || !n[1].Checked || n[3].Name != "Hello" {
		t.Errorf("nodes = %+v", n)
	}
}

func TestA11yFocus(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 400, 300)
	s.App().a11yEnable()
	s.Frame()
	s.Key(scTab)
	n, foc := s.App().a11yNodes()
	t.Logf("focus index %d nodes %+v", foc, n)
	got := -1
	for i, x := range n {
		if x.Focused {
			got = i
		}
	}
	if got < 0 {
		t.Fatal("no node focused after Tab")
	}
}

func TestA11yFocusWalk(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 400, 300)
	s.App().a11yEnable()
	s.Frame()
	for i := 0; i < 4; i++ {
		s.Key(scTab)
		n, _ := s.App().a11yNodes()
		f := -1
		for j, x := range n {
			if x.Focused {
				f = j
			}
		}
		t.Logf("tab %d -> node %d", i+1, f)
	}
}

func TestA11yFocusFallback(t *testing.T) {
	tb := &Tabs{Titles: []string{"Alpha", "Beta"}}
	s := NewSim(Config{Root: &tabsOnly{tb}}, 300, 200)
	s.App().a11yEnable()
	s.Frame()
	s.Key(scTab)
	n, _ := s.App().a11yNodes()
	for _, x := range n {
		if x.Focused && x.Role == RoleTab && x.Name == "Alpha" && x.Selected {
			return
		}
	}
	t.Fatalf("focused tab is not a node: %+v", n)
}

type listOnly struct{ l *List }

func (v *listOnly) Draw(c *Canvas, r Rect) { v.l.Draw(c, r) }
func (v *listOnly) Event(e Event) bool     { return v.l.Event(e) }

func TestA11yListRows(t *testing.T) {
	l := &List{Items: []string{"Alice", "Bob"}, Selected: 1}
	s := NewSim(Config{Root: &listOnly{l}}, 300, 200)
	s.App().a11yEnable()
	s.Frame()
	n, _ := s.App().a11yNodes()
	got := 0
	for _, x := range n {
		if x.Role == RoleListItem && x.Selected == (x.Name == "Bob") && (x.Name == "Alice" || x.Name == "Bob") {
			got++
		}
	}
	if got != 2 {
		t.Fatalf("want 2 list rows, got %d: %+v", got, n)
	}
	for _, x := range n {
		if x.Name == "Bob" && (x.Pos != 2 || x.Of != 2) {
			t.Errorf("Bob is %d of %d, want 2 of 2", x.Pos, x.Of)
		}
	}
}

func TestAnnounce(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 400, 300)
	var got []string
	a := s.App()
	a.ax.br = &a11yBridge{alert: func(t string) { got = append(got, t) }}
	a.Announce("off")
	a.ax.on = true
	a.Announce("saved")
	a.Toast("copied")
	a.Announce("")
	if len(got) != 2 || got[0] != "saved" || got[1] != "copied" {
		t.Fatalf("announcements = %q", got)
	}
}

type liveBarView struct{ bar *StatusBar }

func (v *liveBarView) Draw(c *Canvas, r Rect) {
	h := v.bar.Height(c)
	v.bar.Draw(c, Rect{r.X, r.Y + r.H - h, r.W, h})
}
func (v *liveBarView) Event(Event) bool { return false }

func TestStatusBarLive(t *testing.T) {
	bar := &StatusBar{Sections: []StatusSection{{Text: "Ready", Live: true}, {Text: "quiet"}}}
	s := NewSim(Config{Root: &liveBarView{bar}}, 400, 300)
	var got []string
	a := s.App()
	a.ax.on = true
	a.ax.br = &a11yBridge{alert: func(t string) { got = append(got, t) }}
	s.Frame()
	s.Frame()
	bar.Sections[0].Text = "Saved"
	bar.Sections[1].Text = "still quiet"
	s.Frame()
	s.Frame()
	if len(got) != 1 || got[0] != "Saved" {
		t.Fatalf("announcements = %q", got)
	}
}

func TestMergeRegions(t *testing.T) {
	in := []Node{
		{Role: RoleButton, Name: "ok", R: Rect{0, 0, 10, 10}},
		{Role: RoleText, Name: "one", R: Rect{0, 20, 50, 10}},
		{Role: RoleText, Name: "two", R: Rect{0, 30, 50, 10}},
		{Role: RoleText, Name: "out", R: Rect{0, 200, 50, 10}},
	}
	got := mergeRegions(in, []a11yRegion{{Rect{0, 15, 100, 40}, "Lines"}})
	if len(got) != 3 || got[1].Name != "Lines" || got[1].Value != "one\ntwo" || got[2].Name != "out" {
		t.Fatalf("got %+v", got)
	}
}

func TestSimNodes(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 400, 300)
	if _, ok := s.FindNode(RoleButton, "Save"); !ok {
		t.Fatal("no Save button")
	}
	if err := s.Invoke(RoleCheckBox, "Dark"); err != nil {
		t.Fatal(err)
	}
	if err := s.Invoke(RoleButton, "Nope"); err == nil {
		t.Fatal("missing node should fail")
	}
	if s.Tree() == "" {
		t.Fatal("empty tree")
	}
}

func TestDescribe(t *testing.T) {
	nodes := []Node{
		{Role: RoleButton, Name: "Save", R: Rect{10, 10, 60, 24}},
		{Role: RoleButton, Name: "Open", R: Rect{100, 10, 60, 24}},
	}
	describe(nodes, []a11yRegion{{Rect{0, 0, 80, 40}, "Write the file"}})
	if nodes[0].Describe != "Write the file" || nodes[1].Describe != "" {
		t.Fatalf("got %+v", nodes)
	}
}

func TestAddContext(t *testing.T) {
	row := Rect{0, 0, 200, 30}
	nodes := []Node{
		{Role: RoleListItem, Name: "row", R: row},
		{Role: RoleText, Name: "Alice", R: Rect{4, 4, 50, 20}},
		{Role: RoleButton, Name: "Delete", R: Rect{100, 4, 60, 22}},
		{Role: RoleButton, Name: "Delete", R: Rect{100, 40, 60, 22}},
		{Role: RoleCheckBox, R: Rect{170, 4, 20, 22}},
	}
	addContext(nodes, []a11yRegion{{row, "Alice"}})
	if nodes[0].Name != "row" || nodes[1].Name != "Alice" {
		t.Fatalf("row or text changed: %+v", nodes[:2])
	}
	if nodes[2].Name != "Delete, Alice" || nodes[3].Name != "Delete" || nodes[4].Name != "Alice" {
		t.Fatalf("got %+v", nodes[2:])
	}
}

func TestHighContrastTheme(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 400, 300)
	a := s.App()
	if a.HighContrast() {
		t.Fatal("default theme is high contrast")
	}
	a.SetTheme(HighContrastTheme())
	s.Frame()
	if !a.HighContrast() || a.Following() {
		t.Fatalf("HighContrast %v, Following %v", a.HighContrast(), a.Following())
	}
	if th := HighContrastTheme(); th.Background != (RGBA{0, 0, 0, 255}) || th.Text != (RGBA{255, 255, 255, 255}) {
		t.Fatalf("palette %+v", th)
	}
}

func TestA11yContainers(t *testing.T) {
	l := &List{Items: []string{"Alice", "Bob"}}
	s := NewSim(Config{Root: &listOnly{l}}, 300, 200)
	s.App().a11yEnable()
	s.Frame()
	n, _ := s.App().a11yNodes()
	box, rows := -1, 0
	for i, x := range n {
		if x.Role == RoleList {
			box = i
		}
	}
	if box < 0 {
		t.Fatalf("no list container: %+v", n)
	}
	for _, x := range n {
		if x.Role == RoleListItem && x.up == box+1 {
			rows++
		}
	}
	if rows != 2 || n[box].up != 0 {
		t.Fatalf("list holds %d rows (want 2), up %d: %+v", rows, n[box].up, n)
	}
}
