# Principles

## Purpose

DemiGlass exists to make building native desktop applications in Go straightforward.

It is not a game engine, a web rendering platform, or an abstraction over an existing
heavyweight GUI framework. It provides reusable UI components, consistent application
behaviour and cross-platform rendering, so the application developer stays focused on
the application itself.

The GUI is a tool. The application is the product.

## Architectural constraints

- Pure Go; no cgo.
- Minimal external dependencies (pure Go only).
- No embedded browser engine.
- No mandatory heavyweight runtime.
- Native window integration.
- Consistent toolkit-level widgets and behaviour.
- Terminal support as a first-class backend.
- Application-oriented rather than graphics-oriented APIs.

## Rendering

The software renderer is deliberate: consistent output, portability and no cgo matter
more than GPU speed. Do not move toward GPU acceleration on theoretical grounds; only
measured bottlenecks justify changing the renderer (see `quality-bar.md`).

## Origin

DemiGlass started because we needed a GUI toolkit that did not exist in the form we
wanted: native Go applications without cgo, without an embedded browser, without a game
engine, and without a complex framework to fight. We tried the alternatives and built
applications on Win32 and SDL. Eventually, maintaining application-specific GUI
implementations cost more than building the infrastructure once. So we built DemiGlass.
