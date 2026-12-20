//go:build !windows && !linux

package ui

// systemDark reports whether the OS prefers a dark theme; ok is false where
// it can't tell (every platform but Windows and Linux, for now).
func systemDark() (dark, ok bool) { return false, false }

// systemHighContrast reports whether the OS is in a high-contrast mode.
func systemHighContrast() bool { return false }

// watchSystem calls f whenever the OS appearance changes; nothing here
// reports changes.
func watchSystem(f func()) {}
