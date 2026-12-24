//go:build linux

package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// The Compose key and dead keys read their sequences from the user's
// ~/.XCompose and the system Compose file of the locale (the files X's input
// methods and GTK read), so any sequence of any length works. Without such a
// file the small built-in table in backend_x11_compose.go stands in.

// composeNode is one step of the sequence trie.
type composeNode struct {
	next map[uint32]*composeNode
	out  string // the text, when a sequence ends here
	end  bool
}

// composeTrie is the sequences read from the Compose files, nil if none.
var (
	composeTrie     *composeNode
	composeTrieOnce sync.Once
)

// loadedCompose reads the Compose files once.
func loadedCompose() *composeNode {
	composeTrieOnce.Do(func() {
		root := &composeNode{}
		n := 0
		home, _ := os.UserHomeDir()
		if home != "" {
			n += root.load(filepath.Join(home, ".XCompose"), home, 0)
		}
		if n == 0 || home == "" {
			for _, p := range systemComposeFiles() {
				if k := root.load(p, home, 0); k > 0 {
					n += k
					break
				}
			}
		}
		if n > 0 {
			composeTrie = root
		}
	})
	return composeTrie
}

// systemComposeFiles are the system Compose files to try, most specific first.
func systemComposeFiles() []string {
	loc := ""
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			loc = v
			break
		}
	}
	var names []string
	if loc != "" && loc != "C" && loc != "POSIX" {
		base, _, _ := strings.Cut(loc, "@")
		lang, _, _ := strings.Cut(base, ".")
		names = append(names, lang+".UTF-8")
		if l, _, ok := strings.Cut(lang, "_"); ok {
			names = append(names, l+".UTF-8")
		}
	}
	names = append(names, "en_US.UTF-8")
	var out []string
	for _, dir := range []string{"/usr/share/X11/locale", "/usr/local/share/X11/locale", "/usr/X11R6/lib/X11/locale"} {
		for _, n := range names {
			out = append(out, filepath.Join(dir, n, "Compose"))
		}
	}
	return out
}

// load adds the sequences of a Compose file and reports how many it added.
// Lines that need a modifier, "!" or "~" are skipped.
func (root *composeNode) load(path, home string, depth int) int {
	data, err := os.ReadFile(path)
	if err != nil || depth > 4 {
		return 0
	}
	count := 0
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "include"); ok {
			inc := strings.Trim(strings.TrimSpace(rest), `"`)
			switch {
			case strings.HasPrefix(inc, "%H/"):
				count += root.load(filepath.Join(home, inc[3:]), home, depth+1)
			case strings.HasPrefix(inc, "/"):
				count += root.load(inc, home, depth+1)
			case inc == "%L": // the locale's file: what a missing user file falls back to
				for _, p := range systemComposeFiles() {
					if k := root.load(p, home, depth+1); k > 0 {
						count += k
						break
					}
				}
			}
			continue
		}
		keys, text, ok := parseComposeLine(line)
		if !ok {
			continue
		}
		root.add(keys, text)
		count++
	}
	return count
}

// parseComposeLine reads `<Multi_key> <a> <e> : "æ" ae`.
func parseComposeLine(line string) ([]uint32, string, bool) {
	if line == "" || line[0] == '#' {
		return nil, "", false
	}
	lhs, rhs, ok := strings.Cut(line, ":")
	if !ok {
		return nil, "", false
	}
	var keys []uint32
	for _, f := range strings.Fields(lhs) {
		if len(f) < 3 || f[0] != '<' || f[len(f)-1] != '>' {
			return nil, "", false
		}
		ks := keysymByName(f[1 : len(f)-1])
		if ks == 0 {
			return nil, "", false
		}
		keys = append(keys, ks)
	}
	rhs = strings.TrimSpace(rhs)
	if len(keys) < 2 || len(rhs) < 2 || rhs[0] != '"' {
		return nil, "", false
	}
	var sb strings.Builder
	for i := 1; i < len(rhs); i++ {
		c := rhs[i]
		switch {
		case c == '"':
			return keys, sb.String(), sb.Len() > 0
		case c == '\\' && i+1 < len(rhs):
			i++
			if rhs[i] >= '0' && rhs[i] <= '7' {
				j := i
				for j < len(rhs) && j < i+3 && rhs[j] >= '0' && rhs[j] <= '7' {
					j++
				}
				v, _ := strconv.ParseUint(rhs[i:j], 8, 8)
				sb.WriteByte(byte(v))
				i = j - 1
			} else {
				sb.WriteByte(rhs[i])
			}
		default:
			sb.WriteByte(c)
		}
	}
	return nil, "", false
}

// add stores a sequence; a later line replaces an earlier one.
func (n *composeNode) add(keys []uint32, text string) {
	for _, k := range keys {
		if n.next == nil {
			n.next = map[uint32]*composeNode{}
		}
		c := n.next[k]
		if c == nil {
			c = &composeNode{}
			n.next[k] = c
		}
		n = c
	}
	n.out, n.end = text, true
}

// step is the node after key k, or nil.
func (n *composeNode) step(k uint32) *composeNode { return n.next[k] }
