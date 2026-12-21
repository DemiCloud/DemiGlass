package ui

import (
	"fmt"
	"strings"
	"testing"
)

type treeBox struct{ t *Tree }

func (v treeBox) Draw(c *Canvas, r Rect) { v.t.Draw(c, Rect{r.X + 10, r.Y + 10, 160, 120}) }
func (v treeBox) Event(e Event) bool     { return v.t.Event(e) }

type areaBox struct{ t *TextArea }

func (v areaBox) Draw(c *Canvas, r Rect) { c.TextArea(v.t, Rect{r.X + 10, r.Y + 10, 280, 100}, false) }
func (v areaBox) Event(Event) bool       { return false }

// dragBar presses on a bar at x, y0 and drags to y1, returning the scroll
// position after the press and after the move.
func dragBar(s *Sim, x, y0, y1 int32, top func() int) (pressed, moved int) {
	s.send(Event{Kind: EventMouseDown, Button: 1, X: x, Y: y0, Clicks: 1})
	pressed = top()
	s.send(Event{Kind: EventMouseMove, X: x, Y: y1})
	moved = top()
	s.send(Event{Kind: EventMouseUp, Button: 1, X: x, Y: y1})
	return
}

func TestListScrollbarDrag(t *testing.T) {
	s, l, changed, _ := newListSim(200)
	pressed, moved := dragBar(s, 165, 120, 20, func() int { return l.top })
	if pressed == 0 || moved >= pressed || len(*changed) != 0 || l.Selected != -1 {
		t.Fatalf("pressed %d moved %d changes %v selected %d", pressed, moved, *changed, l.Selected)
	}
	s.send(Event{Kind: EventMouseMove, X: 165, Y: 130}) // button is up: no drag
	if l.top != moved {
		t.Fatalf("top moved after release: %d", l.top)
	}
}

func TestTreeScrollbarDrag(t *testing.T) {
	tr := &Tree{}
	for i := 0; i < 200; i++ {
		tr.Roots = append(tr.Roots, &TreeNode{Text: fmt.Sprintf("Node %d", i)})
	}
	s := NewSim(Config{Root: treeBox{tr}}, 300, 200)
	pressed, moved := dragBar(s, 165, 120, 20, func() int { return tr.top })
	if pressed == 0 || moved >= pressed || tr.Selected != nil {
		t.Fatalf("pressed %d moved %d selected %v", pressed, moved, tr.Selected)
	}
}

func TestTextAreaScrollbarAndWheel(t *testing.T) {
	ta := NewTextArea(strings.Repeat("line\n", 200))
	s := NewSim(Config{Root: areaBox{ta}}, 320, 200)
	s.Move(50, 50)
	s.send(Event{Kind: EventWheel, Wheel: -1})
	if ta.top != 3 {
		t.Fatalf("wheel: top %d", ta.top)
	}
	s.send(Event{Kind: EventWheel, Wheel: 5})
	if ta.top != 0 {
		t.Fatalf("wheel up: top %d", ta.top)
	}
	pressed, moved := dragBar(s, 285, 100, 20, func() int { return ta.top })
	if pressed == 0 || moved >= pressed || ta.row != 0 || ta.on {
		t.Fatalf("pressed %d moved %d caret %d,%d", pressed, moved, ta.row, ta.col)
	}
	s.Frame()
	if ta.top != moved { // the view stays where the bar left it, not on the caret
		t.Fatalf("snapped back to the caret: %d", ta.top)
	}
}

func TestTextAreaScrollsSideways(t *testing.T) {
	ta := NewTextArea(strings.Repeat("x", 300) + "\nshort")
	ta.ReadOnly = true
	s := NewSim(Config{Root: areaBox{ta}}, 320, 200)
	s.Move(50, 50)
	s.Frame()
	if ta.maxw != 300 || ta.left != 0 {
		t.Fatalf("maxw %d left %d", ta.maxw, ta.left)
	}
	s.send(Event{Kind: EventWheel, Wheel: -1}) // no Shift: vertical, nothing to scroll
	if ta.left != 0 {
		t.Fatalf("plain wheel moved sideways: %d", ta.left)
	}
	shiftHeld = true
	s.send(Event{Kind: EventWheel, Wheel: -1})
	shiftHeld = false
	if ta.left != 3 {
		t.Fatalf("shift wheel: left %d", ta.left)
	}
	s.Frame()
	y := ta.hbarY + 1
	s.send(Event{Kind: EventMouseDown, Button: 1, X: ta.hx + ta.hw - 2, Y: y, Clicks: 1})
	s.send(Event{Kind: EventMouseUp, Button: 1, X: ta.hx + ta.hw - 2, Y: y})
	if want := ta.maxw - ta.gcols; ta.left != want {
		t.Fatalf("bar end: left %d, want %d", ta.left, want)
	}
}

func TestTextAreaLineNumbersOptional(t *testing.T) {
	ta := NewTextArea("a\nb")
	s := NewSim(Config{Root: areaBox{ta}}, 320, 200)
	s.Frame()
	with := ta.gtx - ta.gx
	ta.NoLineNumbers = true
	s.Frame()
	if without := ta.gtx - ta.gx; without >= with {
		t.Fatalf("gutter %d with numbers, %d without", with, without)
	}
}
