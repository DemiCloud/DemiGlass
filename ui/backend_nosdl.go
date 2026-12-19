//go:build nosdl && (windows || linux)

package ui

// newBackend is the platform's own backend: with -tags nosdl, SDL is not
// linked, so the binary loads no SDL library and, on Linux, needs no libc.
// Config.SDL and DEMIGLASS_BACKEND are ignored.
func newBackend(string) backend { return osBackend() }
