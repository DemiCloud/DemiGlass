package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// pxLiteralAllowance is the number of px(<number>), deco(<number>),
// either(<number>, ...) and hair() literals each file may
// still contain. The counts only go down: new layout sizes belong in Metrics
// (see metrics.go), and a migrated file lowers its entry here.
var pxLiteralAllowance = map[string]int{
	"app.go": 15, "canvas.go": 4, "combo.go": 10, "datepicker.go": 18,
	"draw.go": 4, "expander.go": 3, "group.go": 8, "link.go": 1, "menu.go": 10,
	"modal.go": 10, "progress.go": 1, "radio.go": 1,
	"run.go": 2, "scrollview.go": 5, "selectable.go": 2, "slider.go": 1,
	"spin.go": 7, "splitter.go": 5, "statusbar.go": 3, "switch.go": 2,
	"table.go": 12, "tabs.go": 5, "textarea.go": 15, "toast.go": 11,
	"tree.go": 6, "widgets.go": 43,
	// draw_prim.go holds the pixel fallbacks moved out of the widgets above
	// (the pixel look, kept byte-identical); it must not grow.
	"draw_prim.go": 20, "app_glue.go": 3,
}

func TestNoNewPxLiterals(t *testing.T) {
	re := regexp.MustCompile(`\b(?:px|deco|either)\(\d+|\bhair\(\)`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if filepath.Ext(f) != ".go" || len(f) > 8 && f[len(f)-8:] == "_test.go" {
			continue
		}
		if f == "metrics.go" { // defines the helpers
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
