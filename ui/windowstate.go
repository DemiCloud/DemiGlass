package ui

// WindowState is a window's geometry, for an app to save between runs. Set
// Config.State to a pointer to one: New applies it, and the toolkit keeps it
// current while the window lives. The app picks the file and when to save
// (for example in OnClose, which runs after the final update); the toolkit
// does no file I/O.
//
// The JSON names are flat so an app can embed WindowState in its own
// preferences struct and keep keys such as width, height and maximized.
type WindowState struct {
	Width     int32  `json:"width,omitempty"`     // restored (not maximized) logical size; 0 for the default
	Height    int32  `json:"height,omitempty"`    //
	Pos       *Point `json:"pos,omitempty"`       // restored top-left in screen pixels; nil lets the OS place it (see App.Position)
	Maximized bool   `json:"maximized,omitempty"` // maximized when last seen
	Session   string `json:"session,omitempty"`   // Wayland session id (Config.SessionID, OnSession)
}

// applyState copies a saved state into cfg before the window is created.
func (cfg *Config) applyState() {
	s := cfg.State
	if s == nil {
		return
	}
	if s.Width > 0 && s.Height > 0 {
		cfg.Size = Size{s.Width, s.Height}
	}
	cfg.Pos, cfg.Maximized, cfg.SessionID = s.Pos, s.Maximized, s.Session
	if f := cfg.OnSession; f != nil {
		cfg.OnSession = func(id string) { s.Session = id; f(id) }
	} else {
		cfg.OnSession = func(id string) { s.Session = id }
	}
}

// syncState records the window's geometry in Config.State. The size and
// position are the restored ones, so they are kept only while the window is
// not maximized (or minimized).
func (a *App) syncState() {
	s := a.cfg.State
	if s == nil {
		return
	}
	if a.win.drv == nil { // a Sim has no window: the size is all there is
		if sz := a.Size(); sz.W > 0 && sz.H > 0 {
			s.Width, s.Height = sz.W, sz.H
		}
		return
	}
	s.Maximized = a.win.maximized()
	if s.Maximized {
		return
	}
	if sz := a.Size(); sz.W > 0 && sz.H > 0 {
		s.Width, s.Height = sz.W, sz.H
	}
	if p, ok := a.win.position(); ok {
		s.Pos = &p
	}
}
