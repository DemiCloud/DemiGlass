package ui

import (
	"image"
	"testing"
)

func TestDragCarriesImage(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	d := &dragState{}
	d.addSource(dragSrc{r: Rect{0, 0, 50, 50}, fn: func() (DragData, bool) {
		return DragData{Text: "hello", Image: img}, true
	}})
	d.pressAt(10, 10, 0)
	if !d.moveTo(30, 10) {
		t.Fatal("drag did not start")
	}
	if d.data.Image != image.Image(img) {
		t.Fatal("the drag lost its image")
	}
	if d.data.kinds() != DropText {
		t.Fatalf("an image alone must not change what the drag carries: %v", d.data.kinds())
	}
}
