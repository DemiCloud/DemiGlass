package ui

import (
	"strings"
	"testing"
)

func dragFixture() (*dragState, *[]DragData) {
	var got []DragData
	d := &dragState{}
	d.addSource(dragSrc{r: Rect{0, 0, 50, 50}, fn: func() (DragData, bool) {
		return DragData{Text: "hello"}, true
	}})
	d.addTarget(dropTgt{r: Rect{100, 0, 50, 50}, kinds: DropText, drop: func(x DragData) { got = append(got, x) }})
	d.addTarget(dropTgt{r: Rect{200, 0, 50, 50}, kinds: DropFiles, drop: func(x DragData) { got = append(got, x) }})
	return d, &got
}

func TestDragSlop(t *testing.T) {
	d, _ := dragFixture()
	d.pressAt(10, 10, 0)
	if d.moveTo(12, 12) {
		t.Fatal("drag started inside the slop")
	}
	if !d.moveTo(30, 10) {
		t.Fatal("drag did not start past the slop")
	}
}

func TestDragDrop(t *testing.T) {
	d, got := dragFixture()
	d.pressAt(10, 10, 0)
	d.moveTo(120, 10)
	if !d.over(Rect{100, 0, 50, 50}, 0) || d.over(Rect{200, 0, 50, 50}, 0) {
		t.Fatal("wrong target under pointer")
	}
	if all, on := d.zones(0); len(all) != 1 || on == nil {
		t.Fatalf("zones = %d, on = %v", len(all), on)
	}
	if !d.release(0) || len(*got) != 1 || (*got)[0].Text != "hello" {
		t.Fatalf("drop = %v", *got)
	}
	if d.active || d.release(0) {
		t.Fatal("drag still active")
	}
}

func TestDragWrongKindAndCancel(t *testing.T) {
	d, got := dragFixture()
	d.pressAt(10, 10, 0)
	d.moveTo(220, 10) // a files target; the drag carries text
	if d.target(0) != nil {
		t.Fatal("target took the wrong kind")
	}
	d.release(0)
	d.pressAt(10, 10, 0)
	d.moveTo(120, 10)
	d.cancel()
	if d.release(0) || len(*got) != 0 {
		t.Fatal("cancelled drag dropped")
	}
}

func TestDragAccept(t *testing.T) {
	d := &dragState{}
	d.addSource(dragSrc{r: Rect{0, 0, 10, 10}, fn: func() (DragData, bool) { return DragData{Value: 3}, true }})
	n := 0
	d.addTarget(dropTgt{r: Rect{50, 0, 10, 10}, kinds: DropValue, accept: func(x DragData) bool { return x.Value == 4 }, drop: func(DragData) { n++ }})
	d.pressAt(1, 1, 0)
	d.moveTo(55, 5)
	d.release(0)
	if n != 0 {
		t.Fatal("accept ignored")
	}
}

func TestDragLayers(t *testing.T) {
	d := &dragState{}
	d.addSource(dragSrc{r: Rect{0, 0, 10, 10}, layer: 0, fn: func() (DragData, bool) { return DragData{Text: "x"}, true }})
	d.pressAt(1, 1, 1) // a dialog is open: the page source is covered
	if d.press != nil {
		t.Fatal("covered source took the press")
	}
}

func TestDropExternal(t *testing.T) {
	d, got := dragFixture()
	d.enterExternal(220, 10, DropFiles, DragData{})
	if d.target(0) == nil || d.ghost() != "" {
		t.Fatal("external hover")
	}
	if !d.dropExternal(220, 10, DragData{Files: []string{"/a/b.txt"}}, 0) || len(*got) != 1 {
		t.Fatal("files not taken")
	}
	if d.dropExternal(120, 10, DragData{Files: []string{"/a/b.txt"}}, 0) {
		t.Fatal("text target took files")
	}
	if d.active {
		t.Fatal("drag left active")
	}
}

func TestDropExternalText(t *testing.T) {
	d, got := dragFixture()
	if d.dropExternal(220, 10, DragData{Text: "hi"}, 0) {
		t.Fatal("files target took text")
	}
	if len(*got) != 0 {
		t.Fatal("files target called")
	}
	d.enterExternal(120, 10, DropText, DragData{})
	if d.target(0) == nil {
		t.Fatal("text hover has no target")
	}
	if !d.dropExternal(120, 10, DragData{Text: "hi"}, 0) {
		t.Fatal("text not taken")
	}
}

func TestDragGhost(t *testing.T) {
	d := &dragState{active: true, data: DragData{Files: []string{`C:\x\a.txt`, "b"}}}
	if g := d.ghost(); g != "a.txt +1" {
		t.Fatalf("ghost = %q", g)
	}
	d.data = DragData{Value: 1, Label: "Row"}
	if d.ghost() != "Row" {
		t.Fatal("label")
	}
}

func TestDropPanelOnlyForLargeZones(t *testing.T) {
	s := NewSim(Config{Root: vlView{&VirtualList{Len: func() int { return 0 }}}}, 400, 300)
	s.Frame()
	big := dropTgt{r: Rect{0, 0, 380, 280}, hint: "Drop files"}
	small := dropTgt{r: Rect{0, 0, 120, 24}, hint: "Drop"}
	if !s.a.dropPanel(big, RGBA{}, RGBA{}, true) {
		t.Fatal("a large zone should draw as a panel")
	}
	if s.a.dropPanel(small, RGBA{}, RGBA{}, true) {
		t.Fatal("a one-row zone should stay a plain highlight")
	}
	big.style = DropHighlight
	if s.a.dropPanel(big, RGBA{}, RGBA{}, true) {
		t.Fatal("DropHighlight must not draw a panel")
	}
}

type zoneView struct {
	got   *[]string
	inner Rect
}

func (v zoneView) Draw(c *Canvas, r Rect) {
	c.DropWindow(DropZone{Kinds: DropFiles, Hint: "Drop ISOs",
		Drop: func(d DragData) { *v.got = append(*v.got, d.Files...) }})
	c.DropZone(DropZone{Rect: v.inner, Kinds: DropText, Style: DropHighlight, Drop: func(DragData) {}})
}
func (v zoneView) Event(Event) bool { return false }

func TestDropWindowTakesFilesAnywhere(t *testing.T) {
	var got []string
	s := NewSim(Config{Root: zoneView{&got, Rect{10, 10, 100, 24}}}, 400, 300)
	s.Frame()
	s.a.dragOver(350, 250, DropFiles, DragData{})
	s.Frame()
	if zones, on := s.a.drag.zones(s.a.top()); len(zones) != 1 || on == nil || on.r.W != s.a.win.w {
		t.Fatalf("zones %d, on %v", len(zones), on)
	}
	s.a.dropData(350, 250, DragData{Files: []string{"a.iso"}})
	if len(got) != 1 || got[0] != "a.iso" {
		t.Fatalf("got %v", got)
	}
}

// picky accepts only .png files; Reject says why the rest are turned away.
type picky struct {
	got    *[]string
	reject string
	eff    DropEffect
	paint  func(*Canvas, DropPaint)
}

func (v picky) Draw(c *Canvas, r Rect) {
	c.DropWindow(DropZone{Kinds: DropFiles, Reject: v.reject, Effect: v.eff, Paint: v.paint,
		Accept: func(d DragData) bool {
			for _, f := range d.Files {
				if !strings.HasSuffix(f, ".png") {
					return false
				}
			}
			return true
		},
		Drop: func(d DragData) { *v.got = append(*v.got, d.Files...) }})
}
func (v picky) Event(Event) bool { return false }

func TestDropAcceptRefusesOtherFiles(t *testing.T) {
	var got []string
	s := NewSim(Config{Root: picky{&got, "Wrong file type", DropMove, nil}}, 400, 300)
	s.Frame()
	s.a.dragOver(50, 50, DropFiles, DragData{Files: []string{"a.png"}})
	s.Frame()
	top := s.a.top()
	if s.a.drag.refusing(top) != nil || s.a.drag.effect(top) != DropMove {
		t.Fatalf("a.png refused or wrong effect %v", s.a.drag.effect(top))
	}
	s.a.dragOver(50, 50, DropFiles, DragData{Files: []string{"a.iso"}})
	s.Frame()
	if s.a.drag.refusing(top) == nil || s.a.drag.effect(top) != dropNone {
		t.Fatal("a.iso should be refused with no-drop effect")
	}
	s.a.dropData(50, 50, DragData{Files: []string{"a.iso"}})
	if len(got) != 0 {
		t.Fatalf("refused drop delivered %v", got)
	}
	s.a.dropData(50, 50, DragData{Files: []string{"a.png"}})
	if len(got) != 1 {
		t.Fatalf("accepted drop lost: %v", got)
	}
}

func TestDropRefusedPassesThroughWithoutReject(t *testing.T) {
	var got []string
	s := NewSim(Config{Root: picky{&got, "", DropCopy, nil}}, 400, 300)
	s.Frame()
	s.a.dragOver(50, 50, DropFiles, DragData{Files: []string{"a.iso"}})
	s.Frame()
	top := s.a.top()
	if s.a.drag.refusing(top) != nil || s.a.drag.target(top) != nil {
		t.Fatal("no Reject text: the drag should pass through, not be refused")
	}
}

func TestDropPaintReplacesOverlay(t *testing.T) {
	var got []DropPaint
	var files []string
	v := picky{&files, "Wrong file type", DropCopy, func(_ *Canvas, p DropPaint) { got = append(got, p) }}
	s := NewSim(Config{Root: v}, 400, 300)
	s.Frame()
	s.a.dragOver(50, 50, DropFiles, DragData{Files: []string{"a.txt"}})
	s.Frame()
	if len(got) == 0 || !got[len(got)-1].Refused || got[len(got)-1].Text != "Wrong file type" {
		t.Fatalf("paint calls %+v", got)
	}
}

func TestWebURIs(t *testing.T) {
	got := webURIs("# c\r\nfile:///a\r\nhttps://example.org/x.png\r\n\r\nhttp://example.com/\r\n")
	if want := "https://example.org/x.png\nhttp://example.com/"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if webURIs("file:///a\n") != "" {
		t.Fatal("file uri taken as web")
	}
}
