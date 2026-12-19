package ui

import "testing"

func TestKeyConstants(t *testing.T) {
	// A few HID usage ids, and the exported names equal the ones used inside.
	for _, c := range []struct{ got, want int }{
		{KeyA, 4}, {KeyZ, 29}, {Key1, 30}, {Key0, 39}, {KeyF1, 58}, {KeyF12, 69},
		{KeyF4, scF4}, {KeySpace, 44}, {KeyKPEnter, 88}, {KeyInsert, 73},
	} {
		if c.got != c.want {
			t.Errorf("got %d, want %d", c.got, c.want)
		}
	}
}

func TestAppFocus(t *testing.T) {
	s, v := newFocusSim()
	s.App().Focus(v.f)
	s.Frame()
	s.Type("hi")
	if v.f.Text != "hi" {
		t.Fatalf("typed %q", v.f.Text)
	}
	s.App().Focus(nil)
	if s.App().focus != nil {
		t.Fatal("still focused")
	}
}

func TestTabsMoveAndPages(t *testing.T) {
	a, b, c := &focusView{f: &Field{}}, &focusView{f: &Field{}}, &focusView{f: &Field{}}
	tb := &Tabs{Titles: []string{"A", "B", "C"}, Pages: []View{a, b, c}, Selected: 1}
	s := NewSim(Config{Root: tabsView{tb}}, 400, 300)
	if !s.Has("Go") { // page B drew its button
		t.Fatal("selected page not drawn")
	}
	s.ClickText("Go")
	if b.pressed != 1 || a.pressed+c.pressed != 0 {
		t.Fatalf("pressed %d %d %d", a.pressed, b.pressed, c.pressed)
	}
	var moves [][2]int
	tb.OnMove = func(f, to int) { moves = append(moves, [2]int{f, to}) }
	tb.Move(1, 0) // the selected tab moves with its page
	if tb.Titles[0] != "B" || tb.Selected != 0 || tb.Pages[0] != View(b) || len(moves) != 1 {
		t.Fatalf("%v %d %v", tb.Titles, tb.Selected, moves)
	}
	tb.Move(0, 2) // another tab moves past it: Selected follows the same page
	if tb.Titles[2] != "B" || tb.Selected != 2 || tb.Pages[2] != View(b) {
		t.Fatalf("%v %d", tb.Titles, tb.Selected)
	}
	tb.Selected = 0 // page A, now first
	tb.Move(2, 0)
	if tb.Selected != 1 || tb.Pages[1] != View(a) {
		t.Fatalf("%v %d", tb.Titles, tb.Selected)
	}
	tb.Move(5, 0)
	tb.Move(1, 1)
	if len(moves) != 3 {
		t.Fatalf("bad moves ran OnMove: %v", moves)
	}
}
