package ui

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// TestSystemTextScale sets the Windows text size and puts it back.
func TestSystemTextScale(t *testing.T) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Accessibility`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Skip(err)
	}
	defer func() { _ = k.Close() }()
	old, _, oerr := k.GetIntegerValue("TextScaleFactor")
	defer func() {
		if oerr != nil {
			_ = k.DeleteValue("TextScaleFactor")
		} else {
			_ = k.SetDWordValue("TextScaleFactor", uint32(old))
		}
	}()
	for _, c := range []struct {
		v    uint32
		want float64
	}{{150, 1.5}, {100, 1}, {225, 2.25}, {50, 1}} {
		_ = k.SetDWordValue("TextScaleFactor", c.v)
		if got := systemTextScale(); got != c.want {
			t.Errorf("TextScaleFactor %d: got %v, want %v", c.v, got, c.want)
		}
	}
	_ = k.DeleteValue("TextScaleFactor")
	if got := systemTextScale(); got != 1 {
		t.Errorf("unset: got %v, want 1", got)
	}
}
