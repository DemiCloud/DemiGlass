# TUI backend spike

Branch `tui-spike`. Backend: `backend_tui.go` (tcell v2 driver), `painter_cell.go`
(cell-grid painter plus fake `font.Face`), tests in `backend_tui_test.go`
(tcell `SimulationScreen`, real `App.Run` loop).

Select with `DEMIGLASS_BACKEND=tui`, or automatically on Linux when neither
`WAYLAND_DISPLAY` nor `DISPLAY` is set. 1 cell = 8x16 virtual px, scale 1.

Hooks in existing code (all small): `newBackend` (choose), `osBackend` (linux
fallback), `faceOf` and `drawText` (draw.go, text bypasses glyph textures),
`open` (run.go, `a.square = true` so rounded rects become plain fills).

## What works

Layout, text, colours (truecolor cell backgrounds), mouse click/move/wheel,
keys with modifiers, resize, OSC52 clipboard, table header sort, list
keyboard and wheel scrolling, field typing.

## Form dump (Label + Button + List + Table, 80x30)

    Name the new project

      Create

     Item 0

     Item 1
     ...
     Name         |    Size | Role              |
    ---------------------------------------------
     alice                 9  admin
     Bob                  30  dev

     carol             1,200  ops

## What looks wrong

- FIXED (phase 1): row heights. Cell mode uses Metrics: list and table rows
  are one cell, the scrollbar is one cell wide, controls are one row.
- FIXED (phase 2): stray `-`/`─` runes over menu items, menu rows two cells
  tall, invisible borders/focus, vanishing sort arrow/scrollbar thumb/check
  box/slider thumb, tabs, tree arrows, radio dots, expander bar, datepicker
  row spacing, window-control glyphs. Widgets now draw through semantic
  primitives (`draw_prim.go`); only `cellPainter` implements `shapePainter`.
  Focus in cell mode: a 40% accent tint of the control background (content
  runes untouched); check, radio and slider thumb use reverse video; carets,
  underlines and the selected-tab mark are cell attributes. Brackets appear
  only in the `[x]`/`(•)` boxes themselves.
- FIXED (phase 3, driven on the real `examples/gallery` via `CellSim`; tests in
  `examples/gallery/tui_test.go` and `tui_controls_test.go`):
  - Table: blank rows and missing headers. Root cause was half-cell offsets
    (shell uses `c.Px(36)` and `Inset(8px)`): text rounded a tie up, fills
    round it down (a fill covers the cells whose centre it covers), so odd-row
    stripes erased the row above and header text fell outside its clip. Rule
    now: `nearestCell` and `midCell` round ties down, matching fills. Also
    fixed the invisible sort arrow, expander hit zone and similar one-row
    drifts. Sort arrow, last-column alignment (+-1 for the arrow slot) and the
    scrollbar thumb are asserted.
  - Large containers (list, tree, table, text area) show focus on the selected
    row or caret only: `App.panel` (no tint) plus `App.rowFocus`. ScrollView
    has no cell focus mark (its 1px frame draws nothing); left as is.
  - Spin: up and down arrows sit side by side (`▴▾`); `upHit` keeps clicks
    working in both modes.
  - Switch: Metrics `SwitchW` and a `toggle` primitive, `[ ●]` on, `[● ]`
    off, reverse video on keyboard focus. Pixel output unchanged.
  - GroupBox frame (`groupFrame`, box-drawing lines), Splitter divider
    (`divider`), Link underline and ScrollView/StatusBar insets now go through
    primitives or `either`, so cell mode gets cell-sized values.
- Still open: modal, toast, the app tooltip and the table/widgets px
  literals (see the allowlist in `metrics_test.go`). The lint now also counts
  `deco(n)`, `either(n, ..)` and `hair()`, so its total (224) is higher than
  the old px-only figure (149): the extra were hidden, not new. Migrated files
  swap `px` for `either` where the value only needs a cell-sized twin; the
  count falls only when a value becomes a Metrics field or a primitive.
- Padding (`px(8)`, `toolbarH` 44, `statusH` 28, `ControlH` 32) is not cell
  aligned, so spacing is uneven.
- Font sizes collapse to one 16px line height.
- Terminals send no key-up, so Alt-release menu activation cannot work.
- FIXED (phase 1): typing "hi!" into a Field. The text was always correct;
  the 1px caret fill was painted as a box-drawing rune over the last
  character because the Field text origin was not cell aligned.
- FIXED (phase 1): input batched after a Tab was ignored. Focus is now an
  identity (`App.focusKey`) and a Tab redraws, so tests need no sleeps.

## State extraction candidates

Widgets set focus, row height and rects during Draw, and use hard-coded px
metrics. For a good TUI: a metrics/theme layer (cell-aware ControlH, pad,
scrollbar width, row height), widget state (focus, scroll, selection)
separate from Draw, and semantic primitives (border, focus ring, glyph/icon,
scrollbar, checkbox) in place of raw fills and textures. These would also
help tests and accessibility.

## Recommendation

Conditional go. The driver and painter seam cost little (about 700 lines,
pure Go, tcell does the heavy lifting). The cost is in widgets: roughly every
widget needs semantic draw calls and cell-aware metrics. Do the metrics/theme
layer and semantic primitives first; they are worthwhile regardless.
