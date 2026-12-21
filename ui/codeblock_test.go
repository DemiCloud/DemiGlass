package ui

import "testing"

func kindsOf(lang, line string) map[string]TokenKind {
	out := map[string]TokenKind{}
	r := []rune(line)
	for _, s := range highlight(languageOf(lang), []string{line})[0] {
		out[string(r[s.From:s.To])] = s.Kind
	}
	return out
}

func TestHighlightJSON(t *testing.T) {
	k := kindsOf("json", `{"name": "x", "n": 12, "ok": true}`)
	if k[`"name"`] != TokenKey || k[`"x"`] != TokenString || k["12"] != TokenNumber || k["true"] != TokenKeyword {
		t.Fatalf("%v", k)
	}
}

func TestHighlightTOML(t *testing.T) {
	h := highlight(languageOf("toml"), []string{"[server]", `host = "a" # note`, "port = 80"})
	if h[0][0].Kind != TokenType || h[1][0].Kind != TokenKey || h[1][len(h[1])-1].Kind != TokenComment || h[2][len(h[2])-1].Kind != TokenNumber {
		t.Fatalf("%v", h)
	}
}

func TestHighlightGoMultiline(t *testing.T) {
	h := highlight(languageOf("go"), []string{"/* a", "b */ func", "x := `raw", "more` + y"})
	if h[0][0].Kind != TokenComment || h[1][0].Kind != TokenComment || h[1][len(h[1])-1].Kind != TokenKeyword {
		t.Fatalf("block comment: %v", h[:2])
	}
	if h[2][len(h[2])-1].Kind != TokenString || h[3][0].Kind != TokenString {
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

func TestCustomLanguageAndHighlighter(t *testing.T) {
	RegisterLanguage("shout", func(lines []string) [][]Token {
		out := make([][]Token, len(lines))
		for i, l := range lines {
			out[i] = []Token{{0, len([]rune(l)), TokenKeyword}}
		}
		return out
	}, ".shout")
	b := NewCodeBlock("a\nb", "SHOUT")
	if LangForFile("x.shout") != "shout" || len(b.hl) != 2 || b.hl[0][0].Kind != TokenKeyword {
		t.Fatalf("registered language: %v", b.hl)
	}
	b.SetHighlighter(func(lines []string) [][]Token { return nil }) // wrong line count: plain
	if b.hl != nil {
		t.Fatal("a highlighter returning the wrong line count should be ignored")
	}
	b.SetHighlighter(nil)
	if len(b.hl) != 2 {
		t.Fatal("nil goes back to the language")
	}
}
