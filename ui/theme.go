package ui

// Theme is the colours and metrics the widgets draw with. Fields are named
// by purpose, not by app.
type Theme struct {
	Background               RGBA // window body
	Bar                      RGBA // title bar, toolbar and status bar
	MenuBar                  RGBA
	Popup                    RGBA // menus and dropdowns
	Surface                  RGBA // cards and panels
	SurfaceHover             RGBA
	Stripe                   RGBA // every other table row; zero alpha falls back to Surface
	Highlight                RGBA // hovered or selected row, hovered button
	Field                    RGBA // text field background
	Button, ButtonOn         RGBA
	ButtonAccent             RGBA // primary button
	ButtonDanger             RGBA // destructive button
	Accent                   RGBA
	Selection                RGBA // selected text's background; usually translucent
	Text, Muted, Faint, Line RGBA
	Error                    RGBA
	Disabled                 RGBA // a disabled control's border
	Shadow                   RGBA // one layer of a popup's soft shadow (three are stacked); zero alpha is black at 8%
	ControlLine              RGBA // the outline of a field, box or list; zero alpha is Line. Aim for 3:1 against what it borders
	Placeholder              RGBA // hint text in an empty field; zero alpha is Muted
	OnAccent                 RGBA // text and glyphs on the accent or danger fill; zero alpha is white
	Backdrop                 RGBA // dims what a modal covers; zero alpha is black at 55%
	SynKeyword, SynType      RGBA // code block colours; zero alpha derives one from the background's lightness
	SynString, SynNumber     RGBA
	ScrollTrack, ScrollThumb RGBA
	Metrics                  Metrics // sizes; zero fields take the backend defaults
	HighContrast             bool    // set by HighContrastTheme
}

// DefaultTheme is the dark palette with one accent.
func DefaultTheme() Theme { return DarkTheme() }

// DarkTheme is the dark palette with one accent.
func DarkTheme() Theme {
	return Theme{
		Background:   RGBA{30, 30, 32, 255},
		Bar:          RGBA{22, 22, 24, 255},
		MenuBar:      RGBA{17, 17, 19, 255},
		Popup:        RGBA{38, 38, 42, 255},
		Surface:      RGBA{44, 44, 47, 255},
		Stripe:       RGBA{44, 44, 47, 255},
		SurfaceHover: RGBA{52, 52, 56, 255},
		Highlight:    RGBA{58, 60, 66, 255},
		Field:        RGBA{40, 40, 43, 255},
		Button:       RGBA{48, 48, 52, 255},
		ButtonOn:     RGBA{70, 72, 80, 255},
		ButtonAccent: RGBA{44, 98, 170, 255},
		ButtonDanger: RGBA{176, 52, 52, 255},
		Accent:       RGBA{90, 160, 250, 255},
		Selection:    RGBA{90, 160, 250, 90},
		Text:         RGBA{240, 240, 242, 255},
		Muted:        RGBA{160, 160, 168, 255},
		Faint:        RGBA{110, 110, 118, 255},
		Line:         RGBA{70, 70, 76, 255},
		ControlLine:  RGBA{114, 114, 122, 255},
		Error:        RGBA{240, 110, 100, 255},
		Disabled:     RGBA{55, 55, 60, 255},
		ScrollTrack:  RGBA{255, 255, 255, 18},
		ScrollThumb:  RGBA{255, 255, 255, 90},
		Shadow:       RGBA{0, 0, 0, 24},
		Backdrop:     RGBA{0, 0, 0, 140},
	}
}

// HighContrastTheme is black and white with yellow and cyan accents, for
// users who need maximum contrast. FollowSystem uses it whenever the OS is in
// a high-contrast mode.
func HighContrastTheme() Theme {
	black, white := RGBA{0, 0, 0, 255}, RGBA{255, 255, 255, 255}
	yellow, cyan := RGBA{255, 255, 0, 255}, RGBA{0, 255, 255, 255}
	blue := RGBA{0, 0, 160, 255}
	return Theme{
		Background: black, Bar: black, MenuBar: black, Popup: black,
		Surface: black, Stripe: RGBA{24, 24, 24, 255}, SurfaceHover: RGBA{48, 48, 48, 255},
		Highlight: blue, Field: black,
		Button: black, ButtonOn: blue,
		ButtonAccent: blue, ButtonDanger: RGBA{160, 0, 0, 255},
		Accent: yellow, Selection: RGBA{0, 255, 255, 110},
		Text: white, Muted: white, Faint: cyan, Line: white,
		Error: RGBA{255, 96, 96, 255}, Disabled: RGBA{40, 40, 40, 255},
		ScrollTrack: RGBA{255, 255, 255, 40}, ScrollThumb: white,
		Shadow: RGBA{0, 0, 0, 0}, Backdrop: RGBA{0, 0, 0, 200},
		HighContrast: true,
	}
}

// LightTheme is the light palette with one accent.
func LightTheme() Theme {
	return Theme{
		Background:   RGBA{246, 246, 248, 255},
		Bar:          RGBA{233, 233, 237, 255},
		MenuBar:      RGBA{225, 225, 230, 255},
		Popup:        RGBA{252, 252, 253, 255},
		Surface:      RGBA{255, 255, 255, 255},
		Stripe:       RGBA{243, 243, 247, 255},
		SurfaceHover: RGBA{240, 240, 244, 255},
		Highlight:    RGBA{222, 226, 236, 255},
		Field:        RGBA{255, 255, 255, 255},
		Button:       RGBA{236, 236, 241, 255},
		ButtonOn:     RGBA{214, 218, 230, 255},
		ButtonAccent: RGBA{40, 110, 210, 255},
		ButtonDanger: RGBA{196, 48, 48, 255},
		Accent:       RGBA{30, 100, 200, 255},
		Selection:    RGBA{30, 100, 200, 70},
		Text:         RGBA{28, 28, 32, 255},
		Muted:        RGBA{90, 90, 100, 255},
		Faint:        RGBA{125, 125, 136, 255},
		Line:         RGBA{192, 192, 202, 255},
		ControlLine:  RGBA{136, 136, 148, 255},
		Error:        RGBA{200, 50, 45, 255},
		Disabled:     RGBA{220, 220, 226, 255},
		ScrollTrack:  RGBA{0, 0, 0, 14},
		ScrollThumb:  RGBA{0, 0, 0, 80},
		Shadow:       RGBA{0, 0, 0, 12},
		Backdrop:     RGBA{0, 0, 0, 90},
	}
}

// themeState is the colours in use and whether they follow the OS.
type themeState struct {
	theme             Theme
	follow            bool    // FollowSystem is on
	textScale         float64 // the OS text size factor while following; 0 is 1
	watching          bool    // the OS appearance watch is registered
	sysDark, sysLight Theme
}

// controlLine is the outline colour of an input control: Theme.ControlLine,
// or Line when unset.
func (a *App) controlLine() RGBA {
	if a.theme.ControlLine.A == 0 {
		return a.theme.Line
	}
	return a.theme.ControlLine
}

// placeholder is the colour of hint text: Theme.Placeholder, or Muted.
func (a *App) placeholder() RGBA {
	if a.theme.Placeholder.A == 0 {
		return a.theme.Muted
	}
	return a.theme.Placeholder
}

// onAccent is the colour for text and glyphs drawn on the accent or danger
// fill: Theme.OnAccent, or white when unset.
func (a *App) onAccent() RGBA {
	if a.theme.OnAccent.A == 0 {
		return RGBA{255, 255, 255, 255}
	}
	return a.theme.OnAccent
}
