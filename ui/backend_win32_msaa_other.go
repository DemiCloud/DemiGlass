//go:build windows && !amd64

package ui

// The MSAA provider passes VARIANTs by reference, which only amd64 does;
// elsewhere UI Automation alone serves screen readers.

type msaaObj struct{}

func (p *uiaProvider) clientObject(wp uintptr) uintptr { return 0 }
