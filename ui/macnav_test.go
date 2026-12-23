package ui

import "testing"

func TestMacNav(t *testing.T) {
	for _, c := range []struct {
		goos        string
		sc          int32
		ctrl, alt   bool
		wsc         int32
		wctrl, walt bool
	}{
		{"darwin", scLeft, true, false, scHome, false, false},
		{"darwin", scRight, true, false, scEnd, false, false},
		{"darwin", scUp, true, false, scHome, true, false},
		{"darwin", scDown, true, false, scEnd, true, false},
		{"darwin", scLeft, false, true, scLeft, true, false},
		{"darwin", scBackspace, false, true, scBackspace, true, false},
		{"darwin", scLeft, false, false, scLeft, false, false},
		{"darwin", scA, true, false, scA, true, false},
		{"linux", scLeft, true, false, scLeft, true, false},
		{"windows", scLeft, false, true, scLeft, false, true},
	} {
		sc, ctrl, alt := macNav(c.goos, c.sc, c.ctrl, c.alt)
		if sc != c.wsc || ctrl != c.wctrl || alt != c.walt {
			t.Errorf("%s sc %d ctrl %v alt %v: got %d %v %v", c.goos, c.sc, c.ctrl, c.alt, sc, ctrl, alt)
		}
	}
}
