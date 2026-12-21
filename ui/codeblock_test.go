package ui

import "testing"

func kindsOf(lang, line string) map[string]synKind {
	out := map[string]synKind{}
	r := []rune(line)
	for _, s := range highlight(lang, []string{line})[0] {
		out[string(r[s.from:s.to])] = s.kind
	}
	return out
}

func TestHighlightJSON(t *testing.T) {
	k := kindsOf("json", `{"name": "x", "n": 12, "ok": true}`)
	if k[`"name"`] != synKey || k[`"x"`] != synString || k["12"] != synNumber || k["true"] != synKeyword {
		t.Fatalf("%v", k)
	}
}

func TestHighlightTOML(t *testing.T) {
	h := highlight("toml", []string{"[server]", `host = "a" # note`, "port = 80"})
	if h[0][0].kind != synType || h[1][0].kind != synKey || h[1][len(h[1])-1].kind != synComment || h[2][len(h[2])-1].kind != synNumber {
		t.Fatalf("%v", h)
	}
}

func TestHighlightGoMultiline(t *testing.T) {
	h := highlight("go", []string{"/* a", "b */ func", "x := `raw", "more` + y"})
	if h[0][0].kind != synComment || h[1][0].kind != synComment || h[1][len(h[1])-1].kind != synKeyword {
		t.Fatalf("block comment: %v", h[:2])
	}
	if h[2][len(h[2])-1].kind != synString || h[3][0].kind != synString {
		t.Fatalf("raw string: %v", h[2:])
	}
}

func TestCodeBlockDrawsAndLangForFile(t *testing.T) {
	b := NewCodeBlock("package main\n", "go")
	if LangForFile("a.TOML") != "toml" || LangForFile("a.bin") != "" || b.Lang() != "go" || len(b.hl) != len(b.lines) {
		t.Fatal("lang or spans")
	}
	s := NewSim(Config{Root: codeView{b}}, 300, 200)
	s.Frame()
}

type codeView struct{ b *CodeBlock }

func (v codeView) Draw(c *Canvas, r Rect) { c.CodeBlock(v.b, Rect{r.X + 10, r.Y + 10, 280, 100}) }
func (v codeView) Event(Event) bool       { return false }
