package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// pxLiteralAllowance is the number of px(<number>) literals each file may
// still contain. The counts only go down: new layout sizes belong in Metrics
// (see metrics.go), and a migrated file lowers its entry here.
var pxLiteralAllowance = map[string]int{
	"app.go": 15, "canvas.go": 4, "combo.go": 16, "datepicker.go": 29,
	"draw.go": 4, "expander.go": 4, "group.go": 9, "link.go": 1,
	"menu.go": 15, "modal.go": 10, "progress.go": 4, "radio.go": 5,
	"run.go": 2, "scrollview.go": 5, "selectable.go": 2, "slider.go": 5,
	"spin.go": 7, "splitter.go": 6, "statusbar.go": 3, "switch.go": 9,
	"table.go": 12, "tabs.go": 8, "textarea.go": 15, "toast.go": 11,
	"tree.go": 9, "widgets.go": 71,
}

func TestNoNewPxLiterals(t *testing.T) {
	re := regexp.MustCompile(`px\(\d+`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if filepath.Ext(f) != ".go" || len(f) > 8 && f[len(f)-8:] == "_test.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		n := len(re.FindAll(src, -1))
		if max := pxLiteralAllowance[f]; n > max {
			t.Errorf("%s has %d px(<number>) literals, allowed %d: add a Metrics field instead", f, n, max)
		}
	}
}
