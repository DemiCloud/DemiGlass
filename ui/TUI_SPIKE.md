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

- Row heights: list rows 32px and table rows 24px are not multiples of 16, so
  rows are separated by blank lines and table rows land unevenly (carol is
  detached from Bob).
- 1px borders and focus rings vanish: `outline` is two nested fills that
  quantize to the same cells. Field and list borders and the focus ring are
  invisible, so keyboard focus is not visible at all.
- Fill-drawn glyphs vanish: sort arrow, scrollbar thumb (12px strip is 1.5
  cells; 4px bar), probably slider thumb and checkbox box.
- Tabs and Progress render only partly (see gallery test log): the tab strip
  becomes line-drawing runes, the progress bar is just a coloured background.
- Padding (`px(8)`, `toolbarH` 44, `statusH` 28, `ControlH` 32) is not cell
  aligned, so spacing is uneven.
- Font sizes collapse to one 16px line height.
- Terminals send no key-up, so Alt-release menu activation cannot work.
- Typing "hi!" into a Field yields "hi": the shifted symbol is lost somewhere
  (not chased).
- Focus is learned at draw time (`a.stop`, `l.focused`), so input batched in
  the same frame as a Tab is ignored. Tests need short sleeps.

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
