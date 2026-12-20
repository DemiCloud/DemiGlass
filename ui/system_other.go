//go:build !windows && !linux && !darwin

package ui

// systemDark reports whether the OS prefers a dark theme; ok is false where
// it can't tell (every platform but Windows, Linux and macOS, for now).
func systemDark() (dark, ok bool) { return false, false }

// systemTextScale is the OS text size as a multiplier; 1 where there is none.
func systemTextScale() float64 { return 1 }

// systemHighContrast reports whether the OS is in a high-contrast mode.
func systemHighContrast() bool { return false }

// watchSystem calls f whenever the OS appearance changes; nothing here
// reports changes.
func watchSystem(f func()) {}
