//go:build !windows

package ui

// systemDark reports whether the OS prefers a dark theme; ok is false where
// it can't tell (every platform but Windows, for now).
func systemDark() (dark, ok bool) { return false, false }
