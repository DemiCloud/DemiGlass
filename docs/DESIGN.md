# DemiGlass design

Status: **unstable**. Nothing here is a compatibility promise before v1.0. Rename, move or delete freely.

## Goals

- One static Go binary per app. No cgo. SDL2 shared library loaded at run time (`dl` + `sdl`), `SDL2.dll` beside the exe on Windows.
- Software-drawn widgets, Go fonts (`golang.org/x/image`), identical look on Windows, Linux and Steam Deck.
- Immediate-style drawing with retained app state: apps own their data, the toolkit draws and routes input.
- Shared by AproPoEs (first), net-scope (port of its Win32 GUI), doszer (last).

## Non-goals

- Native look and feel, accessibility toolkits, GPU rendering, web views.
- Backwards compatibility before v1.0.

## Packages

| Package | Role | State |
|---|---|---|
| `dl` | `dlopen`/`LoadLibrary` + symbol lookup | copied from doszer, works |
| `sdl` | minimal SDL2 binding (window, renderer, texture, events, clipboard) | copied, works |
| `ui` | `App`, layers, hit testing, widgets | seed only: unexported `app`, to be designed |

## What `ui` must provide

Existing (ported from doszer, in `ui/`): fill/round/outline, text and selectable text, button (normal/on/accent/ghost), checkbox, single-line field, text area, popup menus, scrollbar, tooltip, modal and popup layers, DPI scaling, focus handling.

Required by AproPoEs: pages/tabs, status bar, wrapped read-only result view, background-job-to-UI handoff (`Post(func())` wakes the loop), settings form (fields, checkboxes, dropdown, number input).

Required by net-scope's Win32 GUI (surveyed from `cmd/gui-win`, ~14k lines):

- **Table / list view** (`fw_listview.go`): columns with width, alignment and visibility; click-to-sort with indicator; multi-select and select all; copy rows as TSV, CSV or JSON; per-column header menu and "edit columns" dialog; column width and sort persistence; row context menu; zebra rows; hit test at cursor.
- **Snapshot dialog** (`fw_snapshot_dialog.go`): generic `Dialog[T]` with column spec, button spec, async row loading (`AddRow`, `LoadingDone`), refresh, loading hint, filter box. Covers most `dialog_*` windows (ARP cache, connections, DNS cache, routes, event log, interfaces).
- **Modal dialogs** (`fw_dialog.go`): centred on parent, button row (left group and right group), default button, separator, body text, checkboxes, dropdown button menus.
- **Info / stats panel** (`fw_statspanel.go`): header plus read-only list, resizable.
- **Forms** for port scan, probe, WOL, MAC lookup, hosts file editor: fields, checkboxes, number and address inputs, multi-line editor, progress and result lists.
- Main window: menu bar, toolbar, tree or list of hosts, split panes, status bar, tray icon (platform glue, outside the toolkit core).

Required by doszer (when migrated): its existing `internal/gui` is the superset; the toolkit absorbs the generic parts and doszer keeps menus, library and dashboard code.

Likely gaps in the current seed: table, tree, split pane, tabs, dropdown, scroll container with layout, menu bar, dialog framework, progress bar, charts (for dashboards), keyboard navigation, IME/text input beyond SDL text events.

## Proposed public API shape (draft, will change)

```go
app := ui.New(ui.Config{Title: "App", Size: ui.Size{900, 680}})
app.AddPage("Price", priceView)       // View interface below
app.Run()

type View interface {
    Draw(c *ui.Canvas, r ui.Rect)       // layout and drawing
    Event(e ui.Event) bool              // true if handled
}
```

Widgets are structs holding their own state (`ui.Button`, `ui.Table`, `ui.TextArea`, ...). `app.Post(fn)` runs `fn` on the UI goroutine. Theme is a struct of colours and metrics set once.

## Extraction plan

1. Settle AproPoEs' GUI under real use (the gate: "stable").
2. Export `App`, `View`, theme and the existing widgets here; AproPoEs imports them (about an hour).
3. Add table, dialog framework, tabs, dropdown, menu bar driven by net-scope's needs; port net-scope's Win32 GUI.
4. Migrate doszer last.

Until step 2 the code in `ui/` is a copy of what AproPoEs has; it is not imported by anything yet.

## Versioning

`v0.x` tags only. Apps pin an exact commit or tag and update deliberately.
