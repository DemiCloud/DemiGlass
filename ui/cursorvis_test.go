package ui

import (
	"fmt"
	"testing"
)

func TestSetCursorVisible(t *testing.T) {
	f := &fakeWin{}
	m, _, _ := newTestWin(f)
	m.setCursorVisible(false)
	if !m.hideCursor {
		t.Error("hidden state not kept")
	}
	m.setCursorVisible(true)
	if got := fmt.Sprint(f.log); got != "[visible:false visible:true]" || m.hideCursor {
		t.Errorf("log %v hide %v", f.log, m.hideCursor)
	}
	s := NewSim(Config{}, 100, 100) // no window: only the state is kept
	s.App().SetCursorVisible(false)
	if !s.App().win.hideCursor {
		t.Error("App state not kept")
	}
}

func TestKeyConstantsHID(t *testing.T) {
	for _, c := range []struct{ got, want int }{
		{KeyReturn, 40}, {KeyF13, 104}, {KeyF24, 115}, {KeyKP1, 89}, {KeyKP0, 98}, {KeyNumLock, 83},
		{KeyPrintScreen, 70}, {KeyPause, 72}, {KeyMenu, 101}, {KeyLeftCtrl, 224}, {KeyRightGUI, 231},
		{KeyCapsLock, 57}, {KeyUp, 82}, {KeyKPPeriod, 99}, {KeyF12, 69}, {KeyF1, 58},
	} {
		if c.got != c.want {
			t.Errorf("got %d, want %d", c.got, c.want)
		}
	}
}
