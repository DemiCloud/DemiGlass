package ui

import "testing"

// simDragView has a source on the left and a drop zone on the right.
type simDragView struct {
	data DragData
	got  *[]DragData
}

func (v simDragView) Draw(c *Canvas, r Rect) {
	src := Rect{r.X, r.Y, r.W / 2, r.H}
	c.DragSource(src, func() (DragData, bool) { return v.data, true })
	c.DropZone(DropZone{Rect: Rect{r.X + r.W/2, r.Y, r.W / 2, r.H}, Kinds: DropFiles | DropText | DropValue,
		Drop: func(d DragData) { *v.got = append(*v.got, d) }})
}
func (simDragView) Event(Event) bool { return false }

func (s *Sim) mouse(kind EventKind, x, y int32) {
	s.send(Event{Kind: kind, X: x, Y: y, Button: 1, Clicks: 1})
}

func TestWindowDragDrops(t *testing.T) {
	var got []DragData
	s := NewSim(Config{Root: simDragView{DragData{Text: "hello", Value: 7}, &got}}, 400, 300)
	s.mouse(EventMouseDown, 20, 20)
	s.mouse(EventMouseMove, 40, 20)
	if !s.App().drag.active {
		t.Fatal("moving off a source's press did not start a drag")
	}
	s.mouse(EventMouseMove, 300, 100)
	s.mouse(EventMouseUp, 300, 100)
	if len(got) != 1 || got[0].Text != "hello" || got[0].Value != 7 {
		t.Fatalf("drops = %+v", got)
	}
	if s.App().drag.active {
		t.Fatal("drag still active after the drop")
	}
}

func TestWindowDragEscCancels(t *testing.T) {
	var got []DragData
	s := NewSim(Config{Root: simDragView{DragData{Text: "hello"}, &got}}, 400, 300)
	s.mouse(EventMouseDown, 20, 20)
	s.mouse(EventMouseMove, 60, 20)
	s.Key(scEscape)
	if s.App().drag.active {
		t.Fatal("Esc left the drag active")
	}
	s.mouse(EventMouseUp, 300, 100)
	if len(got) != 0 {
		t.Fatalf("a cancelled drag dropped: %+v", got)
	}
}

type fakeOut struct {
	driver
	got []DragData
	ok  bool
}

func (f *fakeOut) dragOut(d DragData) bool { f.got = append(f.got, d); return f.ok }

func TestWindowDragLeavesToOS(t *testing.T) {
	var got []DragData
	s := NewSim(Config{Root: simDragView{DragData{Text: "hello", Value: 7}, &got}}, 400, 300)
	f := &fakeOut{ok: true}
	s.App().win.drv = f
	s.mouse(EventMouseDown, 20, 20)
	s.mouse(EventMouseMove, 40, 20)
	if len(f.got) != 0 {
		t.Fatal("handed to the OS while inside the window")
	}
	s.mouse(EventMouseMove, 450, 20)
	if len(f.got) != 1 || f.got[0].Text != "hello" {
		t.Fatalf("dragOut calls = %+v", f.got)
	}
	if s.App().drag.active {
		t.Fatal("drag still active after the OS took it")
	}
}
