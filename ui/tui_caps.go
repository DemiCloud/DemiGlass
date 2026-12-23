package ui

import (
	"bytes"
	"os"
	"strconv"
	"strings"
)

// termCaps is what the terminal can do beyond text, filled once at TUI
// startup. Nerd Font glyphs cannot be detected and are not part of it.
type termCaps struct {
	Sixel     bool // DA1 lists attribute 4
	Kitty     bool // the Kitty graphics protocol answered a query
	CellW     int  // cell size in pixels, 0 when unknown
	CellH     int
	Truecolor bool
}

// probeQuery asks for the Kitty graphics protocol and the cell size, then for
// the primary device attributes. Nearly every terminal answers the last, so
// its reply marks the end of the answers: whatever has not answered by then is
// unsupported.
const probeQuery = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\" + "\x1b[16t" + "\x1b[c"

// parseProbeReplies reads the terminal's answers to probeQuery. done reports
// whether the DA1 reply, the last one, has arrived.
func parseProbeReplies(b []byte) (c termCaps, done bool) {
	for len(b) > 0 {
		i := bytes.IndexByte(b, 0x1b)
		if i < 0 || i+1 >= len(b) {
			break
		}
		b = b[i+1:]
		switch b[0] {
		case '_': // APC ... ST
			end := bytes.Index(b, []byte("\x1b\\"))
			if end < 0 {
				return c, done
			}
			body := string(b[1:end])
			if strings.HasPrefix(body, "G") && strings.Contains(body, "i=31") && strings.Contains(body, ";OK") {
				c.Kitty = true
			}
			b = b[end:]
		case '[': // CSI params final
			j := 1
			for j < len(b) && b[j] >= 0x20 && b[j] <= 0x3f {
				j++
			}
			if j >= len(b) {
				return c, done
			}
			params, final := string(b[1:j]), b[j]
			b = b[j:]
			switch {
			case final == 'c' && strings.HasPrefix(params, "?"):
				for _, a := range strings.Split(params[1:], ";") {
					if a == "4" {
						c.Sixel = true
					}
				}
				done = true
			case final == 't' && strings.HasPrefix(params, "6;"):
				f := strings.Split(params, ";")
				if len(f) == 3 {
					h, e1 := strconv.Atoi(f[1])
					w, e2 := strconv.Atoi(f[2])
					if e1 == nil && e2 == nil && h > 0 && w > 0 {
						c.CellH, c.CellW = h, w
					}
				}
			}
		}
	}
	return c, done
}

// capsFromEnv applies what the environment says and the user's overrides.
// DEMIGLASS_TUI_SIXEL, _KITTY and _TRUECOLOR accept 0 or 1 and win over
// detection.
func capsFromEnv(c termCaps, getenv func(string) string) termCaps {
	if ct := getenv("COLORTERM"); ct == "truecolor" || ct == "24bit" {
		c.Truecolor = true
	}
	over := func(name string, v *bool) {
		switch getenv(name) {
		case "1":
			*v = true
		case "0":
			*v = false
		}
	}
	over("DEMIGLASS_TUI_SIXEL", &c.Sixel)
	over("DEMIGLASS_TUI_KITTY", &c.Kitty)
	over("DEMIGLASS_TUI_TRUECOLOR", &c.Truecolor)
	return c
}

// canProbe reports whether the terminal can be queried safely: a multiplexer
// may swallow or misroute the replies.
func canProbe(getenv func(string) string) bool {
	return getenv("TMUX") == "" && getenv("STY") == "" &&
		getenv("DEMIGLASS_TUI_PROBE") != "0"
}

// detectTermCaps probes the terminal before the screen takes it over, then
// applies the environment.
func detectTermCaps() termCaps {
	var c termCaps
	if canProbe(os.Getenv) {
		c = probeTerminal()
	}
	return capsFromEnv(c, os.Getenv)
}
