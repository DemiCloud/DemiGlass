//go:build !windows && !linux && !darwin

package ui

// osBackend is nil: this platform has no backend of its own yet.
func osBackend() backend { return nil }
