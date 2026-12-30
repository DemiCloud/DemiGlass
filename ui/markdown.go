package ui

import "strings"

// markdownHighlight colours Markdown: headings, quotes, list markers, inline
// and fenced code, and links.
func markdownHighlight(lines []string) [][]Token {
	out := make([][]Token, len(lines))
	fence := "" // what closes the fenced block we are in
	for i, s := range lines {
		r := []rune(s)
		body := strings.TrimLeft(s, " ")
		at := len(s) - len(body) // indent; spaces, so bytes are runes
		all := func(k TokenKind) { out[i] = []Token{{0, len(r), k}} }
		switch {
		case fence != "":
			all(TokenString)
			if strings.HasPrefix(body, fence) && strings.Trim(body, fence[:1]+" ") == "" {
				fence = ""
			}
		case strings.HasPrefix(body, "```"), strings.HasPrefix(body, "~~~"):
			all(TokenString)
			fence = body[:len(body)-len(strings.TrimLeft(body, body[:1]))]
		case strings.HasPrefix(strings.TrimLeft(body, "#"), " ") && body[0] == '#':
			all(TokenKeyword)
		case strings.HasPrefix(body, ">"):
			all(TokenComment)
		default:
			from := 0
			if n := listMarker(body); n > 0 {
				out[i] = append(out[i], Token{at, at + n, TokenKey})
				from = at + n
			}
			out[i] = markdownInline(out[i], r, from)
		}
	}
	return out
}

// listMarker is the length of the bullet or number that starts s, or 0.
func listMarker(s string) int {
	n := len(s) - len(strings.TrimLeft(s, "0123456789"))
	switch {
	case n > 0 && n < len(s) && (s[n] == '.' || s[n] == ')'):
		n++
	case n == 0 && s != "" && strings.ContainsRune("-*+", rune(s[0])):
		n = 1
	default:
		return 0
	}
	if n < len(s) && s[n] != ' ' {
		return 0
	}
	return n
}

// markdownInline adds the code spans and links of r, from rune i on.
func markdownInline(out []Token, r []rune, i int) []Token {
	find := func(from int, c rune) int {
		for j := from; j < len(r); j++ {
			if r[j] == c {
				return j
			}
		}
		return -1
	}
	for ; i < len(r); i++ {
		switch r[i] {
		case '\\':
			i++
		case '`':
			if e := find(i+1, '`'); e >= 0 {
				out = append(out, Token{i, e + 1, TokenString})
				i = e
			}
		case '[':
			e := find(i+1, ']')
			if e < 0 || e+1 >= len(r) || r[e+1] != '(' {
				continue
			}
			if end := find(e+2, ')'); end >= 0 {
				out = append(out, Token{i, e + 1, TokenKey}, Token{e + 1, end + 1, TokenType})
				i = end
			}
		}
	}
	return out
}
