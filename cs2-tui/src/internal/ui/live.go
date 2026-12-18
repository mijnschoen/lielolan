package ui

import (
	"context"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"lielolan/cs2tui/internal/control"
	"lielolan/cs2tui/internal/logline"
	"lielolan/cs2tui/internal/presets"
	"lielolan/cs2tui/internal/stats"
	"lielolan/cs2tui/internal/store"
	"lielolan/cs2tui/internal/vote"
)

// Demo commands (PLAN §1 "Demo"; test thuis).
const (
	DemoOnStage1  = "tv_enable 1; tv_delay 0"
	DemoOffStage1 = "tv_enable 0"
)

// liveState is what the tool knows about the running game from the live log
// stream and its own switches.
type liveState struct {
	mode      vote.Option // current mode (ModeKey/FunKey/Players; Map = current map)
	modeKnown bool
	recording bool
}

// initLive prepares the vote runner, the packages and the demo setting.
// Called by NewApp.
func (a *App) initLive() {
	a.cmdQ = make(chan queued, 256)
	a.liveFrom = a.Store.LastSeq()
	clock := a.opts.Clock
	if clock == nil {
		clock = vote.RealClock{}
	}
	a.Vote = vote.NewRunner(vote.Deps{
		Clock: clock,
		Say: func(lines []string) {
			for _, l := range lines {
				a.queue("say " + l)
			}
		},
		Switch: a.switchOption,
		Rand:   rand.IntN,
		Logf:   func(f string, args ...any) { a.Log.Add(KindInfo, f, args...) },
	})
	pk, problems, err := vote.LoadPackages(a.PackagesPath())
	if err != nil {
		a.Log.Add(KindError, "Stempakketten: %v", err)
	}
	for _, p := range problems {
		a.Log.Add(KindError, "%s: %s (overgeslagen)", vote.PackagesFileName, p)
	}
	a.packages = pk
	a.live.mode = vote.Option{ModeKey: presets.ModeComp24.Key}
	if a.cfg.Demo {
		a.Ctrl.SetStage1Extra(DemoOnStage1)
	}
}

// startLive starts the command queue, the store watcher and the vote timer.
func (a *App) startLive() {
	a.liveOnce.Do(func() {
		go a.runQueue()
		go vote.Watch(a.ctx, a.Store, a.liveFrom, a.onLive)
		go a.watchStream()
		go func() {
			t := time.NewTicker(250 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-a.ctx.Done():
					return
				case <-t.C:
					a.Vote.Tick()
				}
			}
		}()
	})
}

// queued is an RCON command for the queue, or (done != nil) a barrier.
type queued struct {
	cmd  string
	done chan struct{}
}

// queue sends an RCON command in order, without blocking the caller.
func (a *App) queue(cmd string) {
	select {
	case a.cmdQ <- queued{cmd: cmd}:
	default:
		a.Log.Add(KindError, "Wachtrij vol; niet verstuurd: %s", cmd)
	}
}

// drainQueue waits until all queued commands are sent (e.g. the vote result
// before the switch).
func (a *App) drainQueue(ctx context.Context) {
	done := make(chan struct{})
	select {
	case a.cmdQ <- queued{done: done}:
	case <-ctx.Done():
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (a *App) runQueue() {
	for {
		select {
		case <-a.ctx.Done():
			return
		case q := <-a.cmdQ:
			if q.done != nil {
				close(q.done)
				continue
			}
			cmd := q.cmd
			ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
			if _, err := a.Ctrl.Send(ctx, cmd); err != nil {
				a.Log.Add(KindError, "RCON %q mislukt: %v", shorten(cmd, 50), err)
			}
			cancel()
		}
	}
}

// onLive handles new store records: chat votes, current map, demo.
func (a *App) onLive(recs []store.Record) {
	a.Vote.Feed(recs)
	for _, r := range recs {
		if r.Source != store.SourceHTTP {
			continue // only the live stream (no reactions to imported files)
		}
		switch ev := logline.ParseText(r.Text).(type) {
		case logline.LoadingMap:
			a.setCurrentMap(ev.Map)
		case logline.WorldTrigger:
			if ev.Name == "Match_Start" {
				if ev.Map != "" {
					a.setCurrentMap(ev.Map)
				}
				a.demoMatchStart(ev.Map, r.Time)
			}
		case logline.GameOver:
			a.demoGameOver()
		}
	}
}

func (a *App) setCurrentMap(mp string) {
	a.mu.Lock()
	a.live.mode.Map = mp
	a.mu.Unlock()
}

// SetCurrent records the mode and map after a successful switch.
func (a *App) SetCurrent(o vote.Option) {
	a.mu.Lock()
	a.live.mode = vote.Option{ModeKey: o.ModeKey, Map: o.Map, FunKey: o.FunKey, Players: o.Players}
	a.live.modeKnown = true
	a.mu.Unlock()
}

// Current returns the current mode (as an Option) and whether the tool itself
// switched to it (otherwise the mode is a guess: competitive 24).
func (a *App) Current() (vote.Option, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.live.mode, a.live.modeKnown
}

var demoNameRe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// DemoName is the tv_record file name for a match.
func DemoName(mapName string, t time.Time) string {
	mp := demoNameRe.ReplaceAllString(filepath.Base(strings.ReplaceAll(mapName, "\\", "/")), "_")
	if mp == "" || mp == "." {
		mp = "map"
	}
	return "lielolan_" + mp + "_" + t.Format("20060102-150405")
}

func (a *App) demoMatchStart(mapName string, t time.Time) {
	a.mu.Lock()
	on, was := a.cfg.Demo, a.live.recording
	if mapName == "" {
		mapName = a.live.mode.Map
	}
	if on {
		a.live.recording = true
	}
	a.mu.Unlock()
	if !on {
		return
	}
	if was {
		a.queue("tv_stoprecord")
	}
	name := DemoName(mapName, t)
	a.queue("tv_record " + name)
	a.Log.Add(KindInfo, "Demo: opname gestart (%s.dem, test thuis).", name)
}

func (a *App) demoGameOver() {
	a.mu.Lock()
	on, was := a.cfg.Demo, a.live.recording
	a.live.recording = false
	a.mu.Unlock()
	if on || was {
		a.queue("tv_stoprecord")
		a.Log.Add(KindInfo, "Demo: opname gestopt.")
	}
}

// demoChanged is called by UpdateConfig when the demo switch changed.
func (a *App) demoChanged(on bool) {
	if on {
		a.Ctrl.SetStage1Extra(DemoOnStage1)
		a.Log.Add(KindInfo, "Demo aan: tv_enable 1 bij de volgende modus- of mapwissel; opname bij Match_Start (test thuis).")
	} else {
		a.Ctrl.SetStage1Extra(DemoOffStage1)
		a.Log.Add(KindInfo, "Demo uit: tv_enable 0 bij de volgende wissel.")
	}
}

// Progress logs control progress messages.
func (a *App) Progress() control.Progress {
	return func(ph control.Phase, msg string) {
		k := KindProgress
		if ph == control.PhaseWarning {
			k = KindError
		}
		a.Log.Add(k, "%s", msg)
	}
}

// switchOption executes a vote winner via control (stage 1, wait, stage 2, log setup).
func (a *App) switchOption(o vote.Option) error {
	m, p, err := o.Resolve()
	if err != nil {
		return err
	}
	a.busy.Add(1)
	defer a.busy.Add(-1)
	wctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	a.drainQueue(wctx) // chat messages first
	cancel()
	if err := a.Ctrl.Mode(a.ctx, m, o.Map, p, a.Progress()); err != nil {
		return err
	}
	a.SetCurrent(o)
	return nil
}

// PackagesPath is the path of the package list of the vote.
func (a *App) PackagesPath() string { return filepath.Join(a.DataDir, vote.PackagesFileName) }

// Packages returns a copy of the package list.
func (a *App) Packages() []vote.Option {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]vote.Option(nil), a.packages...)
}

// SetPackages saves a new package list.
func (a *App) SetPackages(list []vote.Option) error {
	a.mu.Lock()
	a.packages = append([]vote.Option(nil), list...)
	a.mu.Unlock()
	return vote.SavePackages(a.PackagesPath(), list)
}

// StreamOK reports whether live log lines arrived recently (needed for the vote).
func (a *App) StreamOK() bool {
	st := a.In.Status()
	return !st.HTTPLastAt.IsZero() && time.Since(st.HTTPLastAt) < 2*time.Minute
}

// StartVote starts a chat vote.
func (a *App) StartVote(kind vote.Kind, opts []vote.Option, dur time.Duration) error {
	set := vote.DefaultSettings()
	if dur > 0 {
		set.Duration = dur
	}
	return a.Vote.Start(kind, opts, set, a.Store.LastSeq(), a.In.Status().LastLineAt)
}

// AddManualResult stores a manual match result as a LIELO_MANUAL line.
func (a *App) AddManualResult(mapName string, scoreA, scoreB int, at time.Time) error {
	mm := stats.Manual{Kind: stats.ManualResultKind, Map: mapName, ScoreA: scoreA, ScoreB: scoreB,
		Entry: stats.NewEntryToken()} // unique per entry, so a withdrawn twin does not hide this one
	if err := mm.Validate(); err != nil {
		return err
	}
	if _, err := a.Store.Append([]store.RawLine{mm.RawLine(at)}); err != nil {
		return err
	}
	a.Log.Add(KindInfo, "Handmatige uitslag opgeslagen: %s", mm.Text())
	return nil
}

// CancelManualResult withdraws a manual result (match ID of the manual match).
func (a *App) CancelManualResult(id string, at time.Time) error {
	mm := stats.Manual{Kind: stats.ManualCancelKind, ID: id}
	if err := mm.Validate(); err != nil {
		return err
	}
	if _, err := a.Store.Append([]store.RawLine{mm.RawLine(at)}); err != nil {
		return err
	}
	a.Log.Add(KindInfo, "Handmatige uitslag ingetrokken: %s", id)
	return nil
}

var manualRe = regexp.MustCompile(`^(\S+)\s+(\d{1,3})\s*[- ]\s*(\d{1,3})(?:\s+(\d{1,2})[:.](\d{2}))?$`)

// ParseManualInput reads "map scoreA scoreB [UU:MM]" (also "map 13-9").
// Without a time the line gets now; a time later than now means yesterday.
func ParseManualInput(s string, now time.Time) (mapName string, a, b int, at time.Time, err error) {
	m := manualRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", 0, 0, now, fmt.Errorf("verwacht: map scoreA scoreB [uu:mm], bijv. de_dust2 13 9")
	}
	fmt.Sscan(m[2], &a)
	fmt.Sscan(m[3], &b)
	at = now
	if m[4] != "" {
		var hh, mm int
		fmt.Sscan(m[4], &hh)
		fmt.Sscan(m[5], &mm)
		if hh > 23 || mm > 59 {
			return "", 0, 0, now, fmt.Errorf("ongeldige tijd %s:%s", m[4], m[5])
		}
		at = time.Date(now.Year(), now.Month(), now.Day(), hh, mm, 0, 0, now.Location())
		if at.After(now) {
			at = at.AddDate(0, 0, -1)
		}
	}
	return m[1], a, b, at, nil
}
