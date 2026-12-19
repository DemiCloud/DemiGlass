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
	"app.go": 15, "canvas.go": 4, "datepicker.go": 3,
	"draw.go": 4, "expander.go": 2, "group.go": 9, "link.go": 1,
	"modal.go": 10, "progress.go": 1,
	"run.go": 2, "scrollview.go": 5, "selectable.go": 2,
	"spin.go": 5, "splitter.go": 6, "statusbar.go": 3, "switch.go": 0,
	"table.go": 12, "tabs.go": 4, "textarea.go": 2, "toast.go": 11,
	"tree.go": 2, "widgets.go": 20,
	// draw_prim.go holds the pixel fallbacks moved out of the widgets above
	// (the pixel look, kept byte-identical); it must not grow.
	"draw_prim.go": 18,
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
