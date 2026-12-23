package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Settings is the look-and-accessibility section every DemiGlass app reads
// from the [gui] table of its own config. DemiGlass reads no TOML itself:
// the app decodes its [gui] table into this struct with its own parser.
// Zero values keep the app's defaults.
type Settings struct {
	Theme    string            `toml:"theme"`     // "dark", "light", "high-contrast" or "system"
	Colors   map[string]string `toml:"colors"`    // [gui.colors]: theme colour key to "#rrggbb" or "#rrggbbaa"
	Scale    float64           `toml:"scale"`     // extra UI scale on top of the display's; 0 is 1
	Font     string            `toml:"font"`      // path of a TTF/OTF file for regular text; empty is the built-in
	FontBold string            `toml:"font_bold"` // path of the bold face; empty uses Font for bold too
	Rounded  *bool             `toml:"rounded"`   // false squares every corner; nil or true keeps them rounded
}

// themeColors maps a [gui.colors] key to its Theme field.
func themeColors(t *Theme) map[string]*RGBA {
	return map[string]*RGBA{
		"background":    &t.Background,
		"bar":           &t.Bar,
		"menu_bar":      &t.MenuBar,
		"popup":         &t.Popup,
		"surface":       &t.Surface,
		"surface_hover": &t.SurfaceHover,
		"highlight":     &t.Highlight,
		"field":         &t.Field,
		"button":        &t.Button,
		"button_on":     &t.ButtonOn,
		"button_accent": &t.ButtonAccent,
		"button_danger": &t.ButtonDanger,
		"accent":        &t.Accent,
		"selection":     &t.Selection,
		"text":          &t.Text,
		"muted":         &t.Muted,
		"faint":         &t.Faint,
		"line":          &t.Line,
		"control_line":  &t.ControlLine,
		"placeholder":   &t.Placeholder,
		"error":         &t.Error,
		"disabled":      &t.Disabled,
		"shadow":        &t.Shadow,
		"backdrop":      &t.Backdrop,
		"on_accent":     &t.OnAccent,
		"stripe":        &t.Stripe,
		"syn_keyword":   &t.SynKeyword,
		"syn_type":      &t.SynType,
		"syn_string":    &t.SynString,
		"syn_number":    &t.SynNumber,
		"scroll_track":  &t.ScrollTrack,
		"scroll_thumb":  &t.ScrollThumb,
	}
}

// ColorKeys lists the keys [gui.colors] accepts, sorted.
func ColorKeys() []string {
	var t Theme
	m := themeColors(&t)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// ParseColor reads "#rgb", "#rrggbb" or "#rrggbbaa" (the # is optional).
func ParseColor(s string) (RGBA, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 && len(h) != 8 {
		return RGBA{}, fmt.Errorf("colour %q: want #rrggbb or #rrggbbaa", s)
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return RGBA{}, fmt.Errorf("colour %q: not hex", s)
	}
	if len(h) == 6 {
		return RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}, nil
	}
	return RGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
}

// Resolve resolves the settings over base, the app's own default theme: the
// named theme replaces it, then the colour overrides apply. Unknown themes,
// keys and bad colours are returned as warnings and skipped; the result is
// always usable.
func (s Settings) Resolve(base Theme) (Theme, []error) {
	var warn []error
	t := base
	switch strings.ToLower(s.Theme) {
	case "":
	case "dark":
		t = DarkTheme()
	case "light":
		t = LightTheme()
	case "high-contrast":
		t = HighContrastTheme()
	case "system": // as the OS is set to now; App.FollowSystem keeps following it
		if d, ok := systemDark(); ok && !d {
			t = LightTheme()
		} else {
			t = DarkTheme()
		}
	default:
		warn = append(warn, fmt.Errorf("gui.theme %q: want dark, light, high-contrast or system", s.Theme))
	}
	fields := themeColors(&t)
	keys := make([]string, 0, len(s.Colors))
	for k := range s.Colors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		p, ok := fields[strings.ToLower(k)]
		if !ok {
			warn = append(warn, fmt.Errorf("gui.colors.%s: unknown colour", k))
			continue
		}
		c, err := ParseColor(s.Colors[k])
		if err != nil {
			warn = append(warn, fmt.Errorf("gui.colors.%s: %w", k, err))
			continue
		}
		*p = c
	}
	return t, warn
}

// settingsTheme is the explicit theme Settings names, nil when it leaves the
// choice to the OS (empty or "system", or a bad name).
func settingsTheme(s Settings) (*Theme, []error) {
	switch strings.ToLower(s.Theme) {
	case "dark", "light", "high-contrast":
		t, w := s.Resolve(DefaultTheme())
		return &t, w
	case "", "system":
		_, w := Settings{Colors: s.Colors}.Resolve(DefaultTheme())
		return nil, w
	}
	_, w := s.Resolve(DefaultTheme())
	return nil, w
}
