//go:build !tui

package ui

import (
	"fmt"
	"os"
)

// The terminal backend is opt-in: build with -tags tui to include it (and
// the tcell dependency). Without the tag a request for it is reported and the
// platform backend is used.

func newTUIBackend() backend { return nil }

func tuiRequested() bool {
	if os.Getenv("DEMIGLASS_BACKEND") == "tui" {
		fmt.Fprintln(os.Stderr, "demiglass: terminal backend not built in; rebuild with -tags tui")
	}
	return false
}
