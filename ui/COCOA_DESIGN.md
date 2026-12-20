# Cocoa (macOS) backend: design

Status: written (`backend_darwin.go`): window, software present, mouse, wheel,
keys, text from `characters`, clipboard, cursor, zoom. Not run on a Mac. It cannot be built into a running window or tested on the
development machine, so everything here is untested until someone runs it on
a Mac. Cross-compiling (`GOOS=darwin go vet ./ui`) is the only check we have.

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
   `size()` reports the backing scale factor as DPI (96 * scale).
3. Input: mouse, scroll, a macOS keycode to USB HID table, modifiers,
   text via NSTextInputClient (dead keys, IME), cursor, clipboard
   (NSPasteboard), title, maximize/minimize.
4. System services: dark mode (`eventSettings`), file dialogs, shell open.
5. Later: native NSMenu bar. Until then the in-window MenuBar is used.

## Known gaps

No NSTextInputClient: dead keys and input methods do not compose (text is the
event's `characters`). Borderless windows keep a transparent native title bar with the traffic lights
hidden; `HitDrag` starts a native window drag (double-click zooms) and the edges
resize natively and the toolkit's own `HitResize*` edges are dragged by hand (`setFrame:display:`). No icon, no dark title bar, no file dialogs or shell
open (the `shell_other.go` stubs apply), no native menu bar, no drag and drop.
Close is detected by polling `isVisible`, resize by polling the size, because
no delegate class is registered.

## Not done

Metal or other accelerated painting. Multi-window groups are the same as other
backends but unverified on Cocoa.
