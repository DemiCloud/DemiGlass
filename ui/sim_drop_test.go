package ui

import "testing"

type simZoneView struct{ got *[]DragData }

func (v simZoneView) Draw(c *Canvas, r Rect) {
	c.Text("Drop here", r.X+8, r.Y+8, 14, false, RGBA{255, 255, 255, 255})
	c.DropZone(DropZone{Rect: r, Kinds: DropFiles | DropText,
		Drop: func(d DragData) { *v.got = append(*v.got, d) }})
}
func (simZoneView) Event(Event) bool { return false }

func TestSimDrop(t *testing.T) {
	var got []DragData
	s := NewSim(Config{Root: simZoneView{&got}}, 400, 300)
	s.DragOver(50, 50, DragData{Files: []string{"/a/b.txt"}})
	if !s.App().drag.active {
		t.Fatal("hover did not start a drag")
	}
	s.DragLeave()
	if s.App().drag.active {
		t.Fatal("leave left the drag active")
	}
	s.Drop(50, 50, DragData{Files: []string{"/a/b.txt"}})
	if err := s.DropOnText("Drop here", DragData{Text: "https://example.org/x"}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Files[0] != "/a/b.txt" || got[1].Text != "https://example.org/x" {
		t.Fatalf("drops = %+v", got)
	}
	if s.DropOnText("nowhere", DragData{Text: "x"}) == nil {
		t.Fatal("missing text not reported")
	}
}
