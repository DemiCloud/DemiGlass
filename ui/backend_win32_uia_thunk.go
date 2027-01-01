//go:build windows && (amd64 || arm64)

package ui

import "syscall"

// COM passes doubles in floating point registers, which a Go callback cannot
// read. Each thunk copies their bits into the integer registers the callback
// does read and jumps to it. Only one callback fits a thunk.

var (
	uiaPointTarget    uintptr //nolint:unused // read by its thunk, in assembly
	uiaValueTarget    uintptr //nolint:unused // read by its thunk, in assembly
	uiaPointThunkAddr uintptr // set by the assembly
	uiaValueThunkAddr uintptr
)

// uiaPointMethod is fn as a COM method (this, double x, double y, ret).
func uiaPointMethod(fn func(this, x, y, ret uintptr) uintptr) uintptr {
	uiaPointTarget = syscall.NewCallback(fn)
	return uiaPointThunkAddr
}

// uiaValueMethod is fn as a COM method (this, double v).
func uiaValueMethod(fn func(this, v uintptr) uintptr) uintptr {
	uiaValueTarget = syscall.NewCallback(fn)
	return uiaValueThunkAddr
}
