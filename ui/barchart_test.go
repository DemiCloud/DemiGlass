package ui

import (
	"os"
	"slices"
	"testing"
)

type chartView struct{ rows, cols BarChart }

func newChartView() *chartView {
	v := &chartView{}
	v.rows = BarChart{
		Categories: []string{"local", "free", "haiku"},
		Stacked:    true,
		Series: []ChartSeries{
			{Name: "ok", Values: []float64{40, 12, 1}},
			{Name: "failed", Values: []float64{5, 0, 3}},
			{Name: "skipped", Values: []float64{8, 20}},
		},
	}
	v.cols = BarChart{
		Categories: []string{"Mon", "Tue", "Wed", "Thu", "Fri"},
		Columns:    true,
		Series: []ChartSeries{
			{Name: "read", Values: []float64{900, 400, 700, 100, 1}},
			{Name: "written", Values: []float64{200, 300, 100, 50, 0}},
		},
	}
	return v
}

func (v *chartView) Draw(c *Canvas, _ Rect) {
	v.rows.Draw(c, Rect{10, 10, c.Cols(460, 58), c.Rows(130, 6)})
	v.cols.Draw(c, Rect{10, c.Rows(160, 8), c.Cols(460, 58), c.Rows(160, 8)})
}

func (v *chartView) Event(e Event) bool { return v.rows.Event(e) || v.cols.Event(e) }

func TestBarChartKeys(t *testing.T) {
	v := newChartView()
	var clicked []int
	v.rows.OnClick = func(cat, s int) { clicked = append(clicked, cat, s) }
	s := NewSim(Config{Root: v}, 480, 340)
	defer s.Close()
	s.Frame()
	s.App().Focus(&v.rows)
	s.Frame()
	for _, k := range []int32{scRight, scReturn, scEnd, scSpace} {
		s.Key(k)
		s.Frame()
	}
	if want := []int{0, 1, 2, 2}; !slices.Equal(clicked, want) {
		t.Fatalf("clicked %v, want %v", clicked, want)
	}
	if path := os.Getenv("CHART_PNG"); path != "" {
		if err := s.PNG(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBarChartClick(t *testing.T) {
	v := newChartView()
	var clicked []int
	v.rows.OnClick = func(cat, s int) { clicked = append(clicked, cat, s) }
	s := NewSim(Config{Root: v}, 480, 340)
	defer s.Close()
	s.Frame()
	n, ok := s.FindNode(RoleButton, "free, ok")
	if !ok {
		t.Fatal("no node for the bar")
	}
	s.Click(n.R.X+n.R.W/2, n.R.Y+n.R.H/2)
	if want := []int{1, 0}; !slices.Equal(clicked, want) {
		t.Fatalf("clicked %v, want %v", clicked, want)
	}
}

func TestBarChartLengths(t *testing.T) {
	if got := barLen(1, 500, 100, 8); got != 8 {
		t.Errorf("a small value is %d long, want one unit", got)
	}
	if got := barLen(0, 500, 100, 8); got != 0 {
		t.Errorf("zero is %d long", got)
	}
	v := newChartView()
	if got := v.rows.value(2, 2); got != 0 {
		t.Errorf("a missing value is %v", got)
	}
}

func TestBarChartSolid(t *testing.T) {
	v := newChartView()
	v.rows.Solid = true
	s := NewSim(Config{Root: v}, 640, 340)
	s.Frame()
	if !v.rows.solid() || v.cols.solid() {
		t.Fatal("Solid must apply to the chart that sets it, and only that one")
	}
	if p := os.Getenv("SHOT"); p != "" {
		writePNG(t, s, p)
	}
}

func TestBarChartCell(t *testing.T) {
	v := newChartView()
	s := NewCellSim(Config{Root: v}, 64, 17)
	s.Frame()
	t.Log("\n" + s.Grid())
}

func TestBarChartHoverAndZoom(t *testing.T) {
	v := newChartView()
	s := NewSim(Config{Root: v}, 640, 340)
	defer s.Close()
	s.Frame()
	over := func(name string) {
		n, ok := s.FindNode(RoleText, name)
		if !ok {
			t.Fatalf("no bar %q", name)
		}
		s.Move(n.R.X+n.R.W/2, n.R.Y+n.R.H/2)
		s.Frame()
	}
	over("haiku, ok") // a sliver
	if !s.Has("haiku · ok: 1") || s.Has("haiku · failed: 3") {
		t.Fatalf("the tooltip should name the one segment:\n%s", s.Dump())
	}
	if p := os.Getenv("SHOT"); p != "" {
		writePNG(t, s, p)
	}
	width := func() int32 {
		n, _ := s.FindNode(RoleText, "haiku, failed")
		return n.R.W
	}
	before := width()
	if err := s.Invoke(RoleButton, "haiku"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if _, ok := s.FindNode(RoleText, "local, ok"); ok {
		t.Fatal("a category shown alone must hide the others")
	}
	if width() <= before {
		t.Fatalf("zooming must lengthen the bar: %d, was %d", width(), before)
	}
	if p := os.Getenv("SHOT2"); p != "" {
		writePNG(t, s, p)
	}
	over("haiku, failed")
	n, _ := s.FindNode(RoleText, "haiku, failed")
	s.Click(n.R.X+n.R.W/2, n.R.Y+n.R.H/2) // on to the one bar
	if _, ok := s.FindNode(RoleText, "haiku, ok"); ok {
		t.Fatal("the second step shows the bar alone")
	}
	s.App().Focus(&v.rows)
	s.Frame()
	if err := s.Invoke(RoleButton, "× haiku"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if _, ok := s.FindNode(RoleText, "local, ok"); !ok {
		t.Fatal("× must show everything again")
	}
	s.Type("+")
	if !v.rows.onlyCat.on {
		t.Fatal("+ must zoom in")
	}
	s.Type("-")
	if v.rows.zoomed() {
		t.Fatal("- must zoom out")
	}
}
