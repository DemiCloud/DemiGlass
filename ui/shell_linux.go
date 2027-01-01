//go:build linux

package ui

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
)

// start runs cmd without waiting and reaps it in the background.
func start(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func osOpen(target string) error {
	return start(exec.Command("xdg-open", target))
}

func osCanOpen() bool {
	_, err := exec.LookPath("xdg-open")
	return err == nil
}

// osShowInFolder asks the desktop's file manager over D-Bus to select path,
// and falls back to opening the folder that holds it.
func osShowInFolder(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if conn, err := dbus.ConnectSessionBus(); err == nil {
		defer func() { _ = conn.Close() }()
		obj := conn.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1")
		uri := (&url.URL{Scheme: "file", Path: abs}).String()
		if obj.Call("org.freedesktop.FileManager1.ShowItems", 0, []string{uri}, "").Err == nil {
			return nil
		}
	}
	return osOpen(filepath.Dir(abs))
}

// terminals are tried in order; run is the flag before the command.
var terminals = []struct{ name, run string }{
	{"x-terminal-emulator", "-e"},
	{"gnome-terminal", "--"},
	{"konsole", "-e"},
	{"xfce4-terminal", "-x"},
	{"kitty", ""},
	{"alacritty", "-e"},
	{"foot", ""},
	{"xterm", "-e"},
}

func osRunInTerminal(name string, args []string) error {
	// sh runs the program, then waits for Enter so the output stays readable.
	script := `"$@"; printf '\n[exit %s] press Enter to close ' "$?"; read -r _`
	cmd := append([]string{"sh", "-c", script, "sh", name}, args...)
	try := func(term, run string) error {
		argv := []string{}
		if run != "" {
			argv = append(argv, run)
		}
		return start(exec.Command(term, append(argv, cmd...)...))
	}
	if t := os.Getenv("TERMINAL"); t != "" {
		if p, err := exec.LookPath(t); err == nil {
			return try(p, "-e")
		}
	}
	for _, t := range terminals {
		if p, err := exec.LookPath(t.name); err == nil {
			return try(p, t.run)
		}
	}
	return errors.New("ui: no terminal emulator found (set $TERMINAL)")
}

func osFileDialog(_ uintptr, d FileDialog, save bool) (string, error) {
	if p, ok, err := portalFileDialog(func() (*dbus.Conn, error) { return dbus.ConnectSessionBus() }, d, save); ok {
		return p, err
	}
	if p, err := exec.LookPath("zenity"); err == nil {
		return runDialog(exec.Command(p, zenityArgs(d, save)...))
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		return runDialog(exec.Command(p, kdialogArgs(d, save)...))
	}
	return "", errors.New("ui: file dialogs need zenity or kdialog installed")
}

// runDialog returns the line the dialog prints; exit status 1 is a cancel.
func runDialog(cmd *exec.Cmd) (string, error) {
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

func globs(f FileFilter) string {
	var g []string
	for _, e := range f.Exts {
		if e == "" || e == "*" {
			return "*"
		}
		g = append(g, "*."+strings.TrimPrefix(e, "."))
	}
	if len(g) == 0 {
		return "*"
	}
	return strings.Join(g, " ")
}

func startPath(d FileDialog) string {
	dir := d.Dir
	if dir == "" && d.Name != "" {
		dir, _ = os.Getwd()
	}
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, d.Name)
}

func zenityArgs(d FileDialog, save bool) []string {
	a := []string{"--file-selection"}
	if save {
		a = append(a, "--save", "--confirm-overwrite")
	}
	if d.Title != "" {
		a = append(a, "--title="+d.Title)
	}
	if p := startPath(d); p != "" {
		if d.Name == "" {
			p += string(filepath.Separator)
		}
		a = append(a, "--filename="+p)
	}
	for _, f := range d.Filters {
		a = append(a, "--file-filter="+f.Name+" | "+globs(f))
	}
	return a
}

func kdialogArgs(d FileDialog, save bool) []string {
	a := []string{"--getopenfilename"}
	if save {
		a[0] = "--getsavefilename"
	}
	start := startPath(d)
	if start == "" {
		start = "."
	}
	var filt []string
	for _, f := range d.Filters {
		filt = append(filt, globs(f)+"|"+f.Name)
	}
	a = append(a, start)
	if len(filt) > 0 {
		a = append(a, strings.Join(filt, "\n"))
	}
	if d.Title != "" {
		a = append(a, "--title", d.Title)
	}
	return a
}
