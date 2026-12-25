package ui

import "testing"

func TestOffThreadPanics(t *testing.T) {
	s := NewSim(Config{}, 100, 100)
	a := s.App()
	a.Toast("on the UI goroutine") // the Sim's goroutine is the UI goroutine
	got := make(chan any)
	go func() {
		defer func() { got <- recover() }()
		a.Toast("off")
	}()
	if <-got == nil {
		t.Fatal("Toast from another goroutine did not panic")
	}
	a.Post(func() { a.Toast("via Post") })
	s.Frame()
}

func TestOffThreadWindowState(t *testing.T) {
	a := NewSim(Config{}, 100, 100).App()
	a.Maximized() // the Sim's goroutine is the UI goroutine
	got := make(chan any)
	go func() {
		defer func() { got <- recover() }()
		a.Maximized()
	}()
	if <-got == nil {
		t.Fatal("Maximized from another goroutine did not panic")
	}
}
