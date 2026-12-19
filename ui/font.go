package ui

import (
	"fmt"
	"os"

	"golang.org/x/image/font/opentype"
)

// loadFont reads a TTF/OTF file; an empty path is no font and no error.
func loadFont(path string) (*opentype.Font, error) {
	if path == "" {
		return nil, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("font %q: %w", path, err)
	}
	f, err := opentype.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("font %q: %w", path, err)
	}
	return f, nil
}
