package ui

import "testing"

func TestCloseRequest(t *testing.T) {
	allow, closed := false, 0
	s := NewSim(Config{Root: nullView{}, OnClose: func() { closed++ },
		OnCloseRequest: func() bool { return allow }}, 200, 100)
	if s.RequestClose() || s.Closed() || closed != 0 {
		t.Fatal("a refused request closed the window")
	}
	s.App().Quit() // the app confirmed in its own dialog: no second question
	s.Frame()
	if !s.Closed() || closed != 1 {
		t.Fatalf("Quit after a refusal: closed=%v, OnClose ran %d times", s.Closed(), closed)
	}

	allow, closed = true, 0
	s = NewSim(Config{Root: nullView{}, OnClose: func() { closed++ },
		OnCloseRequest: func() bool { return allow }}, 200, 100)
	if !s.RequestClose() || closed != 1 {
		t.Fatal("an allowed request did not close")
	}

	closed = 0
	s = NewSim(Config{Root: nullView{}, OnClose: func() { closed++ }}, 200, 100)
	if !s.RequestClose() || closed != 1 {
		t.Fatal("no hook: the request must close as before")
	}
}
