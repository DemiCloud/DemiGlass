# DemiGlass

Small cross-platform desktop GUI toolkit for Go. No cgo.

## Platforms

- **Windows** (Win32) and **Linux** (Wayland, X11): native backends, one static binary. Linux picks Wayland if `WAYLAND_DISPLAY` is set, else X11; `DEMIGLASS_BACKEND=wayland|x11` forces one.
- **Terminal**: build with `-tags tui` and set `DEMIGLASS_BACKEND=tui` (or have no display) to run the same widget tree in a terminal.
- **macOS**: Cocoa backend (pure Go via purego), run and tested on real Apple Silicon and Intel Macs. It keeps the native title bar and traffic lights (`Config.Borderless` is ignored; `App.Borderless()` says whether to draw your own title row) and renders at the Retina scale. `scripts/macos-app.sh OUTDIR` packs an app into `DemiGlass.app` zips per architecture. Rough edges and gaps (see `ui/COCOA_DESIGN.md`): input methods (dead keys and IME are new and need more testing), a native menu bar, resize cursors.

See [Backend design](https://github.com/DemiCloud/DemiGlass/wiki/Backend-Design).

Known gaps: Wayland has no raise; the clipboard holds text, and an image through `App.ClipboardImage` and `App.SetClipboardImage` (not in the TUI). On Linux, dead keys and the Compose key work on X11 and Wayland, with sequences read from `~/.XCompose` or the locale's system Compose file (a small built-in Latin set otherwise) and any xkb layout whose keysyms stand for characters; X11 talks to an XIM input method server (`XMODIFIERS=@im=NAME`, as ibus, fcitx and uim provide) for CJK entry, with no dynamic event flow (trigger keys). Extra windows (`App.NewWindow`) are modeless and not yet positioned or owned by their parent.

### Terminal notes

- Plain Unicode by default. `DEMIGLASS_GLYPHS=extended` adds rounded switches, progress bars and round knobs; it needs a font with those glyphs, such as a [Nerd Font](https://www.nerdfonts.com/), or they show as boxes. `DEMIGLASS_GLYPHS=ascii` forces ASCII (automatic on the Linux console and non-UTF-8 terminals).
- `Canvas.Image` shows a `▒` block in a terminal, or the picture itself where the terminal speaks Sixel (probed at startup, skipped under tmux and screen; `DEMIGLASS_TUI_SIXEL=0|1` overrides, `DEMIGLASS_TUI_PROBE=0` skips the probe). Tinted masks draw nothing there.
- Dragging between `DragSource` and `DropZone` inside the window works with the mouse, and a drag carrying `Files` or `Text` that leaves the window is handed to the system, so other applications can take it (X11, Wayland and Windows; Esc cancels). A file dropped on the terminal arrives as a pasted path (quoted, escaped or a `file://` link); if every pasted path exists, a `DropZone` under the pointer takes it as files, else it is pasted text as before.
- F10 (or `Config.MenuKey`) opens the menu bar. Ctrl+Z suspends like a shell job, except in text fields, where it is undo. SIGTERM and SIGHUP restore the terminal. `App.RunAttached` gives the terminal to a command (a password prompt) and takes it back.

## Accessibility and input

- **Screen readers:** Windows exposes the widget tree through MSAA (roles, names, descriptions from tooltips, focus; tested with NVDA). Value and state changes are reported on all three platforms, and caret and selection movement on Linux and macOS; neither is checked with a reader yet. Linux (AT-SPI) and macOS (NSAccessibility) providers exist but are not yet tried with Orca or VoiceOver. `App.Announce` speaks a live message, and toasts use it. A `StatusSection` with `Live: true` announces each change. `sim` can inspect the tree in tests (`Nodes`, `FindNode`, `Invoke`, `Tree`).
- **Keyboard:** clickable controls are Tab stops; the Menu key or Shift+F10 opens context, table and tree menus; Ctrl+F6 and Ctrl+F4 raise and close panels, Ctrl+F7 and Ctrl+F8 move and resize them; a table's menu has Arrange columns; Ctrl+Tab leaves a `TextArea`.
- **High contrast:** `HighContrastTheme` is a black-and-white theme; an app that follows the OS switches to it live when the OS asks for high contrast (Windows high-contrast mode; "more contrast" in the XDG settings portal on Linux).
- **Text size:** an app that follows the OS scales its text (and the rows and controls sized from it, not padding) by Windows' Settings > Accessibility > Text size (100 to 225 percent), live. Other platforms have no such factor yet.
- **Layout:** widgets report a `Measure` span (min, preferred, max) and one solver (`Fixed`, `Flex`, `Pref`, `Content` tracks) shares the space, so a date picker or a long translated label stays usable at large text sizes. Dialogs and popups never exceed the window.
- **Dark/light:** an app that follows the OS tracks Windows' app mode and, on Linux, the XDG settings portal's color scheme (read over D-Bus, no cgo) and, on macOS, the system appearance (live, via the distributed notification center).
- **Text editing:** one shared core steps and deletes by grapheme cluster (emoji and combining marks are one character), Ctrl+arrows and Ctrl+Backspace/Delete work by word, and pasted text is cleaned of control characters and line endings. `Field.Password` draws bullets, blocks copy and cut, and hides the value from screen readers.
- **Editable tables:** `Table.Editable` marks cells the user can edit in place (F2, Enter or double click; Enter, Tab and a click elsewhere commit, Esc cancels); `OnEdit` gets the new text and the app decides what to show. `Table.Choices` gives a cell a drop-down of items instead of a text field (picking one commits, Esc cancels); typing narrows the list, Enter takes the highlighted match, and only a listed item commits. With `free` the typed text commits as typed, and the list opens from the arrow, F4 or Alt+Down. `Table.DateFormat` makes a cell a date: a text field plus a calendar (arrow, F4 or Alt+Down) that commits the day in the given layout.
- **Chip cells:** `Table.Chips` draws a cell's labels as chips (`+N` when too narrow); sorting and filtering still use `Cell`'s text. `Table.OnChipClick` reports a click on one (hand cursor on hover); it does not select the row.
- **Icon view:** `VirtualGrid` draws only the tiles in view, fits as many columns as the width allows, and keeps selection, hover, focus and screen-reader nodes per tile.
- **Optional state binding:** widgets work on their own fields and callbacks; `Bind` ties one to a `Model` (`ui.NewValue`) so the model is the single source of truth, and `BindList` and `BindTable` show a `ListModel` (`ui.NewRows`) whose changes are reported by key, so selection stays on the same row. Models can be changed from any goroutine; subscribers run on the UI thread, once per frame.
- **IME:** macOS (NSTextInputClient, new, awaiting testers), X11 (XIM, new, awaiting testers), Wayland (text-input-v3, new, awaiting testers) and Windows show the composition inline in fields and text areas, with the candidate list at the caret.

> **Unstable.** Pre-1.0: the API changes without notice or backwards compatibility.

Links: [repo](https://github.com/DemiCloud/DemiGlass), [wiki](https://github.com/DemiCloud/DemiGlass/wiki), [design](https://github.com/DemiCloud/DemiGlass/wiki/Design).
Used by (or planned for): AproPoEs, doszer, net-scope.

## Widgets

Buttons, fields and text areas (undo, selection, edit menu), combo boxes (optionally editable), date pickers, spin boxes, radios, sliders, switches, progress bars, bar charts, numbered step flows, lists, tables, trees, a timeline of events on lanes, a node-link graph (network map), tabs, splitters, group boxes, scroll views, expanders, links, labels, menus, toasts, tooltips and status bars. The [gallery example](examples/gallery) shows them, here in dark and light.

Lists, trees and closed combo boxes choose by typing the start of an item.

Ready-made dialogs: `App.Alert` (long text scrolls and can be copied), `Confirm` and `ConfirmDanger` (with your own button label) and `About`.

`ui.QR{Text: s}` draws a QR code (black on white with a quiet zone, whatever the theme; half blocks in a terminal). `Size(c)` gives the room it needs and `Draw(c, r)` draws it centred in `r`, or nothing and `false` if it does not fit. `Err()` reports text too long to encode (`ErrQRTooLong`). `QR` never logs or formats its text.

`ui.NewFrame(w, h)` is a picture you rewrite often (video, an emulated screen): `Update(pix, stride, FrameRGBA|FrameXRGB)` copies from any goroutine, `Canvas.Frame(f, r, FrameOpts{Nearest, Prescale, Aspect})` draws it fitted and centred in `r` (`Prescale` enlarges by whole pixels first, then scales smoothly, so low-resolution pictures stay sharp; `Aspect` is the width over height to show it at, for non-square pixels such as 320x200 as 4:3); a terminal draws nothing. `App.SetFullscreen`, `Fullscreen`, `Center` and `SetIcon` cover the window; `App.WorkArea()` gives the screen area free of panels (not known on Wayland); `App.CanCapture()` says whether `CaptureMouse` works; `App.CaptureMouse(on)` hides and confines the pointer and delivers `DX`, `DY` on `EventMouseMove` (Windows, X11 and Wayland compositors with pointer locking; not macOS yet); `App.SetCursorVisible(bool)` hides or shows the pointer over the window on its own (hidden if captured or not visible; every backend but the terminal); `EventFocusLost` says to release held keys; `ui.CanOpen()` and `ui.ShowInFolder(path)` sit beside `ui.Open`; `ui.DisplaySize()` gives the primary display's pixels before any window exists (`ok` is false when unknown, as in a terminal).

The same example runs in a window with `go run ./examples/gallery` and in a terminal with `go build -tags tui ./examples/gallery && DEMIGLASS_BACKEND=tui ./gallery`.

`gallery -save-geometry` keeps the window's size, position and maximized state in `gallery.state` beside the executable, as a `ui.WindowState` set in `Config.State` (an app decides for itself where to keep it).

| Dark | Light |
| --- | --- |
| ![Form](docs/default-dark.png) | ![Form](docs/default-light.png) |
| ![Overview](docs/overview-dark.png) | ![Overview](docs/overview-light.png) |
| ![Split, tree, spin, switch](docs/split-dark.png) | ![Split, tree, spin, switch](docs/split-light.png) |
| ![Controls](docs/controls-dark.png) | ![Controls](docs/controls-light.png) |
| ![Table](docs/table-dark.png) | ![Table](docs/table-light.png) |

The images come from `SHOTS_DIR=docs go test ./examples/gallery`.

## Audio

`audio.Open(rate, channels, audio.S16)` opens the default output device (pure Go, no cgo) and returns a `*Device`; an error means no device. `Queue(pcm)` appends interleaved 16-bit little-endian samples, `Queued()` reports bytes not yet played, `Pause`, `Clear`, `SetMaxQueued` and `Close` do what they say. Sizes are in bytes at the rate passed to `Open`. A nil `*Device` is a safe no-op. The first `Open` fixes the process-wide device rate; a later different rate is resampled.

## Gamepad

`gamepad.Open()` returns a `*Manager` (pure Go, no cgo) that presents every pad with the same SDL-style layout: 14 buttons and 6 axes (sticks `int16`, triggers 0..32767). `Events()` delivers connect, disconnect, button and axis changes; `Pads()` lists connected pads; `Button(id, b)` and `Axis(id, a)` poll the current state; `SetDeadzone` sets the stick deadzone. Pads are mapped through an embedded SDL_GameControllerDB-format database (`ParseMapping` parses one line). Linux reads evdev and polls for hotplug; Windows uses XInput; elsewhere no pad is reported. No rumble.

## Tools

`go run ./cmd/mkico -o app.ico icon.png` builds a Windows `.ico` from PNGs, or from one PNG scaled to the standard sizes.

## Licence

MIT; see `LICENSE`.
