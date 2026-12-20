package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"testing"
)

// TestBoundaryFilesDoNotKnowApp keeps the split of App honest: the files of
// the types it was split into must not mention App at all. They get what they
// need as arguments and callbacks, so they can be tested without one. The App
// side of each (forwards and the methods that need both) lives in app_glue.go.
func TestBoundaryFilesDoNotKnowApp(t *testing.T) {
	files := []string{
		"winmgr.go", "render.go", "draw.go", "a11y_state.go", "dnd.go", "cell_text.go", "ime.go",
		"focus.go", "selstate.go", "post.go",
	}
	if _, err := os.Stat(files[0]); err != nil {
		t.Skip("source files not beside the test binary")
	}
	fset := token.NewFileSet()
	for _, name := range files {
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "App" {
				t.Errorf("%s: mentions App (move it to app_glue.go)", fset.Position(id.Pos()))
			}
			return true
		})
	}
}
