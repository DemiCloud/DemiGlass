//go:build linux

package ui

import "testing"

func TestNotifyArgs(t *testing.T) {
	a, h, to := notifyArgs(Notification{})
	if len(a) != 0 || to != -1 || h["urgency"].Value().(byte) != 1 {
		t.Fatalf("plain: %v %v %d", a, h, to)
	}
	a, h, to = notifyArgs(Notification{Urgent: true, OnClick: func() {}})
	if len(a) != 2 || a[0] != "default" || to != 0 || h["urgency"].Value().(byte) != 2 {
		t.Fatalf("urgent: %v %v %d", a, h, to)
	}
}

func TestNotifyActionRunsOnce(t *testing.T) {
	n := 0
	notifyState.Lock()
	notifyState.click = map[uint32]func(){7: func() { n++ }}
	notifyState.post = func(f func()) { f() }
	notifyState.Unlock()
	notifyAction(7)
	notifyAction(7)
	notifyAction(8)
	if n != 1 {
		t.Fatalf("click ran %d times, want 1", n)
	}
}
