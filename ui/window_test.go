package ui

import "testing"

func TestGroupShutdownAndLock(t *testing.T) {
	root := New(Config{})
	root.grp = &group{apps: map[*App]struct{}{}, root: root}
	g := root.grp
	kid := New(Config{})
	kid.grp = g
	if g.add(root) != nil || g.add(kid) != nil {
		t.Fatal("add")
	}
	if len(g.list()) != 2 {
		t.Fatal("list")
	}
	done := make(chan struct{})
	go func() { // the child's loop ends once it is told to quit
		for !func() (q bool) { kid.with(func() { kid.drain(); q = kid.quit }); return }() {
		}
		g.remove(kid)
		g.wg.Done()
		close(done)
	}()
	g.shutdown()
	<-done
	if g.add(New(Config{})) == nil {
		t.Fatal("add after shutdown")
	}
	// modifier state follows the window across lock hand-offs
	root.with(func() { shiftHeld = true })
	kid.with(func() {
		if shiftHeld {
			t.Fatal("shift leaked")
		}
	})
	root.with(func() {
		if !shiftHeld {
			t.Fatal("shift lost")
		}
	})
}
