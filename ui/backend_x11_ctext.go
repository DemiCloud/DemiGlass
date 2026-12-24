//go:build linux

package ui

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// Input method servers send text as COMPOUND_TEXT (ICCCM 6): ISO 2022 with
// character sets announced by escape sequences. ctextDecode reads the sets
// that real servers use: ASCII, the ISO 8859 right halves, JIS X 0201 kana,
// GB 2312, JIS X 0208, KS C 5601 and the UTF-8 extension. Anything it does
// not know is dropped.

// ctextSet is a character set designated into G0 or G1.
type ctextSet struct {
	dec   *encoding.Decoder // for a double-byte set: the EUC decoder; for a single-byte one: its table
	wide  bool              // 94x94
	kana  bool              // JIS X 0201 katakana
	ascii bool
}

var ctextASCII = ctextSet{ascii: true}

// ctext96 maps the final byte of ESC - F to an ISO 8859 part.
var ctext96 = map[byte]*charmap.Charmap{
	'A': charmap.ISO8859_1, 'B': charmap.ISO8859_2, 'C': charmap.ISO8859_3, 'D': charmap.ISO8859_4,
	'F': charmap.ISO8859_7, 'G': charmap.ISO8859_6, 'H': charmap.ISO8859_8, 'L': charmap.ISO8859_5,
	'M': charmap.ISO8859_9, 'V': charmap.ISO8859_10, 'Y': charmap.ISO8859_13,
	'_': charmap.ISO8859_14, 'b': charmap.ISO8859_15,
}

func ctextDecode(s []byte) string {
	var out strings.Builder
	g0, g1 := ctextASCII, ctextSet{dec: charmap.ISO8859_1.NewDecoder()}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == 0x1b: // ESC: a designation, or the UTF-8 switch
			if i+2 < len(s) && s[i+1] == '%' && s[i+2] == 'G' {
				j := i + 3
				end := len(s)
				for k := j; k+2 < len(s); k++ {
					if s[k] == 0x1b && s[k+1] == '%' && s[k+2] == '@' {
						end = k
						break
					}
				}
				out.WriteString(strings.ToValidUTF8(string(s[j:end]), "\uFFFD"))
				if end < len(s) {
					end += 3
				}
				i = end
				continue
			}
			n, set, g := ctextDesignate(s[i:])
			if n == 0 {
				i++
				continue
			}
			if g == 0 {
				g0 = set
			} else {
				g1 = set
			}
			i += n
		case c < 0x80 && !g0.wide:
			out.WriteByte(c)
			i++
		case c < 0x80: // a 94x94 set in G0
			if c <= 0x20 || c == 0x7f || i+1 >= len(s) {
				out.WriteByte(c)
				i++
				break
			}
			out.WriteString(ctextPair(g0, c|0x80, s[i+1]|0x80))
			i += 2
		case c < 0xa0: // C1: skip
			i++
		case g1.wide:
			if i+1 >= len(s) {
				return out.String()
			}
			out.WriteString(ctextPair(g1, c, s[i+1]))
			i += 2
		case g1.kana:
			if c >= 0xa1 && c <= 0xdf {
				out.WriteRune(0xff61 + rune(c-0xa1))
			}
			i++
		case g1.dec != nil:
			r, _ := g1.dec.Bytes([]byte{c})
			out.Write(r)
			i++
		default:
			i++
		}
	}
	return out.String()
}

// ctextPair decodes the two GR bytes of a 94x94 character.
func ctextPair(set ctextSet, a, b byte) string {
	r, err := set.dec.Bytes([]byte{a, b})
	if err != nil {
		return "\uFFFD"
	}
	return string(r)
}

// ctextDesignate reads one designation at the start of s: its length, the
// set, and the register (0 or 1) it goes into. A length of 0 means unknown.
func ctextDesignate(s []byte) (int, ctextSet, int) {
	if len(s) < 3 {
		return 0, ctextSet{}, 0
	}
	switch s[1] {
	case '(', ')': // 94 characters: ASCII, JIS Roman, JIS X 0201 kana
		g := int(s[1] - '(')
		switch s[2] {
		case 'B', 'J':
			return 3, ctextASCII, g
		case 'I':
			return 3, ctextSet{kana: true}, g
		}
	case '-': // 96 characters: an ISO 8859 right half
		if m := ctext96[s[2]]; m != nil {
			return 3, ctextSet{dec: m.NewDecoder()}, 1
		}
	case '$': // 94x94: ESC $ F (G0), ESC $ ( F, ESC $ ) F
		g, f, n := 0, s[2], 3
		if (s[2] == '(' || s[2] == ')') && len(s) >= 4 {
			g, f, n = int(s[2]-'('), s[3], 4
		}
		var d *encoding.Decoder
		switch f {
		case 'A':
			d = simplifiedchinese.GBK.NewDecoder()
		case 'B':
			d = japanese.EUCJP.NewDecoder()
		case 'C':
			d = korean.EUCKR.NewDecoder()
		default:
			return 0, ctextSet{}, 0
		}
		return n, ctextSet{dec: d, wide: true}, g
	}
	return 0, ctextSet{}, 0
}

// ximString decodes a string an input method server sent, in the encoding
// negotiated with it.
func ximString(b []byte, utf8Enc bool) string {
	if utf8Enc {
		if utf8.Valid(b) {
			return string(b)
		}
		return strings.ToValidUTF8(string(b), "\uFFFD")
	}
	return ctextDecode(b)
}
