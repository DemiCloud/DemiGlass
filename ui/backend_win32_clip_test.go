//go:build windows

package ui

import "testing"

func TestWin32ClipboardSecretAndClear(t *testing.T) {
	b := &win32Backend{}
	avail := func(f uint16) bool { return call(user32.NewProc("IsClipboardFormatAvailable"), uintptr(f)) != 0 }

	b.setClipboardSecret("hunter2")
	if b.clipboard() != "hunter2" || !avail(cfNoHistory) || !avail(cfNoCloud) || !avail(cfNoMonitor) {
		t.Fatalf("secret copy: %q", b.clipboard())
	}
	b.setClipboard("plain")
	if b.clipboard() != "plain" || avail(cfNoHistory) {
		t.Fatalf("plain copy kept the secret marks: %q", b.clipboard())
	}
	b.setClipboard("")
	if b.clipboard() != "" || avail(uint16(cfUnicode)) {
		t.Fatalf("not cleared: %q", b.clipboard())
	}
}
