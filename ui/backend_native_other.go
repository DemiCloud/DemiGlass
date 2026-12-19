//go:build !windows && !linux

package ui

// osBackendName is empty: this platform has no backend of its own yet.
const osBackendName = ""

// osBackend is nil: this platform has no backend of its own yet.
func osBackend() backend { return nil }
