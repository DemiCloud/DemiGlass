package ui

import "testing"

// must fails the test on err.
func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// click clicks text, failing the test if it is not on screen.
func click(t testing.TB, s *Sim, text string) {
	t.Helper()
	must(t, s.ClickText(text))
}

// writePNG writes the last frame to path.
func writePNG(t testing.TB, s *Sim, path string) {
	t.Helper()
	must(t, s.PNG(path))
}
