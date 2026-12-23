package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPastedFiles(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "a.txt")
	spaced := filepath.Join(dir, "my file.txt")
	for _, p := range []string{plain, spaced} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := (&url.URL{Scheme: "file", Path: spaced}).String()
	esc := func(s string) string {
		out := ""
		for _, r := range s {
			if r == ' ' {
				out += `\`
			}
			out += string(r)
		}
		return out
	}
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"plain", plain, []string{plain}},
		{"single quotes", "'" + spaced + "'\n", []string{spaced}},
		{"double quotes", `"` + spaced + `"`, []string{spaced}},
		{"escaped space", esc(spaced), []string{spaced}},
		{"two files", esc(spaced) + " " + plain, []string{spaced, plain}},
		{"file link", link, []string{spaced}},
		{"missing file", filepath.Join(dir, "none.txt"), nil},
		{"one missing of two", plain + " " + filepath.Join(dir, "none.txt"), nil},
		{"relative", "a.txt", nil},
		{"ordinary text", "hello world", nil},
		{"unterminated quote", "'" + plain, nil},
		{"empty", "  \n", nil},
	}
	for _, tc := range tests {
		if got := pastedFiles(tc.text); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: pastedFiles(%q) = %q, want %q", tc.name, tc.text, got, tc.want)
		}
	}
}
