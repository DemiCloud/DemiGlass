package ui

import "testing"

// bandDriver records the bands softBackend.present hands it.
type bandDriver struct {
	driver
	bands [][2]int
}

func (d *bandDriver) presentRGBA(buf []byte, w, h, stride int) {}
func (d *bandDriver) presentBand(buf []byte, w, h, stride, y0, y1 int) {
	d.bands = append(d.bands, [2]int{y0, y1})
}

func TestPresentBand(t *testing.T) {
	d := &bandDriver{}
	s := &softBackend{driver: d, softPainter: newSoftPainter()}
	s.resize(4, 10)
	px := func(y int) { s.buf[y*16] ^= 0xFF }
	check := func(name string, want ...[2]int) {
		t.Helper()
		if len(d.bands) != len(want) {
			t.Fatalf("%s: bands %v, want %v", name, d.bands, want)
		}
		for i := range want {
			if d.bands[i] != want[i] {
				t.Fatalf("%s: bands %v, want %v", name, d.bands, want)
			}
		}
	}
	s.present()
	check("first frame is whole", [2]int{0, 10})
	s.present()
	check("unchanged frame shows nothing", [2]int{0, 10})
	px(3)
	px(6)
	s.present()
	check("changed rows only", [2]int{0, 10}, [2]int{3, 7})
	s.present()
	check("changes are remembered", [2]int{0, 10}, [2]int{3, 7})
	s.resize(4, 12)
	s.present()
	check("resize shows all", [2]int{0, 10}, [2]int{3, 7}, [2]int{0, 12})
}
