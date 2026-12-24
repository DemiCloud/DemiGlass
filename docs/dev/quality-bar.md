# Quality bar

Standing expectations on the road to 1.0, from an external review. Status of each item
lives in `.scratch/` and `.wiki/Roadmap.md`; this file is the target, not progress.

## Testing

`ui.Sim` validates toolkit behaviour (it drives an app by rendered text and the
accessibility tree). It cannot prove that Win32, Wayland, X11 or Cocoa deliver events
correctly, so backends need their own tests as well.

- Every widget: tests for mouse, keyboard, focus, disabled state and resizing.
- Every interactive widget: an accessibility-tree test.
- Layout: tiny and huge windows, long text, unusual scale factors.
- Text editing: Unicode, emoji, combining marks, multiline, undo/redo, clipboard.
- Dynamic widget trees and bound models.
- Backends: native events translate to the expected toolkit events (fake compositor,
  Xvfb, per-OS tests where possible).
- Fuzz: text editing and cursor movement, layout, table sort and filter, input event
  sequences, clipboard and drag-and-drop parsing, Wayland protocol parsing.
- CI: `go test ./...`, `go test -race ./...`, `go vet ./...`, cross-compilation,
  headless backend tests.

## API (the 1.0 checklist)

Settle and document before 1.0:

- Which exported names are public API; which structs users may extend.
- May callbacks mutate widgets directly? Threading guarantees (one UI goroutine, `Post`).
- How errors are reported; what happens on close with background work still running.
- Ownership and lifetime of images, windows, models and callbacks.
- Consistent naming and behaviour for Set, Value, Changed and Bind across widgets.
- Predictable nil handling; documented zero values; consistent callback semantics.
- Exported structs with many fields are convenient but hard to evolve: weigh invariants
  and future internal changes. No dependence on undocumented implementation details.
- Keep a compatibility checklist and update it as the API changes.

## Accessibility

State the support per platform plainly; never imply equal support where there is none.

- Have: semantic widget tree, Windows MSAA (NVDA tested), opt-in UI Automation, Linux
  AT-SPI and macOS NSAccessibility providers (written, not yet tried with Orca or
  VoiceOver), live announcements, high contrast, system text scaling, a11y testing
  through `Sim`.
- Verify with real assistive technology: Orca, VoiceOver, Narrator; keyboard-only
  operation of every interactive widget; screen-reader behaviour of dialogs, menus,
  tables and dynamic content; focus announcements and restoration; correct names,
  roles, values and descriptions.
- Full native integration on every OS is not a hard 1.0 blocker if it would delay the
  release a lot, but the supported story must be explicit.

## Performance and resources

Measure, do not guess: write a benchmark, find the real bottleneck, keep the benchmark
as a regression test.

- Benchmark: large tables, large widget trees, frequent model updates, text-heavy
  views, window resizing, image rendering, repeated popup and dialog creation,
  high-DPI rendering.
- Watch: allocations per frame, GC pressure, image lifetime, needless redraws, whether
  background model updates can overwhelm the UI goroutine.
- The 50,000-row table test is the model to extend to the rest of the toolkit.
