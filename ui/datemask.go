package ui

import "strings"

// maskTok is one piece of a numeric date layout: a field of digits, or a
// literal separator byte.
type maskTok struct {
	width  int    // digits in the field; 0 for a literal
	lit    byte   // the separator, for a literal
	field  byte   // 'y', 'm' or 'd'
	padded bool   // the field is written with leading zeros
	tmpl   string // the ghost text of a field: YYYY, YY, MM, M, DD or D
}

// maskTokens splits a Go time layout into fields and separators. ok is false
// for layouts that are not purely numeric (month or day names, hours, ...),
// which are edited as free text.
func maskTokens(layout string) (toks []maskTok, ok bool) {
	for i := 0; i < len(layout); {
		rest := layout[i:]
		switch {
		case strings.HasPrefix(rest, "2006"):
			toks = append(toks, maskTok{4, 0, 'y', true, "YYYY"})
			i += 4
		case strings.HasPrefix(rest, "06"):
			toks = append(toks, maskTok{2, 0, 'y', true, "YY"})
			i += 2
		case strings.HasPrefix(rest, "01"):
			toks = append(toks, maskTok{2, 0, 'm', true, "MM"})
			i += 2
		case strings.HasPrefix(rest, "02"):
			toks = append(toks, maskTok{2, 0, 'd', true, "DD"})
			i += 2
		case rest[0] == '1':
			toks = append(toks, maskTok{2, 0, 'm', false, "M"})
			i++
		case rest[0] == '2':
			toks = append(toks, maskTok{2, 0, 'd', false, "D"})
			i++
		default:
			c := rest[0]
			if c >= 0x80 || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
				return nil, false
			}
			toks = append(toks, maskTok{lit: c})
			i++
		}
	}
	return toks, len(toks) > 0
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// maskScan reads buf, the text typed so far, against toks. i is the token
// that takes the next character (len(toks) when the text is full) and cnt
// the digits already in it. vals holds the digits of each field read, by
// token index, and done whether the field was ended.
func maskScan(toks []maskTok, buf string) (i, cnt int, vals []string, done []bool) {
	vals, done = make([]string, len(toks)), make([]bool, len(toks))
	p := 0
	for i, t := range toks {
		if p >= len(buf) {
			return i, 0, vals, done
		}
		if t.width == 0 {
			p++
			continue
		}
		s := p
		for p-s < t.width && p < len(buf) && isDigit(buf[p]) {
			p++
		}
		vals[i] = buf[s:p]
		if p >= len(buf) && (p-s < t.width || i == len(toks)-1) {
			done[i] = p-s == t.width
			return i, p - s, vals, done
		}
		done[i] = true
	}
	return len(toks), 0, vals, done
}

// maskGhost is the template text still to be typed after buf.
func maskGhost(toks []maskTok, buf string) string {
	i, cnt, _, _ := maskScan(toks, buf)
	var b strings.Builder
	for k := i; k < len(toks); k++ {
		t := toks[k]
		switch {
		case t.width == 0:
			b.WriteByte(t.lit)
		case k == i:
			b.WriteString(t.tmpl[min(cnt, len(t.tmpl)):])
		default:
			b.WriteString(t.tmpl)
		}
	}
	return b.String()
}

// maskBad reports whether the text typed so far cannot become a date: a
// finished month or day out of range.
func maskBad(toks []maskTok, buf string) bool {
	_, _, vals, done := maskScan(toks, buf)
	for k, t := range toks {
		if t.width == 0 || !done[k] || vals[k] == "" {
			continue
		}
		v := 0
		for _, c := range []byte(vals[k]) {
			v = v*10 + int(c-'0')
		}
		if t.field == 'm' && (v < 1 || v > 12) || t.field == 'd' && (v < 1 || v > 31) {
			return true
		}
	}
	return false
}

// appendLits adds the separators that follow token i.
func appendLits(toks []maskTok, buf string, i int) string {
	for k := i + 1; k < len(toks) && toks[k].width == 0; k++ {
		buf += string(toks[k].lit)
	}
	return buf
}

// maskDigit adds digit d to buf; digits past the template are dropped.
func maskDigit(toks []maskTok, buf string, d byte) string {
	for {
		i, cnt, _, _ := maskScan(toks, buf)
		if i >= len(toks) {
			return buf
		}
		t := toks[i]
		if t.width == 0 {
			buf += string(t.lit)
			continue
		}
		if cnt >= t.width {
			return buf
		}
		buf += string(d)
		full := cnt+1 == t.width ||
			!t.padded && cnt == 0 && (t.field == 'm' && d > '1' || t.field == 'd' && d > '3')
		if full {
			buf = appendLits(toks, buf, i)
		}
		return buf
	}
}

// maskSep handles a typed separator: it ends the field being typed, padding a
// two-digit one with a leading zero.
func maskSep(toks []maskTok, buf string) string {
	i, cnt, _, _ := maskScan(toks, buf)
	if i >= len(toks)-1 || toks[i].width == 0 || cnt == 0 || cnt >= toks[i].width {
		return buf
	}
	t := toks[i]
	if t.padded {
		if t.width != 2 {
			return buf
		}
		buf = buf[:len(buf)-1] + "0" + buf[len(buf)-1:]
	}
	return appendLits(toks, buf, i)
}

// maskBack removes the last digit typed, and the separators after it.
func maskBack(buf string) string {
	for buf != "" && !isDigit(buf[len(buf)-1]) {
		buf = buf[:len(buf)-1]
	}
	if buf != "" {
		buf = buf[:len(buf)-1]
	}
	return buf
}

// isMaskSep reports whether r is taken as a separator typed in a layout.
func isMaskSep(toks []maskTok, r rune) bool {
	if r >= 0x80 {
		return false
	}
	if r == '/' || r == '.' || r == '-' {
		return true
	}
	for _, t := range toks {
		if t.width == 0 && rune(t.lit) == r {
			return true
		}
	}
	return false
}

// dateRun is a piece of the text a DatePicker shows: what was typed or the
// date, or the ghost of the format still to be typed.
type dateRun struct {
	Text  string
	Ghost bool
}

// runs is what the box shows, left to right. A numeric format shows its
// template (YYYY-MM-DD) behind the text: whole when the box is empty, and the
// unfilled rest while typing.
func (dp *DatePicker) runs() []dateRun {
	typed := ""
	if dp.editing {
		typed = dp.buf
	} else if dp.bad != "" {
		typed = dp.bad
	} else if !dp.Value.IsZero() {
		typed = dp.Value.Format(dp.layout())
	}
	var rs []dateRun
	if typed != "" {
		rs = append(rs, dateRun{typed, false})
	}
	toks, masked := maskTokens(dp.layout())
	if masked && (dp.editing && !(dp.fresh && dp.buf != "") || !dp.editing && dp.Value.IsZero() && dp.bad == "") {
		if g := maskGhost(toks, typed); g != "" {
			rs = append(rs, dateRun{g, true})
		}
	}
	return rs
}
