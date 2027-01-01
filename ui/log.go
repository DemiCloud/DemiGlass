package ui

import (
	"fmt"
	"os"
	"time"
)

// envLog opens the file named by $DEMIGLASS_LOG for appending, if set.
func envLog() *os.File {
	p := os.Getenv("DEMIGLASS_LOG")
	if p == "" {
		return nil
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil
	}
	return f
}

// logf writes one diagnostic line, stamped with the time in milliseconds, to
// Config.Log. It costs nothing when logging is off.
func (a *App) logf(area, format string, args ...any) {
	if a.cfg.Log == nil {
		return
	}
	_, _ = fmt.Fprintf(a.cfg.Log, "%s %-5s %s\n", time.Now().Format("15:04:05.000"), area, fmt.Sprintf(format, args...))
}
