package ui

import (
	"fmt"
	"testing"
)

type listView struct{ l *List }

func (v listView) Draw(c *Canvas, r Rect) { v.l.Draw(c, Rect{r.X + 10, r.Y + 10, 160, 120}) }
func (v listView) Event(e Event) bool     { return v.l.Event(e) }

func newListSim(n int) (*Sim, *List, *[]int, *[]int) {
	var changed, activated []int
	l := &List{Selected: -1,
		OnChange:   func(i int) { changed = append(changed, i) },
		OnActivate: func(i int) { activated = append(activated, i) }}
	for i := 0; i < n; i++ {
		l.Items = append(l.Items, fmt.Sprintf("Item %d", i))
	}
	return NewSim(Config{Root: listView{l}}, 300, 200), l, &changed, &activated
}

func TestListClickAndActivate(t *testing.T) {
	s, l, changed, activated := newListSim(3)
	s.ClickText("Item 1")
	if l.Selected != 1 || len(*changed) != 1 || (*changed)[0] != 1 {
		t.Fatalf("selected %d changes %v", l.Selected, *changed)
	}
	x, y, _ := s.centre("Item 2")
	s.Move(x, y)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 2})
	if l.Selected != 2 || len(*activated) != 1 || (*activated)[0] != 2 {
		t.Fatalf("selected %d activated %v", l.Selected, *activated)
	}
	s.Click(100, 10+120-4) // below the last row
	if l.Selected != 2 {
		t.Fatalf("click on empty space changed the choice: %d", l.Selected)
	}
}

func TestListKeysScroll(t *testing.T) {
	s, l, _, activated := newListSim(50)
	s.Key(scDown)
	if l.Selected != -1 {
		t.Fatal("keys work before the list has focus")
	}
	s.Key(scTab)
	s.Key(scDown)
	s.Key(scDown)
	if l.Selected != 1 {
		t.Fatalf("down twice from nothing: %d", l.Selected)
	}
	s.Key(scEnd)
	if l.Selected != 49 || l.top+l.pageRows() != 50 {
		t.Fatalf("end: selected %d top %d", l.Selected, l.top)
	}
	s.Key(scHome)
	if l.Selected != 0 || l.top != 0 {
		t.Fatalf("home: selected %d top %d", l.Selected, l.top)
	}
	s.Key(scPageDown)
	if l.Selected != l.pageRows() || l.Selected < l.top || l.Selected >= l.top+l.pageRows() {
		t.Fatalf("pgdn: selected %d top %d", l.Selected, l.top)
	}
	s.Key(scPageUp)
	if l.Selected != 0 {
		t.Fatalf("pgup: %d", l.Selected)
	}
	s.Key(scReturn)
	if len(*activated) != 1 || (*activated)[0] != 0 {
		t.Fatalf("enter: %v", *activated)
	}
	s.Key(scEscape)
	s.Key(scDown)
	if l.Selected != 0 {
		t.Fatal("key after Esc moved it")
	}
}

func TestListWheel(t *testing.T) {
	s, l, _, _ := newListSim(50)
	s.Move(50, 50) // the wheel goes to where the pointer is
	s.send(Event{Kind: EventWheel, X: 50, Y: 50, Wheel: -2})
	if l.top != 6 {
		t.Fatalf("wheel down: top %d", l.top)
	}
	s.send(Event{Kind: EventWheel, X: 50, Y: 50, Wheel: 10})
	if l.top != 0 {
		t.Fatalf("wheel up: top %d", l.top)
	}
	s.Move(250, 190)
	s.send(Event{Kind: EventWheel, X: 250, Y: 190, Wheel: -2})
	if l.top != 0 {
		t.Fatalf("wheel outside scrolled: top %d", l.top)
	}
}

func TestListEmpty(t *testing.T) {
	s, l, changed, activated := newListSim(0)
	s.Click(50, 50)
	s.Key(scTab)
	for _, k := range []int32{scDown, scUp, scPageDown, scPageUp, scHome, scEnd, scReturn} {
		s.Key(k)
	}
	s.send(Event{Kind: EventWheel, X: 50, Y: 50, Wheel: -3})
	if l.Selected != -1 || len(*changed) != 0 || len(*activated) != 0 {
		t.Fatalf("empty list reacted: %d %v %v", l.Selected, *changed, *activated)
	}
	l.Items = []string{"A"} // Selected beyond a shrunk list is pulled back in
	l.Selected = 7
	s.Frame()
	if l.Selected != 0 {
		t.Fatalf("selected %d", l.Selected)
	}
}
