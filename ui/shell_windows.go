//go:build windows

package ui

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	comdlg32         = windows.NewLazySystemDLL("comdlg32.dll")
	pGetOpenFileName = comdlg32.NewProc("GetOpenFileNameW")
	pGetSaveFileName = comdlg32.NewProc("GetSaveFileNameW")
)

func osOpen(target string) error {
	p, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("open")
	return windows.ShellExecute(0, verb, p, nil, nil, windows.SW_SHOWNORMAL)
}

func osCanOpen() bool { return true }

func osShowInFolder(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,` + syscall.EscapeArg(path)}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func osRunInTerminal(name string, args []string) error {
	parts := []string{syscall.EscapeArg(name)}
	for _, a := range args {
		parts = append(parts, syscall.EscapeArg(a))
	}
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: `cmd.exe /c start "" cmd.exe /k ` + strings.Join(parts, " "),
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// openFileName is OPENFILENAMEW; Go's alignment matches C's.
type openFileName struct {
	structSize      uint32
	owner           uintptr
	instance        uintptr
	filter          *uint16
	customFilter    *uint16
	maxCustomFilter uint32
	filterIndex     uint32
	file            *uint16
	maxFile         uint32
	fileTitle       *uint16
	maxFileTitle    uint32
	initialDir      *uint16
	title           *uint16
	flags           uint32
	fileOffset      uint16
	fileExtension   uint16
	defExt          *uint16
	custData        uintptr
	hook            uintptr
	templateName    *uint16
	reserved        uintptr
	reserved2       uint32
	flagsEx         uint32
}

const (
	ofnOverwritePrompt = 0x2
	ofnNoChangeDir     = 0x8
	ofnPathMustExist   = 0x800
	ofnFileMustExist   = 0x1000
	ofnExplorer        = 0x80000
)

func osFileDialog(owner uintptr, d FileDialog, save bool) (string, error) {
	// The dialog runs its own message loop on this thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	buf := make([]uint16, 32768)
	copy(buf, windows.StringToUTF16(d.Name))

	var filter []uint16
	ext := ""
	for _, f := range d.Filters {
		var g []string
		for _, e := range f.Exts {
			if e == "" || e == "*" {
				g = []string{"*.*"}
				break
			}
			e = strings.TrimPrefix(e, ".")
			if ext == "" {
				ext = e
			}
			g = append(g, "*."+e)
		}
		if len(g) == 0 {
			g = []string{"*.*"}
		}
		filter = append(filter, wide(f.Name)...)
		filter = append(filter, 0)
		filter = append(filter, wide(strings.Join(g, ";"))...)
		filter = append(filter, 0)
	}
	if len(filter) > 0 {
		filter = append(filter, 0)
	}

	ofn := openFileName{
		owner:   owner,
		file:    &buf[0],
		maxFile: uint32(len(buf)),
		flags:   ofnExplorer | ofnNoChangeDir | ofnPathMustExist,
	}
	ofn.structSize = uint32(unsafe.Sizeof(ofn))
	if len(filter) > 0 {
		ofn.filter, ofn.filterIndex = &filter[0], 1
	}
	if d.Title != "" {
		ofn.title, _ = windows.UTF16PtrFromString(d.Title)
	}
	if d.Dir != "" {
		ofn.initialDir, _ = windows.UTF16PtrFromString(d.Dir)
	}
	proc := pGetOpenFileName
	if save {
		proc = pGetSaveFileName
		ofn.flags |= ofnOverwritePrompt
		if ext != "" {
			ofn.defExt, _ = windows.UTF16PtrFromString(ext)
		}
	} else {
		ofn.flags |= ofnFileMustExist
	}
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(buf)
	runtime.KeepAlive(filter)
	if r == 0 {
		// 0 is a cancel, or an error with a nonzero CommDlgExtendedError;
		// both come back as no file.
		return "", nil
	}
	return windows.UTF16ToString(buf), nil
}

// wide is s as UTF-16 without the terminating zero.
func wide(s string) []uint16 {
	w := windows.StringToUTF16(s)
	return w[:len(w)-1]
}
