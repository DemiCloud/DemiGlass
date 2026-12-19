//go:build linux

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeTool(t *testing.T, name, script string) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestFileDialogZenity(t *testing.T) {
	d := FileDialog{Title: "Export", Dir: "/data", Name: "a.csv",
		Filters: []FileFilter{{"CSV", []string{"csv"}}, {"All", nil}}}
	got := strings.Join(zenityArgs(d, true), "\n")
	for _, w := range []string{"--save", "--confirm-overwrite", "--title=Export", "--filename=/data/a.csv", "--file-filter=CSV | *.csv", "--file-filter=All | *"} {
		if !strings.Contains(got, w) {
			t.Errorf("zenity args lack %q:\n%s", w, got)
		}
	}
	fakeTool(t, "zenity", `echo /tmp/x.csv`)
	p, err := osFileDialog(0, d, true)
	if p != "/tmp/x.csv" || err != nil {
		t.Fatalf("got %q, %v", p, err)
	}
	fakeTool(t, "zenity", `exit 1`)
	if p, err := osFileDialog(0, d, false); p != "" || err != nil {
		t.Fatalf("cancel: got %q, %v", p, err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := osFileDialog(0, d, false); err == nil {
		t.Fatal("no tool installed should be an error")
	}
}

func TestKdialogArgs(t *testing.T) {
	d := FileDialog{Dir: "/data", Filters: []FileFilter{{"JSON", []string{"json"}}}}
	got := strings.Join(kdialogArgs(d, false), "|")
	if got != "--getopenfilename|/data|*.json|JSON" {
		t.Fatalf("got %q", got)
	}
}
