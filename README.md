# DemiGlass

Small cross-platform desktop GUI toolkit for Go. No cgo.

Windows (Win32) and Linux (Wayland and X11) have native backends and build to a single static binary. macOS has no backend yet. See [Backend design](https://github.com/DemiCloud/DemiGlass/wiki/Backend-Design).

On Linux the backend is chosen at start: Wayland if `WAYLAND_DISPLAY` is set, else X11. `DEMIGLASS_BACKEND=wayland` or `x11` forces one. Wayland has fractional scaling, file drop and the five basic dead accents, but no input method, horizontal wheel or raise, and the clipboard is text only.

An app can open more windows with `App.NewWindow`: modeless, each with its own widget tree, sharing one UI lock so callbacks never run concurrently (`Config.OnClose` and `OnResize`, `App.PostAll`). Not yet positioned or owned by the parent.

> **Unstable.** Pre-1.0: the API changes without notice and without backwards compatibility until v1.0.

- Repo: https://github.com/DemiCloud/DemiGlass
- Wiki: https://github.com/DemiCloud/DemiGlass/wiki
- Design and requirements: [wiki](https://github.com/DemiCloud/DemiGlass/wiki/Design)

Used by (or planned for): AproPoEs, doszer, net-scope.

## Widgets

Buttons, fields and text areas (undo, selection, edit menu), combo boxes (optionally editable), date pickers, spin boxes, radios, sliders, switches, progress bars, lists, tables, trees, tabs, splitters, group boxes, scroll views, expanders, links, labels, menus, toasts, tooltips and status bars. The [shell example](examples/shell) shows them, here in dark and light.

| Dark | Light |
| --- | --- |
| ![Form](docs/default-dark.png) | ![Form](docs/default-light.png) |
| ![Overview](docs/overview-dark.png) | ![Overview](docs/overview-light.png) |
| ![Split, tree, spin, switch](docs/split-dark.png) | ![Split, tree, spin, switch](docs/split-light.png) |
| ![Controls](docs/controls-dark.png) | ![Controls](docs/controls-light.png) |
| ![Table](docs/table-dark.png) | ![Table](docs/table-light.png) |

The images come from `SHOTS_DIR=docs go test ./examples/shell`.
