//go:build tui

package ui

import "os"

// detectTermCaps probes the terminal before the screen takes it over, then
// applies the environment.
func detectTermCaps() termCaps {
	var c termCaps
	if canProbe(os.Getenv) {
		c = probeTerminal()
	}
	return capsFromEnv(c, os.Getenv)
}
