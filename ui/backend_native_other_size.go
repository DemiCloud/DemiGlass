//go:build !windows && !linux && !darwin

package ui

func osDisplaySize() (int32, int32, bool) { return 0, 0, false }
