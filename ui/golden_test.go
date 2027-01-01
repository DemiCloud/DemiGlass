package ui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func checkGolden(t *testing.T, name string, img image.Image) {
	t.Helper()

	// Create the path for the golden file
	goldenPath := filepath.Join("testdata", "golden", name+".png")

	// Check if we should update golden files
	updateGolden := os.Getenv("DEMIGLASS_UPDATE_GOLDEN") != ""

	if updateGolden {
		// Create directory if it doesn't exist
		err := os.MkdirAll(filepath.Dir(goldenPath), 0755)
		if err != nil {
			t.Fatalf("Failed to create directory for golden file: %v", err)
		}

		// Write the golden file
		f, err := os.Create(goldenPath)
		if err != nil {
			t.Fatalf("Failed to create golden file: %v", err)
		}
		defer func() { _ = f.Close() }()

		err = png.Encode(f, img)
		if err != nil {
			t.Fatalf("Failed to encode golden image: %v", err)
		}

		return
	}

	// Read the existing golden file
	goldenFile, err := os.Open(goldenPath)
	if err != nil {
		t.Fatalf("Failed to open golden file %s: %v. Set DEMIGLASS_UPDATE_GOLDEN to update golden files", goldenPath, err)
	}
	defer func() { _ = goldenFile.Close() }()

	goldenImg, err := png.Decode(goldenFile)
	if err != nil {
		t.Fatalf("Failed to decode golden image: %v", err)
	}

	// Compare the images
	if sameImage(img, goldenImg) {
		return
	}

	// Images are different, save the new frame for inspection
	gotPath := filepath.Join("testdata", "golden", name+".got.png")
	f, err := os.Create(gotPath)
	if err != nil {
		t.Fatalf("Failed to create got file: %v", err)
	}
	defer func() { _ = f.Close() }()

	err = png.Encode(f, img)
	if err != nil {
		t.Fatalf("Failed to encode got image: %v", err)
	}

	t.Errorf("Image %s does not match golden file. Saved new frame as %s", name, gotPath)
}

// sameImage compares two images for equality by comparing their bounds and pixel values
func sameImage(img1, img2 image.Image) bool {
	bounds1 := img1.Bounds()
	bounds2 := img2.Bounds()

	if !bounds1.Eq(bounds2) {
		return false
	}

	for y := bounds1.Min.Y; y < bounds1.Max.Y; y++ {
		for x := bounds1.Min.X; x < bounds1.Max.X; x++ {
			r1, g1, b1, a1 := img1.At(x, y).RGBA()
			r2, g2, b2, a2 := img2.At(x, y).RGBA()

			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				return false
			}
		}
	}

	return true
}

func TestGoldenControls(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 400, 300)
	defer s.Close()

	checkGolden(t, "controls", s.Image())
}

func TestGoldenControlsLarge(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 400, 300)
	defer s.Close()

	s.SetTextScale(1.5)

	checkGolden(t, "controls-large", s.Image())
}

// goldenView draws one widget group for a golden frame.
type goldenView struct{ draw func(c *Canvas, r Rect) }

func (v *goldenView) Draw(c *Canvas, r Rect) { v.draw(c, r) }
func (v *goldenView) Event(Event) bool       { return false }

func TestGoldenTable(t *testing.T) {
	names := []string{"alpha", "beta", "gamma", "delta"}
	tb := &Table{
		Columns: []Column{{Title: "Name", Width: 200}, {Title: "Size", Width: 120, Align: AlignRight}},
		Len:     func() int { return len(names) },
		Cell: func(r, c int) string {
			if c == 0 {
				return names[r]
			}
			return fmt.Sprint((r + 1) * 128)
		},
	}
	tb.SortBy(0, false)
	s := NewSim(Config{Root: &goldenView{func(c *Canvas, r Rect) { tb.Draw(c, Rect{10, 10, 360, 160}) }}}, 400, 200)
	defer s.Close()

	checkGolden(t, "table", s.Image())
}

func TestGoldenTree(t *testing.T) {
	tr := &Tree{Roots: []*TreeNode{
		{Text: "Open", Open: true, Children: []*TreeNode{{Text: "Leaf"}, {Text: "Other leaf"}}},
		{Text: "Shut", Children: []*TreeNode{{Text: "Hidden"}}},
	}}
	s := NewSim(Config{Root: &goldenView{func(c *Canvas, r Rect) { tr.Draw(c, Rect{10, 10, 240, 140}) }}}, 280, 170)
	defer s.Close()

	checkGolden(t, "tree", s.Image())
}

func TestGoldenDialogs(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 480, 320)
	defer s.Close()

	s.App().Confirm("Delete?", "This cannot be undone.", "", func() {})
	s.Frame()
	checkGolden(t, "dialog-confirm", s.Image())

	s.Key(scEscape)
	s.App().About(AboutInfo{Name: "Demo", Version: "v1.2.3", Description: "A demo app.", URL: "https://example.com"})
	s.Frame()
	checkGolden(t, "dialog-about", s.Image())
}

func TestGoldenTabs(t *testing.T) {
	tb := &Tabs{Titles: []string{"General", "Network", "Advanced"}, Selected: 1, Mark: true}
	s := NewSim(Config{Root: &goldenView{func(c *Canvas, r Rect) { tb.Draw(c, Rect{10, 10, 300, 100}) }}}, 320, 120)
	defer s.Close()

	checkGolden(t, "tabs", s.Image())
}

func TestGoldenMenu(t *testing.T) {
	s := NewSim(Config{Root: &a11yView{}}, 320, 240)
	defer s.Close()

	s.App().openItems(20, 20, []MenuItem{
		{Label: "New", Shortcut: "Ctrl+N"},
		{Label: "Open…", Shortcut: "Ctrl+O"},
		{Separator: true},
		{Label: "Word wrap", Checked: true},
		{Label: "Light", Radio: true, Checked: true},
		{Label: "Recent", Sub: []MenuItem{{Label: "a.txt"}}},
		{Label: "Quit", Disabled: true},
	}, nil)
	s.Frame()
	checkGolden(t, "menu", s.Image())
}

func TestGoldenDatePicker(t *testing.T) {
	s, dp, _ := newDateSim(day(2024, 2, 15))
	defer s.Close()

	// pin "today" so the ring around it is the same on every run
	pinned := time.Date(2024, 2, 8, 12, 0, 0, 0, time.Local)
	s.App().skew = time.Until(pinned)
	s.Click(dateArrowX, 20)
	if !dp.isOpen() {
		t.Fatal("calendar did not open")
	}
	checkGolden(t, "datepicker", s.Image())
}

func TestGoldenGraph(t *testing.T) {
	s, g := newGraphSim(8, 480, 320)
	defer s.Close()

	settle(s, g)
	checkGolden(t, "graph", s.Image())
}

func TestStatusSectionFill(t *testing.T) {
	red := RGBA{200, 30, 30, 255}
	bar := &StatusBar{Sections: []StatusSection{{Text: "a", Width: 100}, {Text: "PROD", Width: 100, Fill: red}}}
	s := NewSim(Config{Root: &goldenView{func(c *Canvas, r Rect) { bar.Draw(c, Rect{0, 0, 300, bar.Height(c)}) }}}, 300, 40)
	defer s.Close()

	img := s.Image()
	r, g, b, _ := img.At(105, 3).RGBA()
	if uint8(r>>8) != red.R || uint8(g>>8) != red.G || uint8(b>>8) != red.B {
		t.Fatalf("filled cell is %v %v %v, want %v", r>>8, g>>8, b>>8, red)
	}
	if r2, _, _, _ := img.At(5, 3).RGBA(); uint8(r2>>8) == red.R {
		t.Fatal("the unfilled cell took the colour")
	}
}

func TestGoldenTitleBarText(t *testing.T) {
	tb := &TitleBar{Text: "Production - idm.example.com"}
	s := NewSim(Config{Root: &goldenView{func(c *Canvas, r Rect) { tb.Draw(c, Rect{0, 0, 400, 32}) }}}, 400, 40)
	defer s.Close()

	checkGolden(t, "titlebar-text", s.Image())
}
