//go:build darwin

package ui

import (
	"bytes"
	"image"
	"image/png"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

var _ imageClip = (*cocoa)(nil)

const pngType = "public.png"

// setClipboardImage puts img on the pasteboard as PNG.
func (d *cocoa) setClipboardImage(img image.Image) {
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return
	}
	b := buf.Bytes()
	data := d.send(d.class("NSData"), "dataWithBytes:length:", unsafe.Pointer(&b[0]), uint(len(b)))
	pb := d.pasteboard()
	d.send(pb, "clearContents")
	d.send(pb, "setData:forType:", data, d.str(pngType))
}

// clipboardImage is the pasteboard's PNG image, or nil if it holds none.
func (d *cocoa) clipboardImage() image.Image {
	data := d.send(d.pasteboard(), "dataForType:", d.str(pngType))
	if data == 0 {
		return nil
	}
	n := objc.Send[uint](data, d.sel("length"))
	p := objc.Send[uintptr](data, d.sel("bytes"))
	if n == 0 || p == 0 {
		return nil
	}
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&p)) // owned by the NSData
	img, err := png.Decode(bytes.NewReader(append([]byte(nil), unsafe.Slice((*byte)(ptr), n)...)))
	if err != nil {
		return nil
	}
	return img
}
