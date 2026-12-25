package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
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
		defer f.Close()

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
	defer goldenFile.Close()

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
	defer f.Close()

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
