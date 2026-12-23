//go:build !linux && !windows

package gamepad

// startBackend has nothing to do on this OS: the Manager stays empty.
func startBackend(m *Manager) func() { return nil }
