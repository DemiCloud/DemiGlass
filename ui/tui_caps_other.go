//go:build tui && !unix

package ui

// probeTerminal does not query the terminal here: Windows needs VT input
// enabled first, so only the environment is consulted.
func probeTerminal() termCaps { return termCaps{} }
