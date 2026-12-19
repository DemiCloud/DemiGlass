package ui

// Theme is the colours and metrics the widgets draw with.
type Theme struct {
	Background, Toolbar, MenuBar   RGBA
	Card, CardHover, CardSel       RGBA
	Accent, AccentDark             RGBA
	Sel                            RGBA // selected text
	Selection                      RGBA // selected text's background
	Popup, Field, Button, ButtonOn RGBA
	Text, Muted, Faint, Line       RGBA
	Error                          RGBA
	DOS, Shell, OS                 RGBA // per-category colours
	Disabled                       RGBA // a disabled control's border
	Backdrop                       RGBA // dims what a modal covers; zero alpha is black at 55%
	ScrollTrack, ScrollThumb       RGBA
	ControlH                       float64 // height of buttons, fields and checkbox rows, logical pixels
}

// DefaultTheme is the dark palette with one accent.
func DefaultTheme() Theme {
	return Theme{
		Background:  RGBA{30, 30, 32, 255},
		Toolbar:     RGBA{22, 22, 24, 255},
		MenuBar:     RGBA{17, 17, 19, 255},
		Card:        RGBA{44, 44, 47, 255},
		CardHover:   RGBA{52, 52, 56, 255},
		CardSel:     RGBA{58, 60, 66, 255},
		Accent:      RGBA{90, 160, 250, 255},
		Sel:         RGBA{40, 80, 130, 255},
		Selection:   RGBA{90, 160, 250, 90},
		AccentDark:  RGBA{44, 98, 170, 255},
		Popup:       RGBA{38, 38, 42, 255},
		Text:        RGBA{240, 240, 242, 255},
		Muted:       RGBA{160, 160, 168, 255},
		Faint:       RGBA{110, 110, 118, 255},
		Field:       RGBA{40, 40, 43, 255},
		Button:      RGBA{48, 48, 52, 255},
		ButtonOn:    RGBA{70, 72, 80, 255},
		Line:        RGBA{70, 70, 76, 255},
		Error:       RGBA{240, 110, 100, 255},
		DOS:         RGBA{110, 200, 120, 255},
		Shell:       RGBA{240, 180, 80, 255},
		OS:          RGBA{110, 170, 250, 255},
		Disabled:    RGBA{55, 55, 60, 255},
		ScrollTrack: RGBA{255, 255, 255, 18},
		ScrollThumb: RGBA{255, 255, 255, 90},
		Backdrop:    RGBA{0, 0, 0, 140},
		ControlH:    32,
	}
}
