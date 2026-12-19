//go:build linux

package ui

import (
	"errors"
	"fmt"
	"os"
)

// osBackend picks the Linux window system. DEMIGLASS_BACKEND=x11 or wayland
// forces one; otherwise Wayland is used when a compositor answers on
// WAYLAND_DISPLAY, and X11 when it does not or cannot be opened.
func osBackend() backend {
	switch os.Getenv("DEMIGLASS_BACKEND") {
	case "x11":
		return newSoftBackend(&x11Backend{})
	case "wayland":
		return newSoftBackend(&waylandBackend{})
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		return newTUIBackend() // no window system: the terminal
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" && wlProbe() {
		return newSoftBackend(&linuxDriver{driver: &waylandBackend{}})
	}
	return newSoftBackend(&x11Backend{})
}

// linuxDriver is the Wayland driver that falls back to X11 if opening the
// Wayland window fails. Once open has returned it is just the driver chosen.
type linuxDriver struct {
	driver
}

func (d *linuxDriver) open(o windowOpts) error {
	werr := d.driver.open(o)
	if werr == nil {
		return nil
	}
	d.driver.close()
	x := &x11Backend{}
	if xerr := x.open(o); xerr != nil {
		return errors.Join(fmt.Errorf("wayland: %w", werr), fmt.Errorf("x11: %w", xerr))
	}
	d.driver = x
	return nil
}
