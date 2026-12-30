package ui

import (
	"os"
	"testing"
)

type stepsView struct {
	steps Steps
	h     int32
}

func (v *stepsView) Draw(c *Canvas, _ Rect) {
	v.h = v.steps.Draw(c, c.Cols(10, 1), c.Rows(10, 0), c.Cols(300, 38))
}

func (v *stepsView) Event(Event) bool { return false }

func newStepsView() *stepsView {
	return &stepsView{steps: Steps{Items: []Step{
		{Title: "local", Badge: "required", Chips: []string{"alice (small-model)", "bob (large-model)", "example.com"}},
		{Title: "free"},
		{Title: "haiku", Chips: []string{"default"}},
	}}}
}

func TestSteps(t *testing.T) {
	v := newStepsView()
	s := NewSim(Config{Root: v}, 320, 260)
	defer s.Close()
	s.Frame()
	n, ok := s.FindNode(RoleListItem, "local")
	if !ok || n.Value != "required: alice (small-model), bob (large-model), example.com" || n.Pos != 1 || n.Of != 3 {
		t.Fatalf("node %+v", n)
	}
	last, _ := s.FindNode(RoleListItem, "haiku")
	if want := last.R.Y + last.R.H - n.R.Y; v.h != want {
		t.Fatalf("height %d, want %d", v.h, want)
	}
	if path := os.Getenv("CHART_PNG"); path != "" {
		if err := s.PNG(path); err != nil {
			t.Fatal(err)
		}
	}
	cell := NewCellSim(Config{Root: newStepsView()}, 42, 16)
	cell.Frame()
	t.Log("\n" + cell.Grid())
}
