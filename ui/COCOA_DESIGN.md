# Cocoa (macOS) backend: design

Status: written (`backend_darwin.go`): window, software present, mouse, wheel,
keys, text from `characters`, clipboard, cursor, zoom. Run by testers on
Apple Silicon and Intel Macs: the gallery opens, paints at the Retina scale and
takes mouse and keyboard input. It is tested on real Macs; the development
machine is not one, so local checks are cross-compiling
(`GOOS=darwin go vet ./ui`) plus testers on Apple Silicon and Intel.

## Approach

Pure Go, no cgo: `github.com/ebitengine/purego` loads the system frameworks
at run time and calls the Objective-C runtime (`objc_msgSend`, selectors,
classes, `objc_allocateClassPair` for the few classes we must subclass:
window, view, delegate). It is a `driver` behind the existing seam, wrapped by
`newSoftBackend`, so painting is the software painter.

## Threading

AppKit wants the main thread. `runtime.LockOSThread` in `init` pins the main
goroutine to it. Everything but `wake` runs on the thread that called `open`,
which matches the driver contract. `wait(timeout)` calls
`nextEventMatchingMask:untilDate:inMode:dequeue:` and dispatches events with
`sendEvent:`. `wake` posts an application-defined NSEvent.

## Phases

1. Shortcut modifier: the driver reports Cmd as `Event.Ctrl` (and Cmd's key
   as scancode 224), so widgets are unchanged. The physical Control key is
   not reported.
2. Window and software present: NSWindow + custom NSView; `presentRGBA`
   wraps the buffer in a CGImage and sets it as the layer contents.
   `size()` reports points and pixels, so the backing scale is their ratio; DPI is 1.
3. Input: mouse, scroll, a macOS keycode to USB HID table, modifiers,
   text via NSTextInputClient (dead keys, IME), cursor, clipboard
   (NSPasteboard), title, maximize/minimize.
4. System services: dark mode (`eventSettings`), file dialogs, shell open.
5. Later: native NSMenu bar. Until then the in-window MenuBar is used.

## Known gaps

Text input: the content view is a `DemiGlassInputView` implementing NSTextInputClient (`backend_darwin_input.go`); while a text widget has the caret, keys go through `interpretKeyEvents`, so dead keys and input methods compose (EventPreedit, EventText) with the candidate window at the caret. Written without a Mac at hand: needs testing with an input method (Japanese, Chinese, Korean) and with dead keys (Option+E). Config.Borderless is ignored: the window keeps its native title bar and traffic lights (App.Borderless is false), so the app draws no title row. No icon, no dark title bar, no file dialogs or shell
open (the `shell_other.go` stubs apply), no native menu bar, no drag and drop.
Close is detected by polling `isVisible`, resize by polling the size, because
no delegate class is registered.

## Not done

Metal or other accelerated painting. Multi-window groups are the same as other
backends; not yet specifically exercised on Cocoa.
