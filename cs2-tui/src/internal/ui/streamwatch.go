package ui

import (
	"context"
	"regexp"
	"strconv"
	"time"

	"lielolan/cs2tui/internal/config"
)

// Log stream watchdog (review stap 9, R5): after a map switch outside the
// tool (.bat, console, in-game vote) the server may stop posting logs. If the
// stream is silent while RCON works and there are players, the tool sends the
// log setup again by itself: at most once per StreamResend, never blocking
// the UI (own goroutine).

const (
	defStreamCheck  = 15 * time.Second
	defStreamQuiet  = 90 * time.Second
	defStreamResend = 2 * time.Minute
)

var statusPlayersRe = regexp.MustCompile(`(?i)players\s*:\s*(\d+)\s+humans?\s*,\s*(\d+)\s+bots?`)

// statusPlayers reads "players : 2 humans, 1 bots" from the status output;
// ok is false if the line is missing (unknown format).
func statusPlayers(out string) (n int, ok bool) {
	m := statusPlayersRe.FindStringSubmatch(out)
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	return h + b, true
}

func (a *App) watchStream() {
	every := a.opts.StreamCheck
	if every <= 0 {
		every = defStreamCheck
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
			a.checkStream(time.Now())
		}
	}
}

// checkStream does one watchdog check (called from watchStream).
func (a *App) checkStream(now time.Time) {
	quiet, gap := a.opts.StreamQuiet, a.opts.StreamResend
	if quiet <= 0 {
		quiet = defStreamQuiet
	}
	if gap <= 0 {
		gap = defStreamResend
	}
	if a.Config().Role != config.RoleStats || a.LogURL() == "" || a.Busy() > 0 {
		return
	}
	if ok, _ := a.RCONStatus(); !ok {
		return
	}
	last := a.startedAt
	if h := a.In.Status().HTTPLastAt; h.After(last) {
		last = h
	}
	if a.lastResend.After(last) {
		last = a.lastResend
	}
	if now.Sub(last) < quiet || (!a.lastResend.IsZero() && now.Sub(a.lastResend) < gap) {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	out, err := a.Ctrl.Send(ctx, "status")
	if err != nil {
		return
	}
	if n, ok := statusPlayers(out); ok && n == 0 {
		return // empty server: no logs is normal
	}
	a.lastResend = now
	a.Log.Add(KindError, "Logstroom al %s stil terwijl er spelers zijn: logsetup automatisch opnieuw verstuurd.", ago(now.Sub(last)))
	a.SendLogSetup(ctx)
}
