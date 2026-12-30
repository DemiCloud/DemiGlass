package ui

import (
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

// CodeBlock is a monospaced view, read-only unless ReadOnly is cleared, of source text with syntax
// colours, line numbers, selection and copy. Its language picks the colouring
// from those registered with RegisterLanguage ("go", "json", "toml" (also ini,
// cfg, conf) and "yaml" and "markdown" (md) are built in); text in an unknown language is drawn
// plain. SetHighlighter gives one block its own colouring. Draw one with
// Canvas.CodeBlock.
type CodeBlock struct {
	TextArea
	lang string
	hlf  Highlighter // overrides the language's, if set
}

// NewCodeBlock returns a code block holding text in the given language.
func NewCodeBlock(text, lang string) *CodeBlock {
	b := &CodeBlock{lang: strings.ToLower(lang)}
	b.ReadOnly = true
	b.Set(text)
	return b
}

func (b *CodeBlock) color() {
	h := b.hlf
	if h == nil {
		h = languageOf(b.lang)
	}
	b.recolor, b.hlSrc = h, nil
	b.colorEdits()
}

// Set replaces the text and colours it again.
func (b *CodeBlock) Set(text string) {
	b.set(text)
	b.color()
}

// SetLang changes the language and colours the text again.
func (b *CodeBlock) SetLang(lang string) {
	b.lang, b.hlf = strings.ToLower(lang), nil
	b.color()
}

// SetHighlighter colours this block with h whatever its language; nil goes
// back to the language's own.
func (b *CodeBlock) SetHighlighter(h Highlighter) {
	b.hlf = h
	b.color()
}

// Lang is the language the block is coloured as.
func (b *CodeBlock) Lang() string { return b.lang }

// LangForFile returns the language registered for a file name's extension,
// or "" if there is none.
func LangForFile(name string) string {
	langs.RLock()
	defer langs.RUnlock()
	return langs.byExt[strings.ToLower(filepath.Ext(name))]
}

// TokenKind is what a Token is, and so what colour it takes.
type TokenKind uint8

const (
	TokenPlain TokenKind = iota
	TokenKeyword
	TokenType
	TokenString
	TokenNumber
	TokenComment
	TokenKey // a name being given a value: a JSON or TOML key
)

// Token colours the runes From up to To of one line. A Highlighter returns
// them in order; runes no token covers are drawn plain.
type Token struct {
	From, To int
	Kind     TokenKind
}

// A Highlighter colours source text: it gets every line and returns one
// slice of tokens per line (the same count, or the text is drawn plain). It
// sees all the lines at once so it can follow what runs over several, such as
// block comments.
type Highlighter func(lines []string) [][]Token

// Grammar describes a language by its lexical shape, enough for most
// config and programming languages. Its Highlight method is a Highlighter.
type Grammar struct {
	Words        map[string]TokenKind // keywords and types by name; see Words
	LineComments []string             // openers that comment out the rest of a line
	BlockOpen    string               // block comment delimiters, "" if none
	BlockClose   string
	Quotes       string // characters that quote a string; a backslash escapes
	RawQuote     rune   // one of Quotes that may run over lines and has no escapes, 0 if none
	Keyed        bool   // a word or string before ':' or '=' is a key
	Sections     bool   // a line starting with '[' is a section header
	WordChars    string // characters besides letters, digits and _ inside a word
}

// Highlight is the Highlighter for g.
func (g Grammar) Highlight(lines []string) [][]Token {
	out := make([][]Token, len(lines))
	block, raw := false, false
	for i, s := range lines {
		out[i], block, raw = g.lex([]rune(s), block, raw)
	}
	return out
}

var langs = struct {
	sync.RWMutex
	byName map[string]Highlighter
	byExt  map[string]string
}{byName: map[string]Highlighter{}, byExt: map[string]string{}}

// RegisterLanguage makes a language available to every CodeBlock by name
// (case ignored) and to LangForFile by file extension (with the dot, such as
// ".toml"). Registering a name again replaces it, so an application can
// override a built-in language or add its own.
func RegisterLanguage(name string, h Highlighter, exts ...string) {
	name = strings.ToLower(name)
	langs.Lock()
	defer langs.Unlock()
	langs.byName[name] = h
	for _, e := range exts {
		langs.byExt[strings.ToLower(e)] = name
	}
}

func init() {
	cfg := Grammar{Words: Words(TokenKeyword, "true false"), LineComments: []string{"#", ";"}, Quotes: "\"'", Keyed: true, Sections: true, WordChars: "-."}
	RegisterLanguage("go", Grammar{
		Words: MergeWords(Words(TokenKeyword, "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var true false nil iota"),
			Words(TokenType, "any bool byte comparable complex128 complex64 error float32 float64 int int16 int32 int64 int8 rune string uint uint16 uint32 uint64 uint8 uintptr")),
		LineComments: []string{"//"}, BlockOpen: "/*", BlockClose: "*/", Quotes: "\"'`", RawQuote: '`',
	}.Highlight, ".go")
	RegisterLanguage("json", Grammar{Words: Words(TokenKeyword, "true false null"), Quotes: "\"", Keyed: true}.Highlight, ".json")
	RegisterLanguage("toml", cfg.Highlight, ".toml", ".ini", ".cfg", ".conf")
	for _, n := range []string{"ini", "cfg", "conf"} {
		RegisterLanguage(n, cfg.Highlight)
	}
	RegisterLanguage("yaml", Grammar{Words: Words(TokenKeyword, "true false null yes no"), LineComments: []string{"#"}, Quotes: "\"'", Keyed: true, WordChars: "-."}.Highlight, ".yaml", ".yml")
	RegisterLanguage("markdown", markdownHighlight, ".md", ".markdown")
	RegisterLanguage("md", markdownHighlight)
}

// Words returns a Grammar word set that gives every word in list the kind k.
func Words(k TokenKind, s string) map[string]TokenKind {
	m := map[string]TokenKind{}
	for _, w := range strings.Fields(s) {
		m[w] = k
	}
	return m
}

// MergeWords combines word sets; later ones win.
func MergeWords(ms ...map[string]TokenKind) map[string]TokenKind {
	out := map[string]TokenKind{}
	for _, m := range ms {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// highlight colours lines with the language's highlighter; nil if it has none
// or returned the wrong number of lines.
func highlight(h Highlighter, lines []string) [][]Token {
	if h == nil {
		return nil
	}
	out := h(lines)
	if len(out) != len(lines) {
		return nil
	}
	return out
}

func languageOf(lang string) Highlighter {
	langs.RLock()
	defer langs.RUnlock()
	return langs.byName[strings.ToLower(lang)]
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

func (l Grammar) lex(r []rune, block, raw bool) (spans []Token, inBlock, inRaw bool) {
	last := 0 // runes before this are in spans
	emit := func(from, to int, k TokenKind) {
		if from > last {
			spans = append(spans, Token{last, from, TokenPlain})
		}
		if to > from {
			spans = append(spans, Token{from, to, k})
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
		close, k := l.BlockClose, TokenComment
		if raw {
			close, k = string(l.RawQuote), TokenString
		}
		if e := end(0, close); e >= 0 {
			emit(0, e, k)
			i, block, raw = e, false, false
		} else {
			emit(0, len(r), k)
			return spans, block, raw
		}
	}
	if l.Sections {
		t := 0
		for t < len(r) && (r[t] == ' ' || r[t] == '\t') {
			t++
		}
		if t < len(r) && r[t] == '[' {
			e := end(t, "]")
			if e < 0 {
				e = len(r)
			}
			emit(t, e, TokenType)
			i = e
		}
	}
	for i < len(r) {
		c := r[i]
		switch {
		case lineComment(l, r, i):
			emit(i, len(r), TokenComment)
			return spans, false, false
		case l.BlockOpen != "" && hasAt(r, i, l.BlockOpen):
			if e := end(i+len([]rune(l.BlockOpen)), l.BlockClose); e >= 0 {
				emit(i, e, TokenComment)
				i = e
			} else {
				emit(i, len(r), TokenComment)
				return spans, true, false
			}
		case strings.ContainsRune(l.Quotes, c):
			j := i + 1
			for j < len(r) && r[j] != c {
				if r[j] == '\\' && c != '`' {
					j++
				}
				j++
			}
			if j >= len(r) && c == l.RawQuote {
				emit(i, len(r), TokenString)
				return spans, false, true
			}
			j = min(j+1, len(r))
			k := TokenString
			if l.Keyed && followedBy(r, j) {
				k = TokenKey
			}
			emit(i, j, k)
			i = j
		case unicode.IsDigit(c):
			j := i
			for j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '.' || r[j] == '_') {
				j++
			}
			emit(i, j, TokenNumber)
			i = j
		case unicode.IsLetter(c) || c == '_':
			j := i
			for j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '_' || strings.ContainsRune(l.WordChars, r[j])) {
				j++
			}
			if k, ok := l.Words[string(r[i:j])]; ok {
				emit(i, j, k)
			} else if l.Keyed && followedBy(r, j) {
				emit(i, j, TokenKey)
			}
			i = j
		default:
			i++
		}
	}
	if last < len(r) {
		spans = append(spans, Token{last, len(r), TokenPlain})
	}
	return spans, false, false
}

func lineComment(l Grammar, r []rune, i int) bool {
	for _, p := range l.LineComments {
		if hasAt(r, i, p) {
			return true
		}
	}
	return false
}

// syntaxColor is the colour of a kind of token under the current theme.
func (a *App) syntaxColor(k TokenKind, text RGBA) RGBA {
	th := &a.theme
	if k == TokenPlain {
		return text
	}
	if th.HighContrast {
		switch k {
		case TokenKeyword:
			return th.Accent
		case TokenString, TokenType:
			return th.Faint
		case TokenComment:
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
	set := func(c, d, l RGBA) RGBA {
		if c.A != 0 {
			return c
		}
		return pick(d, l)
	}
	switch k {
	case TokenKeyword:
		return set(th.SynKeyword, RGBA{197, 134, 192, 255}, RGBA{150, 40, 160, 255})
	case TokenType:
		return set(th.SynType, RGBA{86, 182, 194, 255}, RGBA{0, 120, 130, 255})
	case TokenString:
		return set(th.SynString, RGBA{143, 200, 120, 255}, RGBA{30, 130, 50, 255})
	case TokenNumber:
		return set(th.SynNumber, RGBA{209, 154, 102, 255}, RGBA{180, 90, 0, 255})
	case TokenComment:
		return th.Faint
	case TokenKey:
		return th.Accent
	}
	return text
}

// drawSpans draws a line of r, whose first shown rune is left, in colours.
// Runes no span covers are drawn in text.
func (a *App) drawSpans(r []rune, spans []Token, left int, tx, ly, cw int32, text RGBA) {
	at := left // the first rune not yet drawn
	draw := func(to int, col RGBA) {
		if to > at {
			a.monoText(string(r[at:to]), tx+cw*int32(at-left), ly, col)
			at = to
		}
	}
	for _, s := range spans {
		draw(min(s.From, len(r)), text)
		draw(min(s.To, len(r)), a.syntaxColor(s.Kind, text))
	}
	draw(len(r), text)
}
