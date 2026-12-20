# DemiGlass

Small cross-platform desktop GUI toolkit for Go. No cgo.

Windows (Win32) and Linux (Wayland and X11) have native backends and build to a single static binary. macOS has an experimental Cocoa backend (pure Go through purego) that has never been run on a Mac. See [Backend design](https://github.com/DemiCloud/DemiGlass/wiki/Backend-Design).

Build with `-tags tui` and set `DEMIGLASS_BACKEND=tui` (or run with no display at all) to run the same widget tree in a terminal. This backend is experimental. It draws with plain Unicode by default. `DEMIGLASS_GLYPHS=extended` adds rounded switches and progress bars and round knobs. We use a few extra glyphs for that, and one place to get fonts that have them is [Nerd Fonts](https://www.nerdfonts.com/); set your terminal to such a font first, or they show as empty boxes. On the Linux console, dumb terminals and non-UTF-8 terminals it draws ASCII stand-ins (force it with `DEMIGLASS_GLYPHS=ascii`). Bracketed paste arrives as one text event, SIGTERM and SIGHUP restore the terminal, F10 (or `Config.MenuKey`) opens the menu bar, and Ctrl+Z suspends the program like a shell job (outside text fields, where it is undo).

On Linux the backend is chosen at start: Wayland if `WAYLAND_DISPLAY` is set, else X11. `DEMIGLASS_BACKEND=wayland` or `x11` forces one. Wayland has fractional scaling, file drop and the five basic dead accents, but no input method (Windows has one: text fields show the composition inline and the candidate list follows the caret), horizontal wheel or raise, and the clipboard is text only.

An app can open more windows with `App.NewWindow`: modeless, each with its own widget tree, sharing one UI lock so callbacks never run concurrently (`Config.OnClose` and `OnResize`, `App.PostAll`). Not yet positioned or owned by the parent.

> **Unstable.** Pre-1.0: the API changes without notice and without backwards compatibility until v1.0.

- Repo: https://github.com/DemiCloud/DemiGlass
- Wiki: https://github.com/DemiCloud/DemiGlass/wiki
- Design and requirements: [wiki](https://github.com/DemiCloud/DemiGlass/wiki/Design)

Used by (or planned for): AproPoEs, doszer, net-scope.

## Widgets

Buttons, fields and text areas (undo, selection, edit menu), combo boxes (optionally editable), date pickers, spin boxes, radios, sliders, switches, progress bars, lists, tables, trees, tabs, splitters, group boxes, scroll views, expanders, links, labels, menus, toasts, tooltips and status bars. The [gallery example](examples/gallery) shows them, here in dark and light.

The same example runs in a window with `go run ./examples/gallery` and in a terminal with `go build -tags tui ./examples/gallery && DEMIGLASS_BACKEND=tui ./gallery`.

| Dark | Light |
| --- | --- |
| ![Form](docs/default-dark.png) | ![Form](docs/default-light.png) |
| ![Overview](docs/overview-dark.png) | ![Overview](docs/overview-light.png) |
| ![Split, tree, spin, switch](docs/split-dark.png) | ![Split, tree, spin, switch](docs/split-light.png) |
| ![Controls](docs/controls-dark.png) | ![Controls](docs/controls-light.png) |
| ![Table](docs/table-dark.png) | ![Table](docs/table-light.png) |

The images come from `SHOTS_DIR=docs go test ./examples/gallery`.
