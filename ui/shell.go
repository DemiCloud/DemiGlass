package ui

// FileFilter is one entry of a file dialog's type list. Exts are extensions
// without the dot ("csv"); none, or "*", matches every file.
type FileFilter struct {
	Name string
	Exts []string
}

// FileDialog describes a native open or save dialog.
type FileDialog struct {
	Title   string
	Dir     string // folder to start in; empty is the system's choice
	Name    string // suggested file name (save)
	Filters []FileFilter
}

// Open hands target (a URL or a path) to the system's default handler: the
// browser for a URL, the associated program for a file. It does not wait.
func Open(target string) error { return osOpen(target) }

// RunInTerminal runs the program name with args in a new terminal window that
// stays open until the user closes it (Windows: cmd; Linux: $TERMINAL or the
// first terminal emulator found). It does not wait.
func RunInTerminal(name string, args ...string) error { return osRunInTerminal(name, args) }

// OpenFile shows the system's open-file dialog. done is called on the UI
// thread with the chosen path; path is "" and err nil if the user cancelled.
// On Linux it uses the XDG desktop portal (Wayland and X11), then zenity or
// kdialog; err says so if none is there.
func (a *App) OpenFile(d FileDialog, done func(path string, err error)) {
	a.fileDialog(d, false, done)
}

// SaveFile is OpenFile for a file to write; the dialog asks before
// overwriting.
func (a *App) SaveFile(d FileDialog, done func(path string, err error)) {
	a.fileDialog(d, true, done)
}

func (a *App) fileDialog(d FileDialog, save bool, done func(string, error)) {
	owner := a.WindowHandle()
	go func() {
		p, err := osFileDialog(owner, d, save)
		a.Post(func() {
			if done != nil {
				done(p, err)
			}
		})
	}()
}
