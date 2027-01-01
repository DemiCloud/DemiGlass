package ui

import "testing"

type actView struct {
	sl   Slider
	list List
	dark bool
}

func (v *actView) Draw(c *Canvas, r Rect) {
	c.Checkbox(10, 10, v.dark, "Dark", func() { v.dark = !v.dark })
	v.sl.Draw(c, 10, 50, 200)
	v.list.Draw(c, Rect{X: 10, Y: 100, W: 200, H: 120})
}
func (v *actView) Event(Event) bool { return false }

// A screen reader moves the keyboard to a control and sets a slider.
func TestA11yGrabAndSet(t *testing.T) {
	v := &actView{sl: Slider{Max: 10, Step: 1}, list: List{Items: []string{"Alice", "Bob"}}}
	s := NewSim(Config{Root: v}, 400, 300)
	a := s.App()
	a.a11yEnable()
	s.Frame()
	node := func(match func(Node) bool) Node {
		t.Helper()
		nodes, _ := a.a11yNodes()
		for _, n := range nodes {
			if match(n) {
				return n
			}
		}
		t.Fatalf("no such node in %v", nodes)
		return Node{}
	}
	for _, want := range []func(Node) bool{
		func(n Node) bool { return n.Name == "Bob" }, // a row: its list takes the keyboard
		func(n Node) bool { return n.Role == RoleSlider },
		func(n Node) bool { return n.Name == "Dark" },
	} {
		n := node(want)
		if !a.a11yGrab(n) {
			t.Fatalf("%q takes no focus", n.Name)
		}
		s.Frame()
		s.Frame()
		if a.focusKey != n.stop {
			t.Errorf("%q: focus on %v, want %v", n.Name, a.focusKey, n.stop)
		}
	}
	node(func(n Node) bool { return n.Role == RoleSlider }).set(6.6)
	if v.sl.Value != 7 {
		t.Errorf("slider = %v, want 7", v.sl.Value)
	}
}
