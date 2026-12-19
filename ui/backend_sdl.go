//go:build !nosdl

package ui

// The SDL2 backend: the only file of package ui that imports sdl.

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"runtime"
	"time"
	"unsafe"

	"github.com/DemiCloud/DemiGlass/dl"
	"github.com/DemiCloud/DemiGlass/sdl"
)

const (
	eventPost    = 0x8000 // SDL_USEREVENT: wakes the loop
	sdlMinimized = 0x40   // SDL_WINDOW_MINIMIZED
)

// sdlBackend implements driver and painter on SDL2's window and renderer.
type sdlBackend struct {
	lib      string // the SDL2 library; empty is the system's
	win, ren uintptr
	inited   bool
	frame    uintptr // streaming texture of presentRGBA
	fw, fh   int32
}

// newBackend is the one place the toolkit picks its backend; lib names the
// SDL2 library (Config.SDL). DEMIGLASS_BACKEND=win32 or x11 picks the
// platform's own backend. Else SDL's renderer paints unless DEMIGLASS_SOFT=1,
// which paints in software and has SDL only show the frame. Building with
// -tags nosdl leaves SDL out (see backend_nosdl.go).
func newBackend(lib string) backend {
	if osBackendName != "" && os.Getenv("DEMIGLASS_BACKEND") == osBackendName {
		return osBackend()
	}
	b := &sdlBackend{lib: lib}
	if os.Getenv("DEMIGLASS_SOFT") == "1" {
		return newSoftBackend(b)
	}
	return b
}

// displayDPI is the display's DPI over 96 on Windows, else 1.
func displayDPI(display int32) float64 {
	if runtime.GOOS == "windows" {
		var d, hd, vd float32
		if sdl.GetDisplayDPI(display, &d, &hd, &vd) == 0 && hd > 0 {
			return float64(hd) / 96
		}
	}
	return 1
}

func (b *sdlBackend) open(o windowOpts) (err error) {
	defer func() {
		if err != nil {
			b.close()
		}
	}()
	lib := b.lib
	if lib == "" {
		lib = "libSDL2-2.0.so.0"
		if runtime.GOOS == "windows" {
			lib = "SDL2.dll"
		}
	}
	h, err := dl.Open(lib)
	if err != nil {
		return err
	}
	if err := sdl.Load(h, dl.Sym); err != nil {
		return err
	}
	sdl.SetHint("SDL_WINDOWS_DPI_AWARENESS", "permonitorv2")
	sdl.SetHint("SDL_MOUSE_FOCUS_CLICKTHROUGH", "1")
	if sdl.Init(sdl.InitVideo|sdl.InitEvents) != 0 {
		return sdl.Error("SDL_Init")
	}
	b.inited = true

	dpi := displayDPI(0)
	flags := uint32(sdl.WindowHidden | sdl.WindowResizable | sdl.WindowAllowHighDPI)
	if o.borderless {
		flags |= sdl.WindowBorderless
	}
	win := sdl.CreateWindow(o.title, sdl.WindowPosCentered, sdl.WindowPosCentered,
		int32(float64(o.size.W)*dpi), int32(float64(o.size.H)*dpi),
		flags)
	if win == 0 {
		return sdl.Error("SDL_CreateWindow")
	}
	b.win = win
	sdl.SetWindowMinimumSize(win, int32(float64(o.minSize.W)*dpi), int32(float64(o.minSize.H)*dpi))
	if o.maximized {
		sdl.MaximizeWindow(win)
	}
	if ic := o.icon; ic != nil {
		img := image.NewNRGBA(ic.Bounds())
		draw.Draw(img, img.Bounds(), ic, ic.Bounds().Min, draw.Src)
		if s := sdl.CreateRGBSurfaceWithFormatFrom(unsafe.Pointer(&img.Pix[0]), int32(img.Bounds().Dx()),
			int32(img.Bounds().Dy()), 32, int32(img.Stride), sdl.PixelFormatABGR8888); s != 0 {
			sdl.SetWindowIcon(win, s)
			sdl.FreeSurface(s)
		}
	}
	if o.hitTest != nil {
		sdl.SetHitTest(win, o.hitTest)
	}
	ren := sdl.CreateRenderer(win, -1, sdl.RendererAccelerated)
	if ren == 0 {
		if ren = sdl.CreateRenderer(win, -1, 0); ren == 0 {
			return sdl.Error("SDL_CreateRenderer")
		}
	}
	b.ren = ren
	sdl.SetRenderDrawBlendMode(ren, sdl.BlendModeBlend)
	return nil
}

func (b *sdlBackend) close() {
	if b.frame != 0 {
		sdl.DestroyTexture(b.frame)
		b.frame = 0
	}
	if b.ren != 0 {
		sdl.DestroyRenderer(b.ren)
		b.ren = 0
	}
	if b.win != 0 {
		sdl.DestroyWindow(b.win)
		b.win = 0
	}
	if b.inited {
		sdl.Quit()
		b.inited = false
	}
}

func (b *sdlBackend) size() (winW, winH, pixW, pixH int32, dpi float64) {
	sdl.GetWindowSize(b.win, &winW, &winH)
	sdl.GetRendererOutputSize(b.ren, &pixW, &pixH)
	return winW, winH, pixW, pixH, displayDPI(sdl.GetWindowDisplayIndex(b.win))
}

func (b *sdlBackend) wait(timeout time.Duration, handle func(Event)) {
	var e sdl.Event
	if sdl.WaitEventTimeout(&e, int32(timeout/time.Millisecond)) == 0 {
		return
	}
	handle(translate(&e))
	for sdl.PollEvent(&e) != 0 {
		handle(translate(&e))
	}
}

// translate makes the toolkit's Event of an SDL one.
func translate(e *sdl.Event) Event {
	switch e.Type() {
	case sdl.EventQuit:
		return Event{Kind: eventQuit}
	case sdl.EventWindow:
		if e.WindowEvent() == sdl.WindowEventSizeChanged {
			return Event{Kind: eventResize}
		}
	case sdl.EventTextInput:
		return Event{Kind: EventText, Text: e.Text()}
	case sdl.EventDropFile:
		return Event{Kind: EventDropFile, Text: e.DropFile()}
	case sdl.EventKeyUp:
		sc, mod, _ := e.Key()
		return Event{Kind: EventKeyUp, Key: sc, Alt: mod&sdl.KmodAlt != 0}
	case sdl.EventKeyDown:
		sc, mod, rep := e.Key()
		return Event{Kind: EventKey, Key: sc, Ctrl: mod&sdl.KmodCtrl != 0, Shift: mod&sdl.KmodShift != 0,
			Alt: mod&sdl.KmodAlt != 0, Repeat: rep}
	case sdl.EventMouseWheel:
		return Event{Kind: EventWheel, Wheel: e.Wheel()}
	case sdl.EventMouseMotion:
		x, y := e.MouseXY()
		return Event{Kind: EventMouseMove, X: x, Y: y}
	case sdl.EventMouseButtonUp:
		return Event{Kind: EventMouseUp, Button: e.Button()}
	case sdl.EventMouseButtonDown:
		x, y := e.MouseXY()
		return Event{Kind: EventMouseDown, X: x, Y: y, Button: e.Button(), Clicks: e.Clicks()}
	}
	return Event{Kind: eventOther}
}

func (b *sdlBackend) wake() {
	if sdl.PushEvent != nil {
		var e sdl.Event
		*(*uint32)(unsafe.Pointer(&e[0])) = eventPost
		sdl.PushEvent(&e)
	}
}

func (b *sdlBackend) startTextInput()   { sdl.StartTextInput() }
func (b *sdlBackend) setTitle(s string) { sdl.SetWindowTitle(b.win, s) }
func (b *sdlBackend) show()             { sdl.ShowWindow(b.win) }

func (b *sdlBackend) raise() {
	if sdl.GetWindowFlags(b.win)&sdlMinimized != 0 {
		sdl.RestoreWindow(b.win)
	}
	sdl.RaiseWindow(b.win)
}

func (b *sdlBackend) maximize() { sdl.MaximizeWindow(b.win) }
func (b *sdlBackend) restore()  { sdl.RestoreWindow(b.win) }
func (b *sdlBackend) minimize() { sdl.MinimizeWindow(b.win) }

func (b *sdlBackend) maximized() bool { return sdl.GetWindowFlags(b.win)&sdl.WindowMaximized != 0 }

func (b *sdlBackend) windowHandle() uintptr { return sdl.WindowHandle(b.win) }

func (b *sdlBackend) clipboard() string     { return sdl.Clipboard() }
func (b *sdlBackend) setClipboard(s string) { sdl.SetClipboardText(s) }

func (b *sdlBackend) clear(c color.NRGBA) {
	sdl.SetRenderDrawBlendMode(b.ren, sdl.BlendModeBlend)
	sdl.SetRenderDrawColor(b.ren, c.R, c.G, c.B, 255)
	sdl.RenderClear(b.ren)
}

func (b *sdlBackend) fillRect(r Rect, c color.NRGBA) {
	sdl.SetRenderDrawColor(b.ren, c.R, c.G, c.B, c.A)
	sdl.RenderFillRect(b.ren, (*sdl.Rect)(&r))
}

func (b *sdlBackend) setClip(r Rect) { sdl.RenderSetClipRect(b.ren, (*sdl.Rect)(&r)) }
func (b *sdlBackend) noClip()        { sdl.RenderSetClipRect(b.ren, nil) }

func (b *sdlBackend) newImage(w, h int32) imageID {
	t := sdl.CreateTexture(b.ren, sdl.PixelFormatABGR8888, 0, w, h)
	if t == 0 {
		return 0
	}
	sdl.SetTextureBlendMode(t, sdl.BlendModeBlend)
	return imageID(t)
}

func (b *sdlBackend) update(img imageID, pix []byte, stride int) {
	sdl.UpdateTexture(uintptr(img), nil, unsafe.Pointer(&pix[0]), int32(stride))
}

func (b *sdlBackend) draw(img imageID, src *Rect, dst Rect, mod color.NRGBA, smooth bool) {
	t := uintptr(img)
	sdl.SetTextureColorMod(t, mod.R, mod.G, mod.B)
	sdl.SetTextureAlphaMod(t, mod.A)
	mode := int32(sdl.ScaleModeNearest)
	if smooth {
		mode = sdl.ScaleModeLinear
	}
	sdl.SetTextureScaleMode(t, mode)
	var sp unsafe.Pointer
	if src != nil {
		sp = unsafe.Pointer(src)
	}
	sdl.RenderCopy(b.ren, t, sp, unsafe.Pointer(&dst))
}

func (b *sdlBackend) presentRGBA(buf []byte, w, h, stride int) {
	if w <= 0 || h <= 0 {
		return
	}
	if b.frame == 0 || b.fw != int32(w) || b.fh != int32(h) {
		if b.frame != 0 {
			sdl.DestroyTexture(b.frame)
		}
		b.frame = sdl.CreateTexture(b.ren, sdl.PixelFormatABGR8888, sdl.TextureAccessStreaming, int32(w), int32(h))
		b.fw, b.fh = int32(w), int32(h)
		if b.frame == 0 {
			return
		}
	}
	sdl.UpdateTexture(b.frame, nil, unsafe.Pointer(&buf[0]), int32(stride))
	sdl.RenderCopy(b.ren, b.frame, nil, nil)
	sdl.RenderPresent(b.ren)
}

func (b *sdlBackend) free(img imageID) { sdl.DestroyTexture(uintptr(img)) }
func (b *sdlBackend) present()         { sdl.RenderPresent(b.ren) }
