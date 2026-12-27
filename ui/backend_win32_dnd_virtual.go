//go:build windows

package ui

import (
	"encoding/base64"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Virtual files: a browser dragging an image offers no path, but a
// FileGroupDescriptorW plus the bytes of each file (FileContents), and the
// page's markup as "HTML Format". The drop saves them to a temporary folder and
// hands the paths over like any other dropped file.

var cfHTML = registerFormat("HTML Format")

const (
	descSize     = 592 // sizeof FILEDESCRIPTORW
	descNameOff  = 72  // offset of cFileName
	descSizeOff  = 64  // offset of nFileSizeHigh, then nFileSizeLow
	descNameMax  = 260
	htmlImageIdx = -2 // a vfile whose bytes came from the markup
)

// vfile is one virtual file offered by a drag.
type vfile struct {
	index int32 // FileContents index, or htmlImageIdx
	name  string
	size  int
	data  []byte // htmlImageIdx only
}

// virtualFiles lists the files a drag offers without a path. Shortcut files
// (.url) are left out: a dragged link is text, not a file.
func virtualFiles(obj uintptr) []vfile {
	var out []vfile
	if cfFileDesc != 0 && cfFileContents != 0 {
		if m, ok := dataGet(obj, cfFileDesc); ok {
			if p := call(pGlobalLock, m.h); p != 0 {
				n := int(*(*uint32)(comPtr(p)))
				if n > 0 && uintptr(n)*descSize+4 <= call(pGlobalSize, m.h) {
					for i := 0; i < n; i++ {
						d := p + 4 + uintptr(i)*descSize
						name := windows.UTF16ToString(unsafe.Slice((*uint16)(comPtr(d+descNameOff)), descNameMax))
						if strings.EqualFold(filepath.Ext(name), ".url") {
							continue
						}
						hi, lo := *(*uint32)(comPtr(d + descSizeOff)), *(*uint32)(comPtr(d + descSizeOff + 4))
						out = append(out, vfile{index: int32(i), name: name, size: int(uint64(hi)<<32 | uint64(lo))})
					}
				}
				call(pGlobalUnlock, m.h)
			}
			call(pReleaseStgMedium, uintptr(unsafe.Pointer(&m)))
		}
	}
	if len(out) == 0 {
		if v, ok := htmlDataImage(obj); ok {
			out = append(out, v)
		}
	}
	return out
}

var imgSrc = regexp.MustCompile(`(?is)<img\b[^>]*?\bsrc\s*=\s*["']([^"']+)["']`)

// htmlDataImage finds an <img> with a data: URI in the dragged markup: the
// image itself, for a page that inlines its thumbnails.
func htmlDataImage(obj uintptr) (vfile, bool) {
	if cfHTML == 0 {
		return vfile{}, false
	}
	m, ok := dataGet(obj, cfHTML)
	if !ok {
		return vfile{}, false
	}
	var html string
	if p := call(pGlobalLock, m.h); p != 0 {
		n := call(pGlobalSize, m.h)
		html = string(unsafe.Slice((*byte)(comPtr(p)), n))
		call(pGlobalUnlock, m.h)
	}
	call(pReleaseStgMedium, uintptr(unsafe.Pointer(&m)))
	for _, sm := range imgSrc.FindAllStringSubmatch(html, -1) {
		if v, ok := dataURI(sm[1]); ok {
			return v, true
		}
	}
	return vfile{}, false
}

// dataURI decodes an image data: URI.
func dataURI(s string) (vfile, bool) {
	s = strings.ReplaceAll(s, "&amp;", "&")
	head, body, ok := strings.Cut(s, ",")
	if !ok || !strings.HasPrefix(head, "data:image/") {
		return vfile{}, false
	}
	mt, _, _ := strings.Cut(strings.TrimPrefix(head, "data:"), ";")
	var b []byte
	if strings.HasSuffix(head, ";base64") {
		var err error
		if b, err = base64.StdEncoding.DecodeString(body); err != nil {
			return vfile{}, false
		}
	} else {
		u, err := url.PathUnescape(body)
		if err != nil {
			return vfile{}, false
		}
		b = []byte(u)
	}
	ext := ".img"
	switch mt {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png", "image/gif", "image/webp", "image/bmp":
		ext = "." + strings.TrimPrefix(mt, "image/")
	default:
		if e, _ := mime.ExtensionsByType(mt); len(e) > 0 {
			ext = e[0]
		}
	}
	return vfile{index: htmlImageIdx, name: "image" + ext, size: len(b), data: b}, len(b) > 0
}

// fileBytes reads the contents of virtual file v.
func fileBytes(obj uintptr, v vfile) []byte {
	if v.index == htmlImageIdx {
		return v.data
	}
	m, ok := dataGetAt(obj, cfFileContents, v.index, tymedHGlobal|tymedIStream)
	if !ok {
		return nil
	}
	defer call(pReleaseStgMedium, uintptr(unsafe.Pointer(&m)))
	switch m.tymed {
	case tymedHGlobal:
		p := call(pGlobalLock, m.h)
		if p == 0 {
			return nil
		}
		defer call(pGlobalUnlock, m.h)
		n := int(call(pGlobalSize, m.h))
		if v.size > 0 && v.size <= n {
			n = v.size
		}
		return append([]byte(nil), unsafe.Slice((*byte)(comPtr(p)), n)...)
	case tymedIStream:
		var out []byte
		buf := make([]byte, 64<<10)
		got := new(uint32)
		dataSink = [2]any{buf, got} // heap blocks for the callee
		for {
			*got = 0
			r := vcall(m.h, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(got))) // IStream.Read
			out = append(out, buf[:*got]...)
			if *got == 0 || int32(r) < 0 {
				return out
			}
		}
	}
	return nil
}

// saveVirtual writes the drag's virtual files to a folder that lives as long as
// the window, and returns their paths.
func (o *dropObj) saveVirtual(obj uintptr) []string {
	vs := virtualFiles(obj)
	if len(vs) == 0 {
		return nil
	}
	dir, err := os.MkdirTemp("", "demiglass-drop-")
	if err != nil {
		return nil
	}
	o.tmps = append(o.tmps, dir)
	var paths []string
	for _, v := range vs {
		b := fileBytes(obj, v)
		if len(b) == 0 {
			continue
		}
		name := filepath.Base(strings.ReplaceAll(v.name, "/", `\`))
		if name == "." || name == `\` || name == "" {
			name = "file"
		}
		p := filepath.Join(dir, name)
		if os.WriteFile(p, b, 0o600) == nil {
			paths = append(paths, p)
		}
	}
	return paths
}
