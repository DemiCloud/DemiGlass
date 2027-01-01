package ui

import (
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"
)

const qrSecret = "https://example.com/reset?token=s3cr3t-token-do-not-leak-0123456789abcdef0123456789abcdef"

// qrRoot draws q in the whole window and records whether it fitted.
type qrRoot struct {
	q      *QR
	drawn  bool
	size   Size
	region Rect
}

func (v *qrRoot) Draw(c *Canvas, r Rect) {
	v.size = v.q.Size(c)
	v.region = r
	v.drawn = v.q.Draw(c, r)
}
func (v *qrRoot) Event(Event) bool { return false }

func TestQREncodeAndErrors(t *testing.T) {
	q := &QR{Text: qrSecret}
	if err := q.Err(); err != nil || len(q.bm) < 21 {
		t.Fatalf("encode: err %v, %d modules", err, len(q.bm))
	}
	if len(q.bm) != len(q.bm[0]) {
		t.Fatal("code is not square")
	}
	q.Text = ""
	if q.Err() != nil || q.bm != nil {
		t.Fatal("empty text should be no code and no error")
	}
	q.Text = strings.Repeat("x", 8000)
	err := q.Err()
	if !errors.Is(err, ErrQRTooLong) || q.bm != nil {
		t.Fatalf("too long: err %v", err)
	}
	q.Text = qrSecret + strings.Repeat("y", 8000)
	if err := q.Err(); err == nil || strings.Contains(err.Error(), "s3cr3t") {
		t.Fatalf("error leaks the text: %v", err)
	}
	q.Text = qrSecret
	if q.Err() != nil || q.bm == nil {
		t.Fatal("did not recover after a too-long text")
	}
	n := len(q.bm)
	q.Level = QRHighest
	if err := q.Err(); err != nil || len(q.bm) <= n {
		t.Fatalf("highest level should need a bigger code: %d vs %d", len(q.bm), n)
	}
}

func TestQRDoesNotFormatText(t *testing.T) {
	q := QR{Text: qrSecret}
	for _, s := range []string{fmt.Sprintf("%v", q), fmt.Sprintf("%+v", q), fmt.Sprintf("%#v", q), fmt.Sprintf("%v", &q), fmt.Sprintf("%#v", &q), fmt.Sprint(q)} {
		if strings.Contains(s, "s3cr3t") || strings.Contains(s, "example.com") {
			t.Fatalf("formatting leaks the text: %s", s)
		}
	}
}

func TestQRWindowPixels(t *testing.T) {
	q := &QR{Text: qrSecret}
	root := &qrRoot{q: q}
	s := NewSim(Config{Root: root, Theme: tuiPtr(DarkTheme())}, 400, 400) // a dark theme: the code must stay black on white
	if !root.drawn || root.size.W != root.size.H || root.size.W == 0 {
		t.Fatalf("not drawn: %+v", root.size)
	}
	img := s.Image()
	n := int32(len(q.bm))
	m := root.size.W / (n + 8)
	x0 := (root.region.W - root.size.W) / 2
	y0 := (root.region.H - root.size.H) / 2
	at := func(mx, my int32) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(int(x0+(4+mx)*m+m/2), int(y0+(4+my)*m+m/2))).(color.NRGBA)
	}
	black, white := color.NRGBA{0, 0, 0, 255}, color.NRGBA{255, 255, 255, 255}
	for j := range n {
		for i := range n {
			want := white
			if q.bm[j][i] {
				want = black
			}
			if got := at(i, j); got != want {
				t.Fatalf("module %d,%d: got %v want %v", i, j, got, want)
			}
		}
	}
	if got := at(-2, -2); got != white {
		t.Fatalf("quiet zone is %v, not white", got)
	}
	if !q.bm[0][0] {
		t.Fatal("the top left finder pattern should be dark")
	}
}

func TestQRWindowTooSmallDrawsNothing(t *testing.T) {
	root := &qrRoot{q: &QR{Text: qrSecret}}
	s := NewSim(Config{Root: root}, 120, 120)
	if root.drawn {
		t.Fatal("drew a code into a region too small for it")
	}
	_ = s
}

func TestQRCellHalfBlocks(t *testing.T) {
	q := &QR{Text: qrSecret}
	root := &qrRoot{q: q}
	s := NewCellSim(Config{Root: root}, 70, 40)
	if !root.drawn {
		t.Fatalf("not drawn into 70x40: size %+v region %+v", root.size, root.region)
	}
	n := len(q.bm) + 8
	if int(root.size.W) != n*cellW || int(root.size.H) != (n+1)/2*cellH {
		t.Fatalf("size %+v for %d modules", root.size, n)
	}
	g := s.Grid()
	if !strings.ContainsAny(g, "▀") {
		t.Fatalf("no half blocks:\n%s", g)
	}
	if strings.Contains(g, "s3cr3t") {
		t.Fatal("grid shows the text")
	}
}

func TestQRCellTooSmallDrawsNothing(t *testing.T) {
	root := &qrRoot{q: &QR{Text: qrSecret}}
	s := NewCellSim(Config{Root: root}, 80, 12)
	if root.drawn {
		t.Fatalf("drew a code that does not fit: size %+v region %+v", root.size, root.region)
	}
	if strings.ContainsAny(s.Grid(), "▀█") {
		t.Fatalf("something was drawn:\n%s", s.Grid())
	}
}
