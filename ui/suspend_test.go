package ui

import "testing"

// suspender is a driver that counts suspend requests.
type suspender struct {
	driver
	n int
}

func (*suspender) setIME(bool, Rect) {}

func (s *suspender) suspend() { s.n++ }

func TestCtrlZSuspendsUnlessTyping(t *testing.T) {
	s, v := newFocusSim()
	d := &suspender{}
	s.App().win.drv = d
	s.Key(scZ, "ctrl")
	if d.n != 1 {
		t.Fatal("Ctrl+Z with no text focus should suspend:", d.n)
	}
	s.App().Focus(v.f)
	s.Key(scZ, "ctrl")
	if d.n != 1 {
		t.Fatal("Ctrl+Z in a field is undo, not suspend:", d.n)
	}
	s.App().Focus(nil)
	s.Key(scZ, "ctrl", "shift")
	if d.n != 1 {
		t.Fatal("Ctrl+Shift+Z is redo:", d.n)
	}
}
