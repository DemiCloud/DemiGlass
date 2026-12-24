# DemiGlass

Pure-Go desktop GUI toolkit (Windows, Linux Wayland/X11, macOS, terminal), MIT, pre-1.0.
The GUI is a tool; the application is the product. Not a game engine or a web renderer.

## Hard rules

- Pure Go, `CGO_ENABLED=0`. Third-party deps only if pure Go and clearly worth it.
- No embedded browser, no heavyweight runtime, no wrapper over an existing GUI framework.
- No back-compat before 1.0: never keep or add API for compatibility's sake.
- Keep the API small and plain: simplicity, usability and performance first, Win32-like controls.
- Never put real names, personal emails or internal hosts in the repo; use Alice/Bob and example.com.
- Commit, tag and push only when the user says so. Status and handoffs go in `.scratch/`, never here.

## Commands

- `go vet ./... && go test ./...` (also `-tags tui`); `xvfb-run -a go test ./ui` for the X11 smoke test.
- Cross-build check: `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build ./...` (windows, linux, darwin).

## Layout

- `ui/`: the toolkit (widgets, layout, painter, a11y, `Sim` test harness, backends `backend_*.go`).
- `audio/`, `gamepad/`: pure-Go sound and controller input. `cmd/`: tools. `examples/gallery`: demo app.
- `.wiki/`: the GitHub wiki, its own git repo; update it with README when docs change.

## Read when relevant

| Situation | File |
|---|---|
| Deciding scope, adding a dependency, stating the project's purpose | `docs/dev/principles.md` |
| Adding or changing a widget, API, a11y or perf-sensitive code; writing tests | `docs/dev/quality-bar.md` |
| Widget behaviour, backends, accessibility, roadmap | `.wiki/Design.md`, `.wiki/Backend-Design.md`, `.wiki/Roadmap.md` |
