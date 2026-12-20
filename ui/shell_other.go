//go:build !windows && !linux && !darwin

package ui

import "errors"

var errNoShell = errors.New("ui: not supported on this platform")

func osOpen(string) error                    { return errNoShell }
func osRunInTerminal(string, []string) error { return errNoShell }
func osFileDialog(uintptr, FileDialog, bool) (string, error) {
	return "", errNoShell
}
