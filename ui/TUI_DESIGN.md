# TUI backend: design

Goal: one widget tree ships as a GUI (Win32, X11, Wayland) and as a TUI,
chosen at runtime (`DEMIGLASS_BACKEND`, or no display present) and optionally
at build time (`-tags tui`). Builds on the spike (`TUI_SPIKE.md`): tcell
driver (`backend_tui.go`) plus a virtual-grid painter (`painter_cell.go`).

Verdict on the spike: the seam (driver and painter) is right and stays. What
fails is that widgets speak pixels and raw fills. Fixing that means widgets
say what they mean (a border, a focus ring, a thumb) and the backend decides
how it looks. The cost is mostly mechanical edits in about 30 files.

Findings that shape the design (verified in the code):

- `App.px(n)` is called about 270 times in non-test code; `round`, `outline`,
  `fill` are the only draw calls most widgets use. There is no semantic layer
  except `scrollbar`, `checkMark`, `disclose`.
- `Theme.ControlH` is the only metric in the theme; everything else is a
  literal inside widget code (`run.go:105` `toolbarH`, `statusH`;
  `table.go:639` `a.px(26)`, `a.px(24)`; `scrollbar.go` `px(12)`, `px(24)`).
- Focus: `a.stop(r, fn, f)` (widgets.go:53) appends to `a.stops` during Draw
  and `a.kb` indexes it; `render()` clears `a.stops` each frame. Widgets such
  as `List` learn `focused` from that return value during Draw.
- `Sim` (sim.go) already runs an App on a soft painter with a fake mouse and
  keyboard and a text record (`a.rec`, `Seen`). It is the right base for tests.

## 1. Metrics layer

Add `Metrics` to `theme.go` and put it on `Theme` (`Theme.Metrics`), not on
App. Reason: `ControlH` already lives there, themes are copied by value, and a
consumer's custom theme should be able to tune density in either mode. The
backend picks the default at open: a zero `Theme.Metrics` is filled from
`PixelMetrics()` or `CellMetrics()` (same pattern as `Stripe` falling back).
`ControlH` moves into `Metrics`.

Units. Pixel mode: logical pixels, converted by `px`. Cell mode: whole cells,
converted by two helpers, `a.mx(v)` (columns to device px) and `a.my(v)` (rows
to device px). In pixel mode both equal `px`. Horizontal values (`Pad`, `Gap`,
`ScrollW`) use `mx`, vertical ones (`*H`) use `my`. Alignment to the grid is
then by construction, not by luck.

```go
type Metrics struct {
    ControlH  float64 // button, field, checkbox row, list/tree row (was Theme.ControlH)
    RowH      float64 // table body row (table.go:639, 24)
    HeaderH   float64 // table header (26)
    ToolbarH  float64 // run.go toolbarH (44)
    StatusH   float64 // run.go statusH (28), StatusBar.Height, toast offset
    MenuBarH  float64
    Pad       float64 // inner padding of fields, buttons, rows (the px(8) family)
    Gap       float64 // space between sibling controls (px(6), px(10), px(12))
    PadSmall  float64 // px(2), px(4)
    ScrollW   float64 // drawn scrollbar width (px(4))
    ScrollHit float64 // grab strip, barStrip (px(12))
    ThumbMin  float64 // minimum thumb length (px(24))
    CheckSize float64 // checkbox and radio box (px(20))
}
```

Defaults. Pixel: ControlH 32 (unchanged), RowH 24, HeaderH 26, ToolbarH 44,
StatusH 28, MenuBarH 28, Pad 8, Gap 8, PadSmall 4, ScrollW 4, ScrollHit 12,
ThumbMin 24, CheckSize 20. Cell (1 cell = 8x16 virtual px): ControlH 1 row,
RowH 1, HeaderH 1, ToolbarH 1, StatusH 1, MenuBarH 1, Pad 1 column, Gap 1
column, PadSmall 0, ScrollW 1, ScrollHit 1, ThumbMin 1, CheckSize 3 columns
(`[x]`). One-row controls are the TUI norm and are what keeps big tables
dense; the borders a pixel control draws are drawn inside the cell (section 2).

Migration list (counts are `px(` occurrences in non-test files):

| File | Count | What the literals are |
|---|---|---|
| widgets.go | 66 | Button pad and `buttonW`, Field pad and caret, Checkbox box and gap px(10), Card, Label |
| table.go | 26 | `hdrH` 26, `rowH` 24, cell pad, sort arrow, grip, scrollbar strips |
| datepicker.go | 26 | calendar cell sizes; cell mode day = 3 columns x 1 row |
| textarea.go | 11 | pad, gutter, scrollbar |
| combo.go | 11 | drop arrow, popup row |
| draw.go | 10 | `scrollbar` px(4), px(24); `checkMark` px(20) |
| menu.go | 9 | row height, shortcut gap, separator |
| run.go | 9 | consts `toolbarH`, `statusH` and their uses |
| switch.go | 9 | track and thumb |
| spin.go, tabs.go, toast.go, modal.go | 8-9 each | arrows, tab padding, offsets, button row |
| group.go, splitter.go, tree.go, radio.go, slider.go | 6-7 each | frame pad, handle, row, dot, thumb |
| statusbar.go, expander.go, scrollview.go, progress.go, list.go, canvas.go, selectable.go, link.go, scrollbar.go, app.go | 2-5 each | `Height`, `barStrip`, `barThumb`, row heights |

A mechanical pass: grep `a\.px(`, map each literal to a Metrics field, one
file per commit. A literal that stays is decorative (icons, shadow) and must
go through a primitive. Add `metrics_test.go`, which fails when a widget file
contains `px(<number>)` outside an allowlist, so literals do not creep back.

Fonts: in cell mode `size` does not affect layout (a line is one row);
`bold` maps to an attribute. `LineHeight` already returns `cellH`.

## 2. Semantic draw primitives

New file `draw_prim.go`, methods on `App` with forwarding methods on `Canvas`
where `Canvas.Round` and `Canvas.Fill` exist. `painter` stays as is; one
optional interface, like `textPainter`, carries the new calls:

```go
type shapePainter interface {
    border(r Rect, st borderStyle, c color.NRGBA)
    glyph(g glyphKind, r Rect, c color.NRGBA)
    bar(r Rect, vertical bool, thumb Rect, track, thumbC color.NRGBA)
}
```

If the painter lacks it, `draw_prim.go` falls back to today's raw fills, so
the soft, GL and native painters need no change and the pixel look is
identical. Only `cellPainter` implements it.

| Primitive | Signature | Pixel (unchanged look) | Cell |
|---|---|---|---|
| border | `a.border(r, rad, c, inside, style)` replaces `a.outline` | two nested `round` fills | box-drawing runes (`┌─┐│└┘`, rounded `╭╮╰╯`, heavy `┏━┓`) on the ring just inside `r` |
| focus ring | `a.focusRing(r, rad)` | accent outline | heavy border if the control has one, else reverse video; never colour alone |
| glyph | `a.glyph(kind, r, c)`; kinds check, radioOn, arrows, disclose open/closed, close, dot | `checkMark` texture, triangle fills, `disclose` | one rune each (`✓ ● ▲▼◀▶ ▸▾ × •`) with an ASCII fallback table for `TERM=linux` and legacy Windows consoles |
| scrollbar | `a.scrollbar(...)` keeps its signature, calls `a.bar` | rounded track and thumb | `░` track, `█` thumb on one column, eighth blocks `▁..▇` for sub-cell thumb ends |
| checkbox, radio | `a.checkBox(r, on, hover, focus)`, `a.radioDot(...)` | outline plus check texture | `[x] [ ]`, `(•) ( )` |
| slider | `a.sliderThumb(track, frac, ...)` | circle or rect fill | `━` track, `●` thumb |
| separator | `a.separator(r, vertical, c)` | 1px `Line` fill | `─` or `│` rune, never a background fill |
| highlight | `a.highlight(r, c, kind)` | alpha `round` fill | cell backgrounds; selection adds reverse video when `c` is translucent |
| progress | `a.progress(r, frac, ...)` | bar fills | `█` plus `▏▎▍▌▋▊▉` for 1/8 resolution |

Widgets that must switch from raw fills: Button, Field, Checkbox, Radio,
Slider, Switch, Combo and Spin (arrows), Table (separator, sort arrow, grip,
scrollbars, row dot at `table.go:767`, focus line at `:777`), List and Tree
(scrollbar, focus, `disclose`), Tabs (strip, underline), Menu (separators,
checks, submenu arrow), TextArea (scrollbar, gutter), Progress, Splitter,
Group, Modal (no shadow, one border), Toast, Expander, Datepicker, Link
(underline attribute).

`cellPainter` additions: attributes on `cell` (bold, underline, reverse,
dim). Once widgets use `border` and `separator`, drop the "thin fill becomes
a box-drawing line" heuristic in `painter_cell.go`: it is a guess, not a
contract. `a.square = true` stays; shadows, gradients and images degrade
(images to a `▒` placeholder).

## 3. Widget state versus Draw

Honest assessment: DemiGlass is immediate mode on purpose. Fields like
`rect`, `rowH`, `top` are caches written in Draw and read in Event. That is
cheap and works; a retained-state split would be a rewrite for no gain. Do NOT
refactor: layout rects, hit areas (`a.hits`), row heights, `selText`, `Canvas`
clipping, `focused` flags computed in Draw.

The minimum principled change is two items:

1. Focus as identity, not index. `a.kb` indexes `a.stops`, which `render()`
   clears and refills, so a Tab followed by another key in the same batch runs
   against a stale list. Give each stop a stable key (widget pointer, plus
   index for repeated rows), keep `a.focusKey`, make `tabMove` and `kbKey`
   walk the previous frame's `a.stops` by key (they still hold it until the
   next `render`), and have `stop()` return `key == a.focusKey`. Size:
   `run.go` (`kb`, `tabMove`, `kbKey`, `click`), `widgets.go:stop`, and a key
   argument at the 14 or so `a.stop(` call sites.
2. A documented contract that the loop handles a whole input batch before it
   renders (the TUI `wait` already returns a batch), and `Sim` keeps its
   render-after-each-event behaviour for determinism.

## 4. Input

- Keyboard: request the kitty keyboard protocol (or `modifyOtherKeys`) when
  tcell supports it, for Ctrl+Shift, Ctrl+Enter, Alt combos, repeat and
  release. On legacy terminals Alt is an ESC prefix and Ctrl+I equals Tab;
  document it, do not emulate it.
- Shifted characters ("hi!" gives "hi"): `key()` in `backend_tui.go` emits an
  `EventKey` (Key1 plus Shift) and then an `EventText`. Reproduce first with a
  failing test (type `!@#` into a Field), then fix where the evidence points
  (suspect the Field's key path consuming Shift+digit, or the double
  delivery). Rule for the driver: text goes as `EventText` only; an
  `EventKey` goes with it only for shortcuts (Ctrl or Alt held) and
  non-text keys.
- No key-up: Alt-release menu activation is replaced in cell mode by F10 and
  Alt+letter, through a `Config.MenuKey` setting. No synthetic key-ups from
  timers. With kitty level 2, release is real and the GUI behaviour can be used.
- Mouse: SGR (1006) with motion (1003); cell centre coordinates; wheel as
  buttons 4 and 5; scrollbar drag works because the grab strip is one column.
- Paste: bracketed paste to one `EventText` with a new `Event.Paste` flag
  (Field strips newlines, TextArea keeps them).
- Clipboard: OSC 52 set (done). Reads are unreliable in terminals, so
  `clipboard()` returns the last value set or pasted; document it.
- IME: out of scope. Wide runes and combining marks use `uniseg` (done).
- Resize: `EventResize` to `eventResize` (done); below `Config.MinSize` draw a
  "terminal too small" screen.

## 4b. Extended glyphs

A terminal app cannot tell which font the terminal uses, so the richer look is
opt-in: `DEMIGLASS_GLYPHS=extended`. Plain Unicode is the default and must
always work. The extended set uses private-use code points (`U+E0B4`, `U+E0B6`
half circles, `U+EA71` filled circle, `U+F00C` check) that Nerd Fonts provide.
It covers the switch, progress bar, slider knob, radio and checkbox; scrollbar
thumbs, tab marks and chevrons stay plain. Every extended glyph has a plain
fallback in the same painter method. Docs must say the font is needed and name
Nerd Fonts as one source, never as the option's name. Not done yet: a
`Config` field (the env var is the only switch, since the backend is chosen
before `Config` is read).

## 4c. ASCII fallback

`present` swaps box and symbol glyphs for ASCII (`asciiGlyph`) when
`asciiTerm` says the terminal needs it: a charset that is not UTF-8, `TERM`
of `linux`, `dumb` or `vt*`, or `DEMIGLASS_GLYPHS=ascii`. `unicode` and
`extended` turn it off. Layout is unchanged, since every stand-in is one cell.

Keyboard: tcell enables the kitty, modifyOtherKeys and win32 protocols itself,
so modified keys arrive as runes with modifiers; `key()` turns them into a
scancode event with the modifiers and no text.

## 5. Build and selection

Runtime: `newBackend()` reads `DEMIGLASS_BACKEND` (`tui`, `win32`, `x11`,
`wayland`). Unset: Linux with neither `WAYLAND_DISPLAY` nor `DISPLAY` picks
the TUI (done in the spike); Windows picks Win32. Add `ui.Backend()` returning
the chosen name so an app can reflow (a `--tui` flag just sets the env var).

Layout for `-tags tui` (TUI code is pure Go and small, so the default build
keeps it; the tag only removes native code):

- `backend_tui.go`, `painter_cell.go`, `prim_cell.go`: no tag.
- `backend_linux.go`, `backend_x11*.go`, `backend_wayland*.go`,
  `shell_linux.go`: `//go:build linux && !tui`.
- `backend_win32.go`, `shell_windows.go`, `system_windows.go`:
  `//go:build windows && !tui`.
- `backend_native_other.go`: `//go:build tui || (!windows && !linux)`; its
  `newBackend` returns the TUI backend only. `shell_other.go` and
  `system_other.go` widen to include `tui`.
- Native-only symbols used by shared code (tray, dialogs, `windowHandle`) go
  through `driver`, which the TUI already stubs.
- CI: `go build -tags tui ./...` and `go vet -tags tui` on Linux and Windows,
  plus a check that `go list -deps -tags tui` shows no X11, Wayland or user32
  code. Optionally later: also exclude the GPU painters from the tagged build.

Windows console: tcell v2 supports it natively (console API, virtual terminal
on Windows 10+). Tier 1 is Windows Terminal (truecolor, SGR mouse), tier 2 is
legacy conhost (256 colours, ASCII glyph fallback active). One process runs
one backend; with both built, selection is at runtime. Run the
`SimulationScreen` tests on `windows-latest` (no console needed).

## 6. Testing

Extend `Sim`, do not fork it. Keep `NewSim(cfg, w, h)` (pixels). Add
`NewCellSim(cfg, cols, rows)`: an App with `a.pnt = newCellPainter(...)`, cell
metrics and `a.square = true`, no tcell. Add `NewTUISim` for driver and input
tests over tcell's `SimulationScreen` (the spike tests already do this).

Golden dumps: `Sim.Grid() string` (one line per row, trailing blanks
trimmed) and `Sim.GridAttrs()` (fg, bg and attribute codes per cell, for focus
ring, selection and hover). Goldens in `ui/testdata/tui/<widget>_<case>.txt`,
compared by `golden(t, name, got)`, rewritten with `-update`.

Per-widget cases (40 to 60 goldens at 40x12 or 80x24): Button (normal, hover,
focus, disabled), Field (empty, text, caret, selection), Checkbox, Radio,
Slider, List (scrolled, focused), Tree (open, closed), Table (sort asc and
desc, filter, scrolled, header focus, column resize), Tabs, Menu (open,
submenu, separator), Modal, Progress, TextArea. Cross-mode check: pixel Sim
and cell Sim see the same `Seen` label set. Input tests: `!@#` typed, Tab
then Space in one batch (the focus bug), paste, scrollbar drag, wheel.

## 7. Phased plan

Each phase compiles, tests pass, merges to main alone.

Phase 1, metrics and state (about 25 files, 600 to 900 lines changed,
mostly mechanical): `Metrics`, `mx/my`, replace the literals above with
identical pixel values (no rendering change, checked by existing soft-painter
tests plus `Sim.PNG` before and after on the gallery), per-backend defaults,
`metrics_test.go`, focus-by-identity, the shifted-char fix with its test.
Risk: silent pixel regressions in rarely tested widgets (datepicker,
textarea). Value alone: themeable density for GUI apps too.

STOP AND DECIDE after phase 1: with cell metrics live, run the spike's form,
list and table and confirm rows and padding are aligned. The owner decides
whether the primitive phase (the largest piece) is worth it and whether a TUI
is a 1.0 target.

Phase 2, primitives (new `draw_prim.go`, `prim_cell.go`, about 400 lines
new, 300 changed in widgets): pixel fallback first, then the cell
implementation, in the order border and focus ring, glyph, scrollbar,
checkbox/radio/slider, separator, progress. Risk: pixel drift; compare PNGs.

Phase 3, widget migration and goldens (about 20 files, 500 lines): Table
first (the monitoring-app case: header, sort arrow, filter, selection,
column resize by keyboard), then List, Tree, Tabs, Menu, Modal, TextArea,
Datepicker. Goldens committed with each.

Phase 4, input polish (about 300 lines): kitty keyboard, bracketed paste,
F10 and `Config.MenuKey`, clipboard behaviour, glyph fallback by `TERM`,
clean terminal restore on panic and suspend.

Phase 5, build tag and CI (about 15 header edits, CI matrix, README and
`.wiki` pages, an example with one tree and two builds). Low risk; it can move
earlier if the tagged build is wanted sooner, though its value depends on
phases 2 to 4.

## Open questions for the owner

1. Cell default of one-row controls (recommended) or three-row bordered
   buttons?
2. Is the TUI a 1.0 target or an experiment behind a tag? It sets how strict
   the no-literal lint must be.
3. Metrics on `Theme` (recommended) or `Config`?
4. Offer a "compact" pixel preset using the same `Metrics` so GUI apps get
   dense tables too?
5. Require truecolor, or support 256 and 16 colours through tcell
   downsampling (affects translucent highlights)?
6. Should `Run` own the alt screen and restore it on panic, or may the app
   print logs to the same terminal (needs a log hook)?
7. Images and charts: placeholder only (recommended), or sixel and kitty
   graphics later?
8. Drop Alt-release menu activation everywhere in favour of F10, so behaviour
   is the same in all modes?
