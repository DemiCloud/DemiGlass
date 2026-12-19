package ui

import "testing"

type groupView struct {
	g     *GroupBox
	inner *Rect
}

func (v groupView) Draw(c *Canvas, r Rect) {
	*v.inner = v.g.Draw(c, Rect{r.X + 10, r.Y + 10, 200, 100})
}
func (v groupView) Event(e Event) bool { return false }

func TestGroupBox(t *testing.T) {
	var in Rect
	g := &GroupBox{Title: "Options"}
	s := NewSim(Config{Root: groupView{g, &in}}, 300, 200)
	tt, ok := s.Find("Options")
	if !ok {
		t.Fatal("title not shown")
	}
	if tt.Rect.X <= 10 || tt.Rect.Y != 10 {
		t.Fatalf("title at %v", tt.Rect)
	}
	if in.X <= 10 || in.Y <= tt.Rect.Y+tt.Rect.H || in.X+in.W >= 210 || in.Y+in.H >= 110 || in.W <= 0 || in.H <= 0 {
		t.Fatalf("inner rect %v not inside the frame", in)
	}
}

func TestGroupBoxLightTheme(t *testing.T) {
	var in Rect
	lt := LightTheme()
	s := NewSim(Config{Root: groupView{&GroupBox{Title: "Light"}, &in}, Theme: &lt}, 300, 200)
	if !s.Has("Light") {
		t.Fatal("title not shown in the light theme")
	}
}
