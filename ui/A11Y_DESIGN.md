# Accessibility design

Goal: screen readers (Narrator, NVDA, Orca, VoiceOver) can read and drive a
DemiGlass window. The window is one pixel surface to the OS, so the toolkit
describes its own controls and each backend translates that to the platform
API. The terminal backend needs none: terminal screen readers read the grid.

## Semantic tree

Each frame the widgets that draw also record a `Node`:

- `Role`: Button, CheckBox, Edit, Text, ...; List, TabList, Table and MenuBar are containers: the nodes drawn inside their rectangle become their children
- `Name`: the label a reader speaks.
- `Value`: current text, for fields.
- `R`: bounds in window pixels.
- state: `Focused`, `Checked`, `Disabled`, `Selected`.
- `Invoke`: what the default action does (click, toggle); may be nil.

The tree is flat (a list in draw order under one window node). Nesting
(menus, tab lists, table cells) can be added per role later.

Recording is off by default. A backend turns it on when an assistive
technology connects (Windows: first `WM_GETOBJECT` for UI Automation), so an
app with no screen reader pays one bool test per widget. When on, `render`
publishes a copy of the frame's nodes under a mutex; the OS calls the
provider from other threads and only ever sees whole frames. Text drawn
inside a control's bounds is dropped from the published tree (the control's
name already says it).

## Platform layers

1. Windows: UI Automation provider in pure Go (COM vtables built with
   `syscall.NewCallback`), answering `WM_GETOBJECT` through
   `UiaReturnRawElementProvider`. Elements: window root plus one per node,
   supporting `IRawElementProviderSimple`, `IRawElementProviderFragment`,
   `IRawElementProviderFragmentRoot`, and the Invoke, Toggle and Value
   patterns, plus Selection, SelectionItem, ExpandCollapse and (read-only)
   RangeValue. Focus changes raise `UiaRaiseAutomationEvent`. It is served
   only with `DEMIGLASS_A11Y=uia`; MSAA is the default until NVDA has been
   checked against it. Missing: `ElementProviderFromPoint`, `SetFocus`,
   RangeValue `SetValue` and TextPattern (so no caret or selection on
   Windows).
2. Linux: AT-SPI over D-Bus (pure Go), `ui/atspi_linux.go`: application, window and one object per node, paths by frame position, window-relative extents; focus and `Announce` events; Action (click) and read-only Text with caret and selection. Joins only when the session reports a screen reader stack enabled (`org.a11y.Status`). Tested against the session bus, not yet against Orca.
3. macOS: NSAccessibility through the purego bridge.
   Done in `ui/a11y_darwin.go`: one NSAccessibilityElement per node under the content view (press action, focus and announcement notifications), recording starts once VoiceOver is on. Written without a Mac at hand and cross-compiled only; needs a VoiceOver pass by a tester.

## Actions

Invoke patterns run `Node.Invoke` on the UI goroutine via `Post`.

## Change events

Nodes have no identity but their place in the frame. After each frame
`diffNodes` (`ui/a11y_change.go`) compares the tree with the last one; the node
at an index counts as the same control if role, parent, ID and name or position
match. Changes of name, value, checked, selected, expanded and enabled go to
the backend: MSAA WinEvents (and UIA property changes when UIA is served),
AT-SPI `PropertyChange`, `StateChanged` and `TextChanged`, and NSAccessibility
notifications. Sliders and progress bars expose AT-SPI's Value interface.

Text fields also report the caret and selection (rune offsets, on the masked
text for passwords): AT-SPI `TextCaretMoved` and `TextSelectionChanged`, and
on macOS the selected-range attributes (UTF-16 units) with the selected-text
notification.

When controls appear, disappear or change places, the backend hears that too:
AT-SPI `ChildrenChanged` (and an `accessible-role` change for a place that now
holds another control), `EVENT_OBJECT_REORDER` and, when UIA is served, a
ChildrenInvalidated structure change on Windows, and the layout-changed
notification on macOS. Focus is reported again if the focused place holds
another control.

Not reported yet: caret or selection movement on Windows.

## Live announcements

`App.Announce(text)` has a listening screen reader speak text without moving
focus; `Toast` calls it. On Windows it raises `EVENT_SYSTEM_ALERT` on a
reserved child id (`alertChild`, far above node indexes, which shift between
frames) whose name is the text and whose role is `ROLE_SYSTEM_ALERT`.

## Regions, expanders, splitters

`Canvas.Region(r, name)` folds the text lines drawn inside r into one node
(name, with the lines as its value) instead of one stop per line. `Expander`
records a button that reports expanded or collapsed; `Splitter` records a
`RoleSplitter` (MSAA separator) whose value is the divider position.

## Descriptions

`Canvas.Tooltip(r, text)` also gives text to the topmost control lying inside
r as `Node.Describe`, served as the MSAA description, so a screen reader can
read the help without a hover.
