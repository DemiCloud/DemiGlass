# DemiGlass

Small cross-platform desktop GUI toolkit for Go. No cgo.

Windows and Linux (X11) have native backends: build with `-tags nosdl` for a single static binary. Without the tag, SDL2 is loaded at run time and is the default; `DEMIGLASS_BACKEND=win32` or `x11` picks the native one. See [Backend design](https://github.com/DemiCloud/DemiGlass/wiki/Backend-Design).

> **Unstable.** Pre-1.0: the API changes without notice and without backwards compatibility until v1.0.

- Repo: https://github.com/DemiCloud/DemiGlass
- Wiki: https://github.com/DemiCloud/DemiGlass/wiki
- Design and requirements: [wiki](https://github.com/DemiCloud/DemiGlass/wiki/Design)

Used by (or planned for): AproPoEs, doszer, net-scope.
