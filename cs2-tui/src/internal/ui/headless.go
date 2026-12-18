package ui

import (
	"context"
	"fmt"
	"io"
	"time"
)

// RunHeadless runs the core without a terminal: listener, log setup, local
// log import, and every second a rebuild. When the stats changed and at least
// interval passed since the last print, the scoreboard is written to w.
// It returns when ctx is done.
func RunHeadless(ctx context.Context, a *App, w io.Writer, interval time.Duration) {
	a.Start()
	var lastPrint time.Time
	var pending bool
	var logVer uint64
	printed := 0
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		if v := a.Log.Version(); v != logVer {
			entries := a.Log.Last(400)
			n := int(v - logVer)
			if n < len(entries) {
				entries = entries[len(entries)-n:]
			}
			for _, e := range entries {
				fmt.Fprintf(w, "%s %s\n", e.Time.Format("15:04:05"), e.Text)
			}
			logVer = v
		}
		m, changed := a.Rebuild(false)
		if changed {
			pending = true
		}
		if pending && (printed == 0 || time.Since(lastPrint) >= interval) {
			fmt.Fprintf(w, "\n=== %s  (%d regels) ===\n%s", time.Now().Format("15:04:05"), a.Store.Len(), BoardText(m))
			lastPrint, pending = time.Now(), false
			printed++
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
