package ui

import (
	"strconv"

	"golang.org/x/sys/windows/registry"
)

// systemDark reports whether the user's apps theme is dark; ok is false when
// Windows does not say.
func systemDark() (dark, ok bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false, false
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false, false
	}
	return v == 0, true
}

// systemHighContrast reports whether a Windows high-contrast theme is on
// (HCF_HIGHCONTRASTON in the HighContrast flags).
func systemHighContrast() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Accessibility\HighContrast`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetStringValue("Flags")
	if err != nil {
		return false
	}
	n, err := strconv.Atoi(v)
	return err == nil && n&1 != 0
}

// systemTextScale is the Windows "Text size" factor (100 to 225 percent),
// as a multiplier; 1 when unset.
func systemTextScale() float64 {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Accessibility`, registry.QUERY_VALUE)
	if err != nil {
		return 1
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetIntegerValue("TextScaleFactor")
	if err != nil || v < 100 || v > 400 {
		return 1
	}
	return float64(v) / 100
}

// watchSystem is a no-op: the window procedure posts settings changes.
func watchSystem(f func()) {}
