package control

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"lielolan/cs2tui/internal/presets"
	"lielolan/cs2tui/internal/rcon"
	"lielolan/cs2tui/internal/rcon/rcontest"
)

func setup(t *testing.T) (*Controller, *rcontest.Server) {
	t.Helper()
	s, err := rcontest.Start("pw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	cl := rcon.New(s.Addr(), "pw")
	cl.FirstTimeout = 200 * time.Millisecond
	cl.MoreTimeout = 30 * time.Millisecond
	cl.AuthTimeout = time.Second
	t.Cleanup(func() { cl.Close() })
	c := New(cl)
	c.SetTiming(Timing{MinWait: 10 * time.Millisecond, MaxWait: 3 * time.Second, Poll: 10 * time.Millisecond,
		Settle: 5 * time.Millisecond, Attempt: time.Second, Second: 10 * time.Millisecond})
	c.SetTeams("Zolder", `Kel"der;`)
	return c, s
}

type recorder struct {
	mu     sync.Mutex
	phases []Phase
}

func (r *recorder) progress(p Phase, _ string) {
	r.mu.Lock()
	r.phases = append(r.phases, p)
	r.mu.Unlock()
}

func TestSwitchModeOrder(t *testing.T) {
	c, s := setup(t)
	c.SetLogURL("http://127.0.0.1:27080/log/abc")
	// Server laadt de map: de verbinding valt weg en "status" faalt eerst twee keer.
	s.On("status", rcontest.Drop, rcontest.Silent)
	var rec recorder
	if err := c.Competitive(context.Background(), 24, "de_inferno", rec.progress); err != nil {
		t.Fatal(err)
	}
	rules := presets.CompRules(24, "Zolder", "Kelder")
	want := []string{
		presets.Reset + "; game_type 0; game_mode 1; changelevel de_inferno",
		"status", "status", "status",
		rules,
		`log on; sv_logfile 1; mp_logdetail 3; logaddress_delall_http; logaddress_add_http "http://127.0.0.1:27080/log/abc"`,
	}
	if got := s.Commands(); !reflect.DeepEqual(got, want) {
		t.Fatalf("commando's:\n%s\nverwacht:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	wantPh := []Phase{PhaseLoad, PhaseWait, PhaseRules, PhaseLogSetup, PhaseDone}
	if !reflect.DeepEqual(rec.phases, wantPh) {
		t.Fatalf("fasen %v", rec.phases)
	}
	if r, _ := c.LastRules(); r != rules {
		t.Fatal("LastRules niet bijgewerkt")
	}
}

func TestSwitchWithoutLogURLAndWorkshop(t *testing.T) {
	c, s := setup(t)
	c.SetStage1Extra("tv_enable 1; tv_delay 0")
	w := presets.Workshop[3] // awp_lego_2: casual met extra commando
	if err := c.Workshop(context.Background(), w, nil); err != nil {
		t.Fatal(err)
	}
	got := s.CommandsExcept("status")
	if len(got) != 2 {
		t.Fatalf("verwacht stap 1 en 2, geen logsetup: %q", got)
	}
	if !strings.HasSuffix(got[0], "; game_type 0; game_mode 0; tv_enable 1; tv_delay 0; host_workshop_map "+w.ID) {
		t.Fatalf("stap 1: %s", got[0])
	}
	if !strings.HasSuffix(got[1], "mp_friendlyfire 0; "+w.Cmd+"; mp_warmup_end") {
		t.Fatalf("stap 2: %s", got[1])
	}
}

func TestModes(t *testing.T) {
	c, s := setup(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(c.ArmsRace(ctx, "ar_baggage", nil))
	must(c.Deathmatch(ctx, "de_dust2", nil))
	must(c.Fun(ctx, "5", "de_mirage", nil))
	must(c.Wingman(ctx, "de_nuke", nil))
	must(c.Retakes(ctx, 7, "de_cache", nil))
	got := s.CommandsExcept("status")
	checks := []struct {
		i    int
		want string
	}{
		{0, "game_type 1; game_mode 0; changelevel ar_baggage"},
		{1, presets.Base + "; mp_warmup_end"},
		{2, "game_type 1; game_mode 2; changelevel de_dust2"},
		{3, "mp_teammates_are_enemies 1"},
		{4, "game_type 0; game_mode 0; changelevel de_mirage"},
		{5, "sv_gravity 250"},
		{6, "game_type 0; game_mode 2; changelevel de_nuke"},
		{7, `mp_teamname_2 "Kelder"`},
		{8, "game_type 0; game_mode 5; changelevel de_cache"},
		{9, "mp_retake_t_count 3; mp_retake_ct_count 4"},
	}
	if len(got) != 10 {
		t.Fatalf("%d commando's: %q", len(got), got)
	}
	for _, ch := range checks {
		if !strings.Contains(got[ch.i], ch.want) {
			t.Errorf("commando %d mist %q: %s", ch.i, ch.want, got[ch.i])
		}
	}
	if err := c.Retakes(ctx, 3, "de_cache", nil); err == nil {
		t.Error("3 spelers moet fout geven")
	}
	if err := c.ArmsRace(ctx, "de_dust2; quit", nil); err == nil {
		t.Error("mapnaam met ; moet fout geven")
	}
	if err := c.Fun(ctx, "9", "de_dust2", nil); err == nil {
		t.Error("onbekende fun-ronde moet fout geven")
	}
}

func TestSimpleCommandsAndReapply(t *testing.T) {
	c, s := setup(t)
	ctx := context.Background()
	if _, err := c.ReapplyRules(ctx); !errors.Is(err, ErrNoRules) {
		t.Fatalf("verwacht ErrNoRules, kreeg %v", err)
	}
	c.EndWarmup(ctx)
	c.Pause(ctx)
	c.Unpause(ctx)
	c.Restart(ctx)
	c.SwapTeams(ctx)
	c.KickBots(ctx)
	c.ApplyRules(ctx, "regels")
	u, _ := presets.FindOption(presets.Uneven, "1")
	c.Uneven(ctx, "1")
	c.ReapplyRules(ctx)
	off, _ := presets.FindOption(presets.Uneven, "0")
	c.Uneven(ctx, "0")
	c.ReapplyRules(ctx)
	c.Uneven(ctx, "2")
	c.ArmsRace(ctx, "ar_shoots", nil) // wissel zet de [O]-keuze uit
	c.ReapplyRules(ctx)
	want := []string{CmdEndWarmup, CmdPause, CmdUnpause, CmdRestart, CmdSwapTeams, CmdKickBots, "regels",
		u.Cmd, "regels; " + u.Cmd, off.Cmd, "regels"}
	got := s.CommandsExcept("status")
	if !reflect.DeepEqual(got[:len(want)], want) {
		t.Fatalf("commando's:\n%q\nverwacht:\n%q", got[:len(want)], want)
	}
	if last := got[len(got)-1]; last != presets.Base+"; mp_warmup_end" {
		t.Fatalf("[A] na wissel: %q", last)
	}
}

func TestCustomLieloWait(t *testing.T) {
	c, s := setup(t)
	c.SetLogURL("http://h:1/log/x")
	s.On("status", rcontest.Drop)
	line := presets.Reset + "; game_type 0; game_mode 1; changelevel de_train; lielo_wait 2; " + presets.Base + "; mp_warmup_end"
	t0 := time.Now()
	if _, err := c.Custom(context.Background(), line, nil); err != nil {
		t.Fatal(err)
	}
	if time.Since(t0) < 20*time.Millisecond {
		t.Fatal("lielo_wait 2 moet minstens 2 eenheden wachten")
	}
	got := s.CommandsExcept("status")
	want := []string{presets.Reset + "; game_type 0; game_mode 1; changelevel de_train", presets.Base + "; mp_warmup_end", LogSetupCommand("http://h:1/log/x")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("commando's:\n%q", got)
	}
	if r, _ := c.LastRules(); r != presets.Base+"; mp_warmup_end" {
		t.Fatalf("LastRules %q", r)
	}
	// Zonder lielo_wait: gewoon versturen, uitvoer terug.
	out, err := c.Custom(context.Background(), "echo hoi", nil)
	if err != nil || out != "hoi" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestSplitLieloWait(t *testing.T) {
	a, n, b, ok := SplitLieloWait("x 1; changelevel y;lielo_wait 12 ; z 2; lielo_wait 3; w")
	if !ok || a != "x 1; changelevel y" || n != 12 || b != "z 2" {
		t.Fatalf("%q %d %q %v", a, n, b, ok)
	}
	if _, _, _, ok := SplitLieloWait("mp_restartgame 3"); ok {
		t.Fatal("geen lielo_wait")
	}
}

func TestServerNeverReady(t *testing.T) {
	c, s := setup(t)
	c.SetTiming(Timing{MinWait: 0, MaxWait: 80 * time.Millisecond, Poll: 20 * time.Millisecond, Attempt: time.Second})
	for i := 0; i < 20; i++ {
		s.On("status", rcontest.Drop)
	}
	var rec recorder
	// Zoals de .bat: na de time-out worden de regels toch geprobeerd.
	if err := c.ArmsRace(context.Background(), "ar_pool_day", rec.progress); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rec.phases, []Phase{PhaseLoad, PhaseWait, PhaseWarning, PhaseRules, PhaseDone}) {
		t.Fatalf("fasen %v", rec.phases)
	}
}

func TestCancelDuringWaitAndBusy(t *testing.T) {
	c, _ := setup(t)
	c.SetTiming(Timing{MinWait: 5 * time.Second, MaxWait: 5 * time.Second, Poll: time.Second, Attempt: time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	started := make(chan struct{})
	go func() {
		done <- c.ArmsRace(ctx, "ar_shoots", func(p Phase, _ string) {
			if p == PhaseWait {
				close(started)
			}
		})
	}()
	<-started
	if err := c.Deathmatch(context.Background(), "de_dust2", nil); !errors.Is(err, ErrBusy) {
		t.Fatalf("verwacht ErrBusy, kreeg %v", err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("verwacht Canceled, kreeg %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("annuleren werkt niet")
	}
}

func TestStage1Failure(t *testing.T) {
	cl := rcon.New("127.0.0.1:1", "x")
	c := New(cl)
	if err := c.ArmsRace(context.Background(), "ar_shoots", nil); err == nil || !strings.Contains(err.Error(), "stap 1") {
		t.Fatalf("verwacht fout in stap 1, kreeg %v", err)
	}
}
