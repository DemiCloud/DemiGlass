package ui

import (
	"errors"

	qrcode "github.com/skip2/go-qrcode"
)

// ErrQRTooLong is QR.Err's answer when Text does not fit in a QR code.
var ErrQRTooLong = errors.New("ui: text too long for a QR code")

// QRLevel is how much damage a QR code survives; more costs a bigger code.
type QRLevel int

// Error correction levels. The zero value, QRLow, makes the smallest code,
// which suits a screen: nothing scratches it.
const (
	QRLow     QRLevel = iota // about 7% recoverable
	QRMedium                 // 15%
	QRHigh                   // 25%
	QRHighest                // 30%
)

// QR draws a QR code for Text: black modules on a white background with a
// quiet zone, whatever the theme, so a phone can scan it. Keep one in your
// state and call Size and Draw each frame; the code is encoded again only
// when Text or Level changes.
//
// In a window each module is Module logical pixels square. In a terminal a
// module is one column wide and half a row high, drawn with half-block
// characters.
//
// Text is often a secret (a reset link): QR never logs it, Err never
// contains it, and formatting a QR with fmt prints no Text.
type QR struct {
	Text   string
	Level  QRLevel // QRLow if zero
	Module int32   // logical pixels per module in a window; 4 if zero
	Quiet  int     // modules of white around the code; 4 (the standard) if zero

	enc  string // the Text and Level bm was made from
	lvl  QRLevel
	done bool
	bm   [][]bool // true is dark; no quiet zone
	err  error
}

// String hides Text.
func (q QR) String() string { return "ui.QR{…}" }

// GoString hides Text.
func (q QR) GoString() string { return "ui.QR{…}" }

func (q *QR) encode() {
	if q.done && q.enc == q.Text && q.lvl == q.Level {
		return
	}
	q.enc, q.lvl, q.done, q.bm, q.err = q.Text, q.Level, true, nil, nil
	if q.Text == "" {
		return
	}
	lv := qrcode.Low
	switch q.Level {
	case QRMedium:
		lv = qrcode.Medium
	case QRHigh:
		lv = qrcode.High
	case QRHighest:
		lv = qrcode.Highest
	}
	code, err := qrcode.New(q.Text, lv)
	if err != nil { // the library's error is only "too long"; do not pass on anything else of it
		q.err = ErrQRTooLong
		return
	}
	code.DisableBorder = true
	q.bm = code.Bitmap()
}

// Err reports why there is no code: ErrQRTooLong if Text cannot be encoded,
// nil if it can or is empty.
func (q *QR) Err() error {
	q.encode()
	return q.err
}

func (q *QR) quiet() int {
	if q.Quiet <= 0 {
		return 4
	}
	return q.Quiet
}

// Size is the size in pixels Draw needs on c, the quiet zone included; zero
// if there is no code (Text empty or too long). In a terminal the size is
// whole cells.
func (q *QR) Size(c *Canvas) Size {
	q.encode()
	if q.bm == nil {
		return Size{}
	}
	n := int32(len(q.bm) + 2*q.quiet())
	if c.a.rd.cell {
		return Size{n * cellW, (n + 1) / 2 * cellH}
	}
	m := q.Module
	if m <= 0 {
		m = 4
	}
	m = c.Px(float64(m))
	return Size{n * m, n * m}
}

// Draw draws the code centred in r and reports whether it did. When r is too
// small, or there is no code, it draws nothing and reports false: a clipped
// code cannot be scanned, so show the text some other way (or not at all).
func (q *QR) Draw(c *Canvas, r Rect) bool {
	s := q.Size(c)
	if s.W == 0 || s.W > r.W || s.H > r.H {
		return false
	}
	x, y := r.X+(r.W-s.W)/2, r.Y+(r.H-s.H)/2
	rn := &c.a.rd
	if rn.cell {
		x, y = x/cellW*cellW, y/cellH*cellH
	}
	white, black := RGBA{255, 255, 255, 255}, RGBA{0, 0, 0, 255}
	c.Fill(Rect{x, y, s.W, s.H}, white)
	qz, n := q.quiet(), len(q.bm)
	dark := func(i, j int) bool { // module column i, row j, in the code
		return i >= 0 && j >= 0 && i < n && j < n && q.bm[j][i]
	}
	if rn.cell {
		// Each cell holds two modules, one above the other: the lower is the
		// background, the upper the "▀" in front of it.
		for cy := 0; cy < int(s.H/cellH); cy++ {
			for cx := 0; cx < int(s.W/cellW); cx++ {
				top, bot := dark(cx-qz, 2*cy-qz), dark(cx-qz, 2*cy+1-qz)
				if !top && !bot {
					continue
				}
				px, py := x+int32(cx)*cellW, y+int32(cy)*cellH
				switch {
				case top && bot:
					c.Fill(Rect{px, py, cellW, cellH}, black)
				case top:
					rn.text("▀", px, py, 14, false, black) // not c.Text: no accessible node per glyph
				default:
					c.Fill(Rect{px, py, cellW, cellH}, black)
					rn.text("▀", px, py, 14, false, white)
				}
			}
		}
		return true
	}
	m := s.W / int32(n+2*qz)
	for j := range n { // a run of dark modules is one fill
		for i := 0; i < n; i++ {
			if !q.bm[j][i] {
				continue
			}
			k := i
			for k+1 < n && q.bm[j][k+1] {
				k++
			}
			c.Fill(Rect{x + int32(i+qz)*m, y + int32(j+qz)*m, int32(k-i+1) * m, m}, black)
			i = k
		}
	}
	return true
}
