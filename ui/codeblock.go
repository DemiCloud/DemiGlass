package ui

import (
	"path/filepath"
	"strings"
	"unicode"
)

// CodeBlock is a read-only, monospaced view of source text with syntax
// colours, line numbers, selection and copy. Lang picks the colouring: "go",
// "json", "toml" (also ini, cfg, conf), "yaml"; anything else is drawn plain.
// Draw one with Canvas.CodeBlock.
type CodeBlock struct {
	TextArea
	lang string
}

// NewCodeBlock returns a code block holding text in the given language.
func NewCodeBlock(text, lang string) *CodeBlock {
	b := &CodeBlock{lang: strings.ToLower(lang)}
	b.ReadOnly = true
	b.Set(text)
	return b
}

// Set replaces the text and colours it again.
func (b *CodeBlock) Set(text string) {
	b.set(text)
	b.hl = highlight(b.lang, b.lines)
}

// SetLang changes the language and colours the text again.
func (b *CodeBlock) SetLang(lang string) {
	b.lang = strings.ToLower(lang)
	b.hl = highlight(b.lang, b.lines)
}

// Lang is the language the block is coloured as.
func (b *CodeBlock) Lang() string { return b.lang }

// LangForFile returns the CodeBlock language for a file name, by extension;
// "" if it has none the block colours.
func LangForFile(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".go":
		return "go"
	case ".json":
		return "json"
	case ".toml", ".ini", ".cfg", ".conf":
		return "toml"
	case ".yaml", ".yml":
		return "yaml"
	}
	return ""
}

// CodeBlock draws b in r.
func (c *Canvas) CodeBlock(b *CodeBlock, r Rect) {
	c.a.drawTextArea(&b.TextArea, r.X, r.Y, r.W, r.H, c.a.focusArea == &b.TextArea)
}

type synKind uint8

const (
	synPlain synKind = iota
	synKeyword
	synType
	synString
	synNumber
	synComment
	synKey
)

// synSpan colours the runes from..to of a line.
type synSpan struct {
	from, to int
	kind     synKind
}

type synLang struct {
	words     map[string]synKind
	line      []string // line comment openers
	blockO    string   // block comment, "" if none
	blockC    string
	quotes    string
	raw       rune // a quote that may run over lines, 0 if none
	keyed     bool // a word or string before ':' or '=' is a key
	section   bool // a line starting with '[' is a section header
	wordExtra string
}

func words(k synKind, s string) map[string]synKind {
	m := map[string]synKind{}
	for _, w := range strings.Fields(s) {
		m[w] = k
	}
	return m
}

func merge(ms ...map[string]synKind) map[string]synKind {
	out := map[string]synKind{}
	for _, m := range ms {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

var synLangs = map[string]*synLang{
	"go": {
		words: merge(words(synKeyword, "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var true false nil iota"),
			words(synType, "any bool byte comparable complex128 complex64 error float32 float64 int int16 int32 int64 int8 rune string uint uint16 uint32 uint64 uint8 uintptr")),
		line: []string{"//"}, blockO: "/*", blockC: "*/", quotes: "\"'`", raw: '`',
	},
	"json": {words: words(synKeyword, "true false null"), quotes: "\"", keyed: true},
	"toml": {words: words(synKeyword, "true false"), line: []string{"#", ";"}, quotes: "\"'", keyed: true, section: true, wordExtra: "-."},
	"yaml": {words: words(synKeyword, "true false null yes no"), line: []string{"#"}, quotes: "\"'", keyed: true, wordExtra: "-."},
}

// highlight colours lines as lang; nil if there is nothing to colour.
func highlight(lang string, lines []string) [][]synSpan {
	if lang == "ini" || lang == "cfg" || lang == "conf" {
		lang = "toml"
	}
	l := synLangs[lang]
	if l == nil {
		return nil
	}
	out := make([][]synSpan, len(lines))
	block, raw := false, false
	for i, s := range lines {
		out[i], block, raw = l.lex([]rune(s), block, raw)
	}
	return out
}

func hasAt(r []rune, i int, s string) bool {
	q := []rune(s)
	if s == "" || i+len(q) > len(r) {
		return false
	}
	for j, c := range q {
		if r[i+j] != c {
			return false
		}
	}
	return true
}

// followedBy reports whether the next non-space rune at or after i is ':' or '='.
func followedBy(r []rune, i int) bool {
	for ; i < len(r) && (r[i] == ' ' || r[i] == '\t'); i++ {
	}
	return i < len(r) && (r[i] == ':' || r[i] == '=')
}

func (l *synLang) lex(r []rune, block, raw bool) (spans []synSpan, inBlock, inRaw bool) {
	last := 0 // runes before this are in spans
	emit := func(from, to int, k synKind) {
		if from > last {
			spans = append(spans, synSpan{last, from, synPlain})
		}
		if to > from {
			spans = append(spans, synSpan{from, to, k})
		}
		last = max(last, to)
	}
	end := func(from int, close string) int { // the rune after close, or len(r)
		for j := from; j < len(r); j++ {
			if hasAt(r, j, close) {
				return j + len([]rune(close))
			}
		}
		return -1
	}
	i := 0
	if block || raw {
		close, k := l.blockC, synComment
		if raw {
			close, k = string(l.raw), synString
		}
		if e := end(0, close); e >= 0 {
			emit(0, e, k)
			i, block, raw = e, false, false
		} else {
			emit(0, len(r), k)
			return spans, block, raw
		}
	}
	if l.section {
		t := 0
		for t < len(r) && (r[t] == ' ' || r[t] == '\t') {
			t++
		}
		if t < len(r) && r[t] == '[' {
			e := end(t, "]")
			if e < 0 {
				e = len(r)
			}
			emit(t, e, synType)
			i = e
		}
	}
	for i < len(r) {
		c := r[i]
		switch {
		case lineComment(l, r, i):
			emit(i, len(r), synComment)
			return spans, false, false
		case l.blockO != "" && hasAt(r, i, l.blockO):
			if e := end(i+len([]rune(l.blockO)), l.blockC); e >= 0 {
				emit(i, e, synComment)
				i = e
			} else {
				emit(i, len(r), synComment)
				return spans, true, false
			}
		case strings.ContainsRune(l.quotes, c):
			j := i + 1
			for j < len(r) && r[j] != c {
				if r[j] == '\\' && c != '`' {
					j++
				}
				j++
			}
			if j >= len(r) && c == l.raw {
				emit(i, len(r), synString)
				return spans, false, true
			}
			j = min(j+1, len(r))
			k := synString
			if l.keyed && followedBy(r, j) {
				k = synKey
			}
			emit(i, j, k)
			i = j
		case unicode.IsDigit(c):
			j := i
			for j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '.' || r[j] == '_') {
				j++
			}
			emit(i, j, synNumber)
			i = j
		case unicode.IsLetter(c) || c == '_':
			j := i
			for j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '_' || strings.ContainsRune(l.wordExtra, r[j])) {
				j++
			}
			if k, ok := l.words[string(r[i:j])]; ok {
				emit(i, j, k)
			} else if l.keyed && followedBy(r, j) {
				emit(i, j, synKey)
			}
			i = j
		default:
			i++
		}
	}
	if last < len(r) {
		spans = append(spans, synSpan{last, len(r), synPlain})
	}
	return spans, false, false
}

func lineComment(l *synLang, r []rune, i int) bool {
	for _, p := range l.line {
		if hasAt(r, i, p) {
			return true
		}
	}
	return false
}

// syntaxColor is the colour of a kind of token under the current theme.
func (a *App) syntaxColor(k synKind, text RGBA) RGBA {
	th := &a.theme
	if k == synPlain {
		return text
	}
	if th.HighContrast {
		switch k {
		case synKeyword:
			return th.Accent
		case synString, synType:
			return th.Faint
		case synComment:
			return th.Muted
		}
		return text
	}
	bg := th.Background
	dark := (int(bg.R)*299+int(bg.G)*587+int(bg.B)*114)/1000 < 128
	pick := func(d, l RGBA) RGBA {
		if dark {
			return d
		}
		return l
	}
	switch k {
	case synKeyword:
		return pick(RGBA{197, 134, 192, 255}, RGBA{150, 40, 160, 255})
	case synType:
		return pick(RGBA{86, 182, 194, 255}, RGBA{0, 120, 130, 255})
	case synString:
		return pick(RGBA{143, 200, 120, 255}, RGBA{30, 130, 50, 255})
	case synNumber:
		return pick(RGBA{209, 154, 102, 255}, RGBA{180, 90, 0, 255})
	case synComment:
		return th.Faint
	case synKey:
		return th.Accent
	}
	return text
}

// drawSpans draws a line of r, whose first shown rune is left, in colours.
func (a *App) drawSpans(r []rune, spans []synSpan, left int, tx, ly, cw int32, text RGBA) {
	for _, s := range spans {
		from, to := max(s.from, left), min(s.to, len(r))
		if to <= from {
			continue
		}
		a.monoText(string(r[from:to]), tx+cw*int32(from-left), ly, a.syntaxColor(s.kind, text))
	}
}
