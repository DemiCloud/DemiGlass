package ui

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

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

// CanOpen reports whether Open has a handler to call: always on Windows and
// macOS, on Linux when xdg-open is installed.
func CanOpen() bool { return osCanOpen() }

// ShowInFolder shows the file or folder at path selected in the system's file
// manager (Explorer, Finder, or the desktop's file manager). It does not wait.
func ShowInFolder(path string) error { return osShowInFolder(path) }

// RunInTerminal runs the program name with args in a new terminal window that
// stays open until the user closes it (Windows: cmd; Linux: $TERMINAL or the
// first terminal emulator found). It does not wait.
func RunInTerminal(name string, args ...string) error { return osRunInTerminal(name, args) }

// RunAttached runs the program name with args on the terminal the app itself
// runs in and waits for it to exit: for a sudo or ssh password prompt. In the
// terminal backend the screen is handed over for the duration and redrawn
// afterwards. Every other backend has no terminal to hand over and returns an
// error; use RunInTerminal there. Call it on the UI thread: it blocks.
func (a *App) RunAttached(name string, args ...string) error {
	if d, ok := a.win.drv.(interface{ attach(*exec.Cmd) error }); ok {
		cmd := exec.Command(name, args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		err := d.attach(cmd)
		a.dirty = true
		return err
	}
	return errors.New("ui: RunAttached needs the terminal backend")
}

// OpenFile shows the system's open-file dialog. done is called on the UI
// thread with the chosen path; path is "" and err nil if the user cancelled.
// On macOS the dialog blocks the UI thread while it is open. On Linux it uses the XDG desktop portal (Wayland and X11), then zenity or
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
	finish := func(p string, err error) {
		if done != nil {
			done(p, err)
		}
	}
	if dialogOnUI {
		a.Post(func() { finish(osFileDialog(owner, d, save)) })
		return
	}
	go func() {
		p, err := osFileDialog(owner, d, save)
		a.Post(func() { finish(p, err) })
	}()
}

// dialogOnUI is set where the OS dialog must run on the UI thread (AppKit's
// panels): it blocks that thread in its own loop instead of a goroutine.
const dialogOnUI = runtime.GOOS == "darwin"

// startDir is the folder a dialog opens in: Dir, or the working directory
// when only a name is suggested.
func startDir(d FileDialog) string {
	if d.Dir == "" && d.Name != "" {
		dir, _ := os.Getwd()
		return dir
	}
	return d.Dir
}

// allowedExts is every extension the filters name, without dots; a filter
// that matches everything allows everything.
func allowedExts(fs []FileFilter) []string {
	var out []string
	for _, f := range fs {
		if len(f.Exts) == 0 {
			return nil
		}
		for _, e := range f.Exts {
			if e == "" || e == "*" {
				return nil
			}
			out = append(out, strings.TrimPrefix(e, "."))
		}
	}
	return out
}
