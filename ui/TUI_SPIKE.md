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
- Still open: switch, link underline, group, scrollview, splitter, modal,
  toast, statusbar and the app tooltip still use px literals (see the
  allowlist in `metrics_test.go`).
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
