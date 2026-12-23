package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// pastedFiles reads text a terminal pasted when a file was dropped on it: the
// path, quoted or escaped as the terminal's shell would, or a file:// link,
// one or several. It returns the paths only if every one is absolute and
// exists, so ordinary pasted text is never taken for files.
func pastedFiles(text string) []string {
	var files []string
	for _, tok := range pathTokens(strings.TrimSpace(text)) {
		if u, ok := strings.CutPrefix(tok, "file://"); ok {
			p, err := url.PathUnescape(u)
			if err != nil {
				return nil
			}
			tok = strings.TrimPrefix(p, "localhost")
			if len(tok) > 2 && tok[0] == '/' && tok[2] == ':' { // file:///C:/dir
				tok = tok[1:]
			}
		}
		if !filepath.IsAbs(tok) {
			return nil
		}
		if _, err := os.Stat(tok); err != nil {
			return nil
		}
		files = append(files, tok)
	}
	return files
}

// pathTokens splits s on unquoted whitespace, undoing '...' and "..." quotes
// and backslash escapes (not on Windows paths, where a backslash separates).
func pathTokens(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	has := false
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, has = r, true
		case r == '\\' && i+1 < len(rs) && strings.ContainsRune(" \t'\"\\()&;$", rs[i+1]) && !(i >= 2 && rs[i-1] == ':'):
			i++
			cur.WriteRune(rs[i])
			has = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if has || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if quote != 0 {
		return nil
	}
	if has || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
