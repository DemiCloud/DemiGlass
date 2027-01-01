//go:build windows && !amd64 && !arm64

package ui

import "syscall"

// Without a thunk for their doubles, these two methods answer nothing.

func uiaPointMethod(func(this, x, y, ret uintptr) uintptr) uintptr {
	return syscall.NewCallback(func(this, x1, x2, y1, y2, ret uintptr) uintptr {
		comPut(ret, 0)
		return hrOK
	})
}

func uiaValueMethod(func(this, v uintptr) uintptr) uintptr {
	return syscall.NewCallback(func(this, v1, v2 uintptr) uintptr { return hrNotSupported })
}
