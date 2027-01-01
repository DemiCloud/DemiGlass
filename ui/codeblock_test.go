package ui

import (
	"reflect"
	"strings"
	"testing"
)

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

func (v codeView) Draw(c *Canvas, r Rect) { v.b.Draw(c, Rect{r.X + 10, r.Y + 10, 280, 100}) }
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

// Runes a Highlighter leaves out are still drawn.
func TestCodeBlockDrawsUncoveredRunes(t *testing.T) {
	b := NewCodeBlock("abcdef", "")
	b.SetHighlighter(func(l []string) [][]Token { return [][]Token{{{1, 2, TokenKeyword}, {3, 4, TokenString}}} })
	s := NewCellSim(Config{Root: codeView{b}}, 40, 5)
	if g := s.Grid(); !strings.Contains(g, "abcdef") {
		t.Fatalf("uncovered text missing:\n%s", g)
	}
}

func TestCodeBlockRecolorsEdits(t *testing.T) {
	b := NewCodeBlock("x", "go")
	b.ReadOnly = false
	s := NewCellSim(Config{Root: codeView{b}}, 40, 5)
	b.Set("")
	b.Insert("func")
	s.Frame()
	if len(b.hl) != 1 || len(b.hl[0]) != 1 || b.hl[0][0].Kind != TokenKeyword {
		t.Fatalf("after typing: %v", b.hl)
	}
}

func TestHighlightMarkdown(t *testing.T) {
	got := markdownHighlight([]string{"# Title", "- see [docs](x) and `go`", "```", "# not a heading", "```", "plain", "2) two"})
	want := [][]Token{
		{{0, 7, TokenKeyword}},
		{{0, 1, TokenKey}, {6, 12, TokenKey}, {12, 15, TokenType}, {20, 24, TokenString}},
		{{0, 3, TokenString}},
		{{0, 15, TokenString}},
		{{0, 3, TokenString}},
		nil,
		{{0, 2, TokenKey}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestTextAreaHighlighter(t *testing.T) {
	ta := NewTextArea("a\nb")
	ta.SetHighlighter(func(lines []string) [][]Token {
		out := make([][]Token, len(lines))
		out[0] = []Token{{From: 0, To: 1, Kind: TokenKeyword}}
		return out
	})
	ta.colorEdits()
	if len(ta.hl) != 2 || len(ta.hl[0]) != 1 {
		t.Fatalf("coloured: %v", ta.hl)
	}
	ta.SetHighlighter(nil)
	ta.colorEdits()
	if ta.hl != nil {
		t.Fatalf("after nil: %v", ta.hl)
	}
}
