package ui

import "testing"

func TestDiffNodes(t *testing.T) {
	box := Node{Role: RoleCheckBox, Name: "Dark", R: Rect{10, 10, 20, 20}}
	on := box
	on.Checked = true
	renamed := box
	renamed.Name = "Light"
	other := renamed
	other.R.Y = 40
	for _, c := range []struct {
		name     string
		old, now Node
		want     axChange
	}{
		{"same", box, box, 0},
		{"checked", box, on, axChecked},
		{"renamed in place", box, renamed, axName},
		{"another widget at the index", box, other, 0},
		{"another role", box, Node{Role: RoleButton, Name: "Dark", R: box.R}, 0},
	} {
		var got axChange
		if d := diffNodes([]Node{c.old}, []Node{c.now}); len(d) > 0 {
			got = d[0].what
		}
		if got != c.want {
			t.Errorf("%s: changes %b, want %b", c.name, got, c.want)
		}
	}
}

func TestTextEdit(t *testing.T) {
	for _, c := range []struct {
		old, now string
		pos      int
		del, ins string
	}{
		{"", "h", 0, "", "h"},
		{"hé", "héllo", 2, "", "llo"},
		{"abc", "ac", 1, "b", ""},
		{"aaa", "aa", 2, "a", ""},
		{"cat", "cot", 1, "a", "o"},
	} {
		if pos, del, ins := textEdit(c.old, c.now); pos != c.pos || del != c.del || ins != c.ins {
			t.Errorf("%q -> %q: %d %q %q", c.old, c.now, pos, del, ins)
		}
	}
}

func TestA11yReportsChanges(t *testing.T) {
	v := &a11yView{}
	s := NewSim(Config{Root: v}, 400, 300)
	var got []a11yChange
	s.App().ax.br = &a11yBridge{changed: func(c []a11yChange) { got = append(got, c...) }}
	s.App().a11yEnable()
	s.Frame()
	s.Frame()
	if len(got) != 0 {
		t.Fatalf("changes with nothing changed: %+v", got)
	}
	v.f.Text = "hi"
	s.Frame()
	if len(got) != 1 || got[0].what != axValue || got[0].now.Value != "hi" {
		t.Fatalf("changes = %+v", got)
	}
}

func TestA11yReportsStructure(t *testing.T) {
	v := &a11yView{}
	s := NewSim(Config{Root: v}, 400, 300)
	var got int
	s.App().ax.br = &a11yBridge{restructure: func(_, _ []Node) { got++ }}
	s.App().a11yEnable()
	s.Frame()
	s.Frame()
	got = 0
	v.f.Text = "hi"
	s.Frame()
	if got != 0 {
		t.Fatal("a new value is not a new structure")
	}
	(&Panel{Title: "P"}).Open(s.App())
	s.Frame()
	s.Frame()
	if got != 1 {
		t.Fatalf("restructures after opening a panel = %d, want 1", got)
	}
}
