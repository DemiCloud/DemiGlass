package ui

import (
	"os"
	"slices"
	"testing"
)

type twoLists struct{ a, b *List }

func (v twoLists) Draw(c *Canvas, r Rect) {
	v.a.Draw(c, Rect{r.X + 10, r.Y + 10, 180, r.H - 20})
	v.b.Draw(c, Rect{r.X + 210, r.Y + 10, 180, r.H - 20})
}
func (v twoLists) Event(e Event) bool { return v.a.Event(e) || v.b.Event(e) }

func TestListDragBetween(t *testing.T) {
	free := &List{Items: []string{"alice", "bob", "carol"}, Selected: -1}
	tier := &List{Selected: -1, Borderless: true}
	take := func(to *List) func(*List, int, int) {
		return func(from *List, i, at int) {
			s := from.Items[i]
			from.Items = slices.Delete(from.Items, i, i+1)
			to.Items = slices.Insert(to.Items, at, s)
		}
	}
	free.DragTo, tier.DragTo = []*List{tier}, []*List{free}
	free.OnReceive, tier.OnReceive = take(free), take(tier)
	s := NewSim(Config{Root: twoLists{free, tier}}, 400, 200)
	defer s.Close()
	s.Frame()

	row := func(name string) (int32, int32) {
		t.Helper()
		n, ok := s.FindNode(RoleListItem, name)
		if !ok {
			t.Fatalf("no row %q:\n%s", name, s.Tree())
		}
		return n.R.X + 40, n.R.Y + n.R.H/2
	}
	check := func(what string, a, b []string) {
		t.Helper()
		s.Frame()
		if !slices.Equal(free.Items, a) || !slices.Equal(tier.Items, b) {
			t.Fatalf("%s: %q and %q", what, free.Items, tier.Items)
		}
	}

	// Onto an empty list, though the source cannot be reordered.
	x, y := row("bob")
	s.Drag(x, y, 300, 100)
	check("onto empty", []string{"alice", "carol"}, []string{"bob"})
	if tier.Selected != 0 {
		t.Errorf("Selected %d on the target", tier.Selected)
	}

	// Ahead of a row already there.
	x, y = row("carol")
	bx, by := row("bob")
	s.Move(x, y)
	s.send(Event{Kind: EventMouseDown, X: x, Y: y, Button: 1, Clicks: 1})
	s.Move(bx, by)
	if !tier.receiving() || free.over != tier || free.overAt != 0 {
		t.Fatalf("no insert position: over %v at %d", free.over == tier, free.overAt)
	}
	if _, ok := s.FindNode(RoleListItem, "carol"); ok {
		t.Error("the lifted row is still in its list")
	}
	if path := os.Getenv("SHOT"); path != "" {
		if err := s.PNG(path); err != nil {
			t.Fatal(err)
		}
	}
	s.send(Event{Kind: EventMouseUp, X: bx, Y: by, Button: 1})
	check("ahead of bob", []string{"alice"}, []string{"carol", "bob"})

	// And back again, past the end.
	x, y = row("carol")
	s.Drag(x, y, 100, 180)
	check("back", []string{"alice", "carol"}, []string{"bob"})

	// Dropped on neither list, or within a list without OnMove: nothing moves.
	x, y = row("alice")
	s.Drag(x, y, 200, 100)
	check("between the lists", []string{"alice", "carol"}, []string{"bob"})
	x, y = row("alice")
	s.Drag(x, y, x, y+80)
	check("within the list", []string{"alice", "carol"}, []string{"bob"})
	if tier.receiving() || tier.incoming != nil {
		t.Error("the other list still shows a gap")
	}
}
