package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"lielolan/cs2tui/internal/config"
	"lielolan/cs2tui/internal/stats"
	"lielolan/cs2tui/internal/store"
)

func countLogSetups(cmds []string) int {
	n := 0
	for _, c := range cmds {
		if strings.Contains(c, "logaddress_add_http") {
			n++
		}
	}
	return n
}

// R5: silent log stream + RCON ok + players -> log setup again (rate-limited).
func TestStreamWatchdogResends(t *testing.T) {
	a, srv := newTestApp(t)
	if _, err := a.Ctrl.Send(context.Background(), "echo hoi"); err != nil { // RCON connected
		t.Fatal(err)
	}
	t0 := time.Now()
	a.startedAt = t0
	srv.SetStatus("hostname: LieLoLan\nplayers  : 2 humans, 1 bots (10 max) (not hibernating)")
	check := func(at time.Duration, want int) {
		t.Helper()
		a.checkStream(t0.Add(at))
		if got := countLogSetups(srv.Commands()); got != want {
			t.Fatalf("na %v: %d logsetups, want %d", at, got, want)
		}
	}
	check(60*time.Second, 0)  // not yet silent for 90 s
	check(91*time.Second, 1)  // resend
	check(150*time.Second, 1) // max. once per 2 min
	check(212*time.Second, 2)
	found := false
	for _, e := range a.Log.Last(50) {
		found = found || strings.Contains(e.Text, "automatisch opnieuw verstuurd")
	}
	if !found {
		t.Fatal("geen melding in het Log")
	}
	// Empty server: silence is normal, nothing sent.
	srv.SetStatus("players : 0 humans, 0 bots (10 max)")
	check(500*time.Second, 2)
	// Fresh stream: nothing sent.
	srv.SetStatus("players : 2 humans, 0 bots (10 max)")
	if _, err := a.In.IngestHTTPBody([]byte("12/19/2026 - 20:00:00.000 - World triggered \"Round_Start\"\n")); err != nil {
		t.Fatal(err)
	}
	a.lastResend = time.Time{}
	a.startedAt = time.Now().Add(-time.Hour)
	a.checkStream(time.Now().Add(10 * time.Second))
	if got := countLogSetups(srv.Commands()); got != 2 {
		t.Fatalf("verse stroom: %d", got)
	}
	// Role bediening: never.
	a.UpdateConfig(func(c *config.Config) error { c.Role = config.RoleControl; return nil })
	a.checkStream(time.Now().Add(time.Hour))
	if got := countLogSetups(srv.Commands()); got != 2 {
		t.Fatalf("bediening: %d", got)
	}
}

// R5: the watchdog runs by itself in the background (short intervals).
func TestStreamWatchdogGoroutine(t *testing.T) {
	a, srv := newTestApp(t)
	a.opts.StreamCheck = 20 * time.Millisecond
	a.opts.StreamQuiet = 100 * time.Millisecond
	a.opts.StreamResend = time.Hour
	srv.SetStatus("players : 1 humans, 0 bots (10 max)")
	if _, err := a.Ctrl.Send(context.Background(), "echo hoi"); err != nil {
		t.Fatal(err)
	}
	a.Start()
	waitFor(t, func() bool { return countLogSetups(srv.Commands()) == 1 })
	time.Sleep(200 * time.Millisecond)
	if got := countLogSetups(srv.Commands()); got != 1 {
		t.Fatalf("rate limit: %d", got)
	}
}

func TestStatusPlayers(t *testing.T) {
	for in, want := range map[string]int{
		"players  : 3 humans, 2 bots (16 max) (not hibernating) (unreserved)": 5,
		"players : 1 human, 0 bots (10 max)":                                  1,
	} {
		if n, ok := statusPlayers(in); !ok || n != want {
			t.Errorf("%q: %d %v", in, n, ok)
		}
	}
	if _, ok := statusPlayers("onbekend formaat"); ok {
		t.Error("onbekend formaat moet ok=false geven")
	}
}

// R1b/R2: warnings and hints appear in Log, status bar, Live and Statistieken.
func TestDupWarningAndNoStatsHint(t *testing.T) {
	a, _ := newTestApp(t)
	m := NewModel(a)
	m.app.Rebuild(true)
	m.sm = a.Model()
	if s := strings.Join(m.liveLines(), "\n"); !strings.Contains(s, "warmup") {
		t.Fatalf("live zonder wedstrijd mist de uitleg:\n%s", s)
	}
	at := time.Date(2026, 12, 19, 21, 0, 0, 0, time.Local)
	var lines []store.RawLine
	add := func(src string, d time.Duration, text string) {
		lines = append(lines, store.RawLine{Time: at.Add(d), Text: text, Source: src})
	}
	add(store.SourceHTTP, 0, `rcon from "127.0.0.1:1": command "game_type 1; game_mode 2; changelevel de_dust2"`)
	add(store.SourceHTTP, time.Second, `Loading map "de_dust2"`)
	if _, err := a.Store.Append(lines); err != nil {
		t.Fatal(err)
	}
	a.Rebuild(true)
	m.sm = a.Model()
	if m.sm.NoStatsMode != stats.ModeDeathmatch {
		t.Fatalf("mode %q", m.sm.NoStatsMode)
	}
	if s := strings.Join(m.liveLines(), "\n") + strings.Join(m.statsLines(), "\n"); strings.Count(s, "Deathmatch") < 2 {
		t.Fatalf("geen DM-melding:\n%s", s)
	}
	// Doubled kills from both sources -> warning once in the Log + status bar.
	lines = nil
	k1 := `"A<2><[U:1:11]><CT>" [0 0 0] killed "B<3><[U:1:12]><TERRORIST>" [1 1 1] with "ak47"`
	k2 := `"A<2><[U:1:11]><CT>" [0 0 0] killed "C<4><[U:1:13]><TERRORIST>" [1 1 1] with "ak47"`
	add(store.SourceHTTP, 10*time.Second, `Loading map "de_mirage"`)
	add(store.SourceHTTP, 20*time.Second, `World triggered "Match_Start" on "de_mirage"`)
	add(store.SourceHTTP, 21*time.Second, `World triggered "Round_Start"`)
	add(store.SourceHTTP, 25*time.Second, k1)
	add(store.SourceHTTP, 26*time.Second, k2)
	add(store.SourceFile, 30*time.Second, k1)
	add(store.SourceFile, 31*time.Second, k2)
	if _, err := a.Store.Append(lines); err != nil {
		t.Fatal(err)
	}
	a.Rebuild(true)
	a.Rebuild(true)
	n := 0
	for _, e := range a.Log.Last(100) {
		if strings.Contains(e.Text, "mogelijke verdubbeling") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d waarschuwingen in het Log", n)
	}
	m.sm = a.Model()
	m.width = 300
	if !strings.Contains(m.statusBar(), "mogelijke verdubbeling") {
		t.Fatalf("statusbalk: %s", m.statusBar())
	}
}
