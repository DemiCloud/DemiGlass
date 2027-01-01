//go:build darwin

package ui

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func osOpen(target string) error {
	cmd := exec.Command("open", target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func osCanOpen() bool { return true }

func osShowInFolder(path string) error {
	cmd := exec.Command("open", "-R", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func osRunInTerminal(name string, args []string) error {
	cmd := exec.Command("osascript", "-e", terminalScript(name, args))
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
}

// goString copies an NSString.
func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := objc.Send[uintptr](s, objc.RegisterName("UTF8String"))
	if p == 0 {
		return ""
	}
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	n := 0
	for *(*byte)(unsafe.Add(ptr, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(ptr), n))
}

// osFileDialog runs NSOpenPanel or NSSavePanel modally. AppKit wants the main
// thread, so the caller runs this on the UI thread (dialogOnUI). The panels
// have no per-type list, so every filter's extensions are allowed together.
func osFileDialog(_ uintptr, d FileDialog, save bool) (string, error) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return "", err
	}
	sel := objc.RegisterName
	cls, ctor := "NSOpenPanel", "openPanel"
	if save {
		cls, ctor = "NSSavePanel", "savePanel"
	}
	panel := objc.ID(objc.GetClass(cls)).Send(sel(ctor))
	if panel == 0 {
		return "", errors.New("ui: no " + cls)
	}
	if !save {
		panel.Send(sel("setCanChooseFiles:"), true)
		panel.Send(sel("setCanChooseDirectories:"), false)
		panel.Send(sel("setAllowsMultipleSelection:"), false)
	}
	if d.Title != "" {
		panel.Send(sel("setMessage:"), nsString(d.Title))
	}
	if dir := startDir(d); dir != "" {
		url := objc.ID(objc.GetClass("NSURL")).Send(sel("fileURLWithPath:"), nsString(dir))
		panel.Send(sel("setDirectoryURL:"), url)
	}
	if save && d.Name != "" {
		panel.Send(sel("setNameFieldStringValue:"), nsString(d.Name))
	}
	if exts := allowedExts(d.Filters); len(exts) > 0 {
		arr := objc.ID(objc.GetClass("NSMutableArray")).Send(sel("new"))
		for _, e := range exts {
			arr.Send(sel("addObject:"), nsString(e))
		}
		panel.Send(sel("setAllowedFileTypes:"), arr)
	}
	if objc.Send[int](panel, sel("runModal")) != 1 { // NSModalResponseOK
		return "", nil
	}
	return goString(panel.Send(sel("URL")).Send(sel("path"))), nil
}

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
