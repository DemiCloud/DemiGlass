package ui

import (
	"bytes"
	"os"
	"runtime"
	"strconv"
	"sync/atomic"
)

// checkThread turns on the UI-goroutine check: App methods documented as
// "call on the UI goroutine" panic when called from another one. Sim turns it
// on; set DEMIGLASS_CHECK_THREAD=1 to use it in a real app. Off, it costs one
// atomic load.
var checkThread atomic.Bool

func init() { checkThread.Store(os.Getenv("DEMIGLASS_CHECK_THREAD") == "1") }

// goid is the calling goroutine's id.
func goid() uint64 {
	var b [32]byte
	s := bytes.TrimPrefix(b[:runtime.Stack(b[:], false)], []byte("goroutine "))
	n, _ := strconv.ParseUint(string(s[:bytes.IndexByte(s, ' ')]), 10, 64)
	return n
}

// markUI records the calling goroutine as the UI goroutine; drain calls it
// each frame.
func (a *App) markUI() {
	if checkThread.Load() {
		a.uiG.Store(goid())
	}
}

// assertUI panics when checking is on and the caller is not the UI goroutine.
func (a *App) assertUI(name string) {
	if !checkThread.Load() {
		return
	}
	if u := a.uiG.Load(); u != 0 && u != goid() {
		panic("ui: " + name + " called off the UI goroutine; use App.Post")
	}
}
