package ui

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"lielolan/cs2tui/internal/config"
	"lielolan/cs2tui/internal/control"
	"lielolan/cs2tui/internal/rcon/rcontest"
	"lielolan/cs2tui/internal/stats"
	"lielolan/cs2tui/internal/vote"
)

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *testClock) Add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// newVoteApp is newTestApp with a fake vote clock, a fast RCON client and a
// started App (listener on 127.0.0.1:0).
func newVoteApp(t *testing.T, demo bool) (*App, *rcontest.Server, *testClock) {
	t.Helper()
	srv, err := rcontest.Start(testPW)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	host, port, _ := strings.Cut(srv.Addr(), ":")
	dir := t.TempDir()
	ini := filepath.Join(dir, config.FileName)
	d := "uit"
	if demo {
		d = "aan"
	}
	text := fmt.Sprintf("Server=%s\r\nPort=%s\r\nPassword=%s\r\nRole=stats\r\nSecret=test42\r\nDemo=%s\r\n", host, port, testPW, d)
	if err := os.WriteFile(ini, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	clk := &testClock{t: time.Date(2026, 12, 19, 21, 0, 0, 0, time.Local)}
	a, err := NewApp(Options{ConfigPath: ini, ListenAddr: "127.0.0.1:0", NoServerLogs: true, NoLogSetup: true, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.exec.c.MoreTimeout = 20 * time.Millisecond
	a.Ctrl.SetTiming(control.Timing{MinWait: 10 * time.Millisecond, MaxWait: 3 * time.Second, Poll: 20 * time.Millisecond,
		Settle: 10 * time.Millisecond, Attempt: 2 * time.Second, Second: 10 * time.Millisecond})
	a.Start()
	return a, srv, clk
}

func postLines(t *testing.T, a *App, lines ...string) {
	t.Helper()
	addr, _ := a.ListenStatus()
	resp, err := http.Post("http://"+addr+"/log/test42", "text/plain", strings.NewReader(strings.Join(lines, "\n")+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func logLine(sec int, text string) string {
	return fmt.Sprintf("12/19/2026 - 21:00:%02d.000 - %s", sec, text)
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !f() {
		if time.Now().After(deadline) {
			t.Fatalf("time-out: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func hasCmd(srv *rcontest.Server, want string) bool {
	for _, c := range srv.Commands() {
		if strings.Contains(c, want) {
			return true
		}
	}
	return false
}

// TestVoteScreenMapVote: kind a via the Stemming screen; chat lines via the
// HTTP listener; the winner is switched with stage 1, stage 2 and log setup.
func TestVoteScreenMapVote(t *testing.T) {
	a, srv, clk := newVoteApp(t, false)
	m := NewModel(a)
	postLines(t, a, logLine(0, `Loading map "de_mirage"`),
		logLine(1, `"Henk<3><[U:1:1002]><CT>" say "!2"`)) // before the start: does not count
	eventually(t, "huidige map", func() bool { c, _ := a.Current(); return c.Map == "de_mirage" })

	m.Update(tea.KeyPressMsg{Code: tea.KeyF7})
	if m.Tab() != TabVote {
		t.Fatalf("F7: %d", m.Tab())
	}
	if v := m.View().Content; !strings.Contains(v, "de_mirage") || !strings.Contains(v, "(huidige)") {
		t.Fatalf("scherm:\n%s", v)
	}
	opts := m.voteOptions()
	if got := fmt.Sprintln(len(opts), opts[0].Map, opts[0].Current, opts[1].Map); got != "4 de_mirage true de_dust2\n" {
		t.Fatalf("opties: %s", got)
	}
	press(m, "g")
	sn := a.Vote.Snapshot()
	if !sn.Active || sn.Phase != vote.PhaseRunning {
		t.Fatalf("niet gestart: %q %+v", m.flash, sn)
	}
	postLines(t, a,
		logLine(5, `"Henk<3><[U:1:1002]><CT>" say "!2"`),
		logLine(6, `"Piet<5><[U:1:1004]><CT>" say_team "!2"`),
		logLine(7, `"Klaas<4><[U:1:1003]><TERRORIST>" say "!1"`),
		logLine(8, `"Bot Al<9><BOT><TERRORIST>" say "!1"`),
	)
	eventually(t, "stemmen", func() bool { return fmt.Sprint(a.Vote.Snapshot().Tally) == "[1 2 0 0]" })
	// Host adds a manual vote for option 3 (cursor down 2), then removes it.
	press(m, "down", "down", "+", "-")
	if got := fmt.Sprint(a.Vote.Snapshot().Tally); got != "[1 2 0 0]" {
		t.Fatalf("handmatig: %s", got)
	}
	if v := m.View().Content; !strings.Contains(v, "Henk !2") {
		t.Fatalf("lopend scherm:\n%s", v)
	}
	clk.Add(15 * time.Second)
	a.Vote.Tick()
	clk.Add(15 * time.Second)
	a.Vote.Tick()
	clk.Add(5 * time.Second)
	a.Vote.Tick()
	eventually(t, "wissel klaar", func() bool { return a.Vote.Snapshot().Phase == vote.PhaseDone })
	eventually(t, "logsetup", func() bool { return hasCmd(srv, "logaddress_add_http") })
	got := strings.Join(srv.CommandsExcept("status"), "\n")
	for _, want := range []string{
		"say MAPSTEMMING Typ !1 t/m !4 in de chat. Je hebt 30 s, je laatste stem telt.",
		"say !1 = de_mirage (huidige)",
		"say Tussenstand, nog 15 s:",
		"say Uitslag: !2 de_dust2 wint (2 stem(men)). Wissel over 5 s.",
		"game_mode 1; changelevel de_dust2",
		"mp_maxrounds 24",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ontbreekt %q in\n%s", want, got)
		}
	}
	if c, known := a.Current(); !known || c.Map != "de_dust2" || c.ModeKey != "1" {
		t.Fatalf("huidige na wissel: %+v %v", c, known)
	}
	if strings.Contains(got, "tv_") {
		t.Fatal("demo-commando's terwijl demo uit staat")
	}
}

// TestVoteScreenPackagesAndDecide: kind b, editing a package, direct choice
// by the host and cancelling.
func TestVoteScreenPackagesAndDecide(t *testing.T) {
	a, srv, clk := newVoteApp(t, false)
	m := NewModel(a)
	m.tab = TabVote
	press(m, "k")
	if m.vs.kind != vote.KindPackage || len(m.voteOptions()) != 4 {
		t.Fatalf("soort b: %v %d", m.vs.kind, len(m.voteOptions()))
	}
	// New package; it is checked automatically (5th option).
	press(m, "n")
	typeText(m, "Retakes Nuke | 7 | de_nuke | 6")
	press(m, "enter")
	pk := a.Packages()
	if len(pk) != len(vote.DefaultPackages())+1 || pk[len(pk)-1].Players != 6 || len(m.voteOptions()) != 5 {
		t.Fatalf("pakket: %q %+v", m.flash, pk[len(pk)-1])
	}
	if data, _ := os.ReadFile(a.PackagesPath()); !strings.Contains(string(data), "Retakes Nuke | 7 | de_nuke | 6") {
		t.Fatalf("bestand:\n%s", data)
	}
	// A 6th option is refused.
	press(m, "down", "down", "down", "down", "down", " ")
	if len(m.voteOptions()) != 5 {
		t.Fatalf("6 opties: %d", len(m.voteOptions()))
	}
	// Start and cancel.
	press(m, "enter")
	if a.Vote.Snapshot().Phase != vote.PhaseRunning {
		t.Fatalf("niet gestart: %q", m.flash)
	}
	press(m, "x", "j")
	if a.Vote.Snapshot().Phase != vote.PhaseCancelled {
		t.Fatal("niet afgebroken")
	}
	eventually(t, "say afgebroken", func() bool { return hasCmd(srv, "say Stemming afgebroken door de host.") })
	// Start again; the host picks option 4 (Arms Race Baggage) directly.
	press(m, "enter", "down", "down", "down", "enter", "j")
	sn := a.Vote.Snapshot()
	if sn.Phase != vote.PhaseAnnounced || sn.Winner != 3 {
		t.Fatalf("direct kiezen: %+v", sn)
	}
	clk.Add(5 * time.Second)
	a.Vote.Tick()
	eventually(t, "wissel", func() bool { return a.Vote.Snapshot().Phase == vote.PhaseDone })
	if !hasCmd(srv, "say De host kiest: !4 Arms Race Baggage.") || !hasCmd(srv, "game_type 1; game_mode 0; changelevel ar_baggage") {
		t.Fatalf("commando's: %q", srv.CommandsExcept("status"))
	}
}

// TestDemo: demo on → stage 1 gets tv_enable 1; tv_delay 0, Match_Start →
// tv_record, Game Over → tv_stoprecord; off → tv_enable 0 at the next switch.
func TestDemo(t *testing.T) {
	a, srv, _ := newVoteApp(t, true)
	m := NewModel(a)
	cmd := press(m, "1")
	cmd = press(m, "down", "enter")
	runCmd(t, m, cmd)
	got := strings.Join(srv.CommandsExcept("status"), "; ")
	if !strings.Contains(got, "tv_enable 1; tv_delay 0; changelevel de_inferno") {
		t.Fatalf("stap 1: %q", got)
	}
	postFixture(t, a) // Match_Start 20:02:00, Game Over, Match_Start 20:07:01
	eventually(t, "tv_record 2", func() bool { return hasCmd(srv, "tv_record lielolan_de_inferno_20261219-200701") })
	var tv []string
	for _, c := range srv.Commands() {
		if strings.HasPrefix(c, "tv_") {
			tv = append(tv, c)
		}
	}
	want := "[tv_record lielolan_de_inferno_20261219-200200 tv_stoprecord tv_record lielolan_de_inferno_20261219-200701]"
	if fmt.Sprint(tv) != want {
		t.Fatalf("demo-commando's: %v", tv)
	}
	// Switch off in Instellingen.
	m.tab = TabSettings
	for i, f := range settingFields {
		if f.key == "Demo" {
			m.setSel = i
		}
	}
	press(m, "enter")
	if a.Config().Demo {
		t.Fatal("demo nog aan")
	}
	m.tab = TabControl
	n := len(srv.Commands())
	cmd = press(m, "1")
	cmd = press(m, "enter")
	runCmd(t, m, cmd)
	if c := strings.Join(srv.Commands()[n:], "; "); !strings.Contains(c, "tv_enable 0; changelevel") || strings.Contains(c, "tv_enable 1") {
		t.Fatalf("stap 1 na uit: %q", c)
	}
	if DemoName(`workshop/123/awp lego"`, time.Date(2026, 12, 20, 1, 2, 3, 0, time.Local)) != "lielolan_awp_lego__20261220-010203" {
		t.Fatal(DemoName(`workshop/123/awp lego"`, time.Date(2026, 12, 20, 1, 2, 3, 0, time.Local)))
	}
}

// TestManualResult: M in Statistieken stores a LIELO_MANUAL line; X withdraws it.
func TestManualResult(t *testing.T) {
	a, _ := newTestApp(t)
	m := NewModel(a)
	m.tab = TabStats
	press(m, "m")
	typeText(m, "de_nuke 13 9 21:30")
	cmd := press(m, "enter")
	if cmd == nil {
		t.Fatalf("niet opgeslagen: %q", m.flash)
	}
	m.Update(cmd())
	var man *stats.Match
	for _, x := range m.sm.Matches {
		if x.Status == stats.StatusManual {
			man = x
		}
	}
	if man == nil || man.Map != "de_nuke" || man.ScoreA != 13 || man.ScoreB != 9 || man.Start.Hour() != 21 || man.Start.Minute() != 30 {
		t.Fatalf("handmatige wedstrijd: %+v", man)
	}
	recs := a.Store.All()
	if txt := recs[len(recs)-1].Text; !strings.HasPrefix(txt, `LIELO_MANUAL result map="de_nuke" a=13 b=9 n="`) {
		t.Fatalf("regel %q", txt)
	}
	// Withdraw: match scope, newest = the manual one.
	m.stKind, m.stIdx = 0, len(m.scopes())-1
	press(m, "x")
	cmd = press(m, "j")
	if cmd == nil {
		t.Fatalf("niet ingetrokken: %q", m.flash)
	}
	m.Update(cmd())
	for _, x := range m.sm.Matches {
		if x.Status == stats.StatusManual && !x.Hidden {
			t.Fatalf("nog zichtbaar: %+v", x)
		}
	}
	// Correct: enter it again with the same map and time; it must be visible.
	press(m, "m")
	typeText(m, "de_nuke 13 7 21:30")
	cmd = press(m, "enter")
	if cmd == nil {
		t.Fatalf("correctie niet opgeslagen: %q", m.flash)
	}
	m.Update(cmd())
	vis := 0
	for _, x := range m.sm.Matches {
		if x.Status == stats.StatusManual && !x.Hidden {
			vis++
			if x.ScoreB != 7 {
				t.Fatalf("correctie: %+v", x)
			}
		}
	}
	if vis != 1 {
		t.Fatalf("correctie zichtbaar: %d", vis)
	}
	press(m, "m")
	typeText(m, "de_nuke dertien")
	press(m, "enter")
	if !strings.HasPrefix(m.flash, "Niet opgeslagen") {
		t.Fatal(m.flash)
	}
}
