package ui

import (
	"os"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

func TestParseColor(t *testing.T) {
	for in, want := range map[string]RGBA{
		"#1e90ff":   {0x1e, 0x90, 0xff, 255},
		"1e90ff":    {0x1e, 0x90, 0xff, 255},
		"#fa0":      {0xff, 0xaa, 0x00, 255},
		"#11223344": {0x11, 0x22, 0x33, 0x44},
	} {
		if got, err := ParseColor(in); err != nil || got != want {
			t.Errorf("ParseColor(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "#12", "#gggggg", "#1234567"} {
		if _, err := ParseColor(in); err == nil {
			t.Errorf("ParseColor(%q): want error", in)
		}
	}
}

func TestSettingsTheme(t *testing.T) {
	s := Settings{Theme: "light", Colors: map[string]string{"accent": "#ff0000", "nope": "#000", "text": "zz"}}
	th, warn := s.Resolve(DarkTheme())
	if th.Background != LightTheme().Background {
		t.Error("theme light not applied")
	}
	if th.Accent != (RGBA{255, 0, 0, 255}) {
		t.Errorf("accent override not applied: %v", th.Accent)
	}
	if th.Text != LightTheme().Text {
		t.Error("a bad colour must keep the theme's value")
	}
	if len(warn) != 2 {
		t.Errorf("want 2 warnings, got %v", warn)
	}
	if th, warn := (Settings{}).Resolve(LightTheme()); th != LightTheme() || len(warn) != 0 {
		t.Error("empty settings must keep the base theme")
	}
	if _, warn := (Settings{Theme: "neon"}).Resolve(DarkTheme()); len(warn) != 1 {
		t.Error("unknown theme must warn")
	}
}

func TestColorKeysCoverTheme(t *testing.T) {
	if n := len(ColorKeys()); n != 32 {
		t.Errorf("ColorKeys has %d entries; update it when Theme gains a colour", n)
	}
}

func TestConfigSettings(t *testing.T) {
	a := New(Config{Settings: &Settings{Theme: "light", Scale: 1.5, Colors: map[string]string{"accent": "#112233"}}})
	if a.Following() || a.Dark() || a.theme.Accent != (RGBA{0x11, 0x22, 0x33, 255}) || a.cfg.Scale != 1.5 {
		t.Fatalf("light settings not applied: %+v", a.cfg)
	}
	a = New(Config{Settings: &Settings{Colors: map[string]string{"accent": "#112233"}}})
	if !a.Following() || a.theme.Accent != (RGBA{0x11, 0x22, 0x33, 255}) {
		t.Fatal("empty theme should follow the system with colours applied")
	}
	if a = New(Config{Settings: &Settings{Theme: "dark"}, Theme: &Theme{}}); a.Following() {
		t.Fatal("explicit Config.Theme wins")
	}
}

func TestSettingsRounded(t *testing.T) {
	off := false
	for _, c := range []struct {
		r    *bool
		want bool
	}{{nil, false}, {&off, true}} {
		s := NewSim(Config{Root: &tabsOnly{&Tabs{}}, Settings: &Settings{Rounded: c.r}}, 100, 100)
		if s.App().rd.square != c.want {
			t.Errorf("Rounded %v: square %v, want %v", c.r, s.App().rd.square, c.want)
		}
	}
}

func TestSettingsFont(t *testing.T) {
	p := t.TempDir() + "/f.ttf"
	if err := os.WriteFile(p, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	a := NewSim(Config{Root: &tabsOnly{&Tabs{}}, Settings: &Settings{Font: p}}, 100, 100).App()
	if a.rd.fontRegular == nil || a.rd.fontBold != nil {
		t.Fatalf("regular %v bold %v", a.rd.fontRegular != nil, a.rd.fontBold != nil)
	}
	a.face(13, true) // bold falls back to the regular file
	b := NewSim(Config{Root: &tabsOnly{&Tabs{}}, Settings: &Settings{Font: p + ".missing"}}, 100, 100).App()
	if b.rd.fontRegular != nil {
		t.Fatal("a missing file should leave the built-in")
	}
}

func TestSettingsHighContrast(t *testing.T) {
	got, warn := Settings{Theme: "High-Contrast"}.Resolve(DarkTheme())
	if len(warn) != 0 || got != HighContrastTheme() {
		t.Fatalf("theme %v, warnings %v", got == HighContrastTheme(), warn)
	}
}
