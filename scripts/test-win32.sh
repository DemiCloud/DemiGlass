#!/bin/sh
# Run the ui tests as a real Windows binary from WSL (via interop).
# usage: scripts/test-win32.sh [-test.run Win32 -test.v ...]
set -e
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
root=$(cd "$(dirname "$0")/.." && pwd)
(cd "$root" && GOOS=windows go test -c -o "$dir/ui.test.exe" ./ui)
cd "$dir"
DEMIGLASS_TEST_WINDOWS=1 WSLENV=DEMIGLASS_TEST_WINDOWS ./ui.test.exe "$@"
