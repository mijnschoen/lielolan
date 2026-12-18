package ui

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"lielolan/cs2tui/internal/config"
	"lielolan/cs2tui/internal/stats"
)

// Herstel stap 6, punt 2: one instance per data dir.
func TestDataDirLock(t *testing.T) {
	a, _ := newTestApp(t)
	o := a.opts
	if _, err := NewApp(o); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("tweede instantie: %v", err)
	} else if !strings.Contains(err.Error(), "PID") {
		t.Errorf("melding zonder PID: %v", err)
	}
	a.Close()
	b, err := NewApp(o) // lock released by Close
	if err != nil {
		t.Fatalf("na Close: %v", err)
	}
	b.Close()
	// A stale lock file (crash: file stays, OS lock is gone) does not block.
	if err := os.WriteFile(filepath.Join(a.DataDir, LockFileName), []byte("999999\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := NewApp(o)
	if err != nil {
		t.Fatalf("verouderd lockbestand: %v", err)
	}
	c.Close()
}

// Herstel stap 6, punt 1: a changed setting sends the log setup again.
func TestLogSetupAfterSettingChange(t *testing.T) {
	a, srv := newTestApp(t)
	a.opts.NoLogSetup = false
	a.Start()
	sent := func(secret string) func() bool {
		return func() bool {
			for _, c := range srv.Commands() {
				if strings.Contains(c, `logaddress_add_http "http://127.0.0.1:27080/log/`+secret+`"`) {
					return true
				}
			}
			return false
		}
	}
	waitFor(t, sent("test42")) // start
	if err := a.UpdateConfig(func(c *config.Config) error { c.Secret = "nieuw7"; return nil }); err != nil {
		t.Fatal(err)
	}
	waitFor(t, sent("nieuw7"))
	n := len(srv.Commands())
	// Team name or demo: no log setup.
	if err := a.UpdateConfig(func(c *config.Config) error { c.Team1 = "Zolder"; return nil }); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if m := len(srv.Commands()); m != n {
		t.Errorf("logsetup na teamnaam: %v", srv.Commands()[n:])
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("time-out")
}

// Herstel stap 6, punt 4: listen on loopback only when the log URL is local.
func TestListenAddrLoopback(t *testing.T) {
	a, _ := newTestApp(t)
	a.opts.ListenAddr = ""
	a.mu.Lock()
	defer a.mu.Unlock()
	a.logURL = "http://127.0.0.1:27080/log/x"
	if got := a.listenAddrLocked(); got != "127.0.0.1:27080" {
		t.Errorf("lokaal: %q", got)
	}
	a.logURL = "http://192.168.1.20:27080/log/x"
	if got := a.listenAddrLocked(); got != ":27080" {
		t.Errorf("LAN: %q", got)
	}
	a.logURL = ""
	if got := a.listenAddrLocked(); got != ":27080" {
		t.Errorf("onbekend: %q", got)
	}
}

// Herstel stap 6, punt 3: team names from lielo-cs2.ini everywhere.
func TestTeamNamesFromINI(t *testing.T) {
	a, _ := newTestApp(t)
	a.Start()
	if err := a.UpdateConfig(func(c *config.Config) error { c.Team1, c.Team2 = "Oude Rotten", "Jonge Honden"; return nil }); err != nil {
		t.Fatal(err)
	}
	postFixture(t, a)
	m, _ := a.Rebuild(false)
	if !regexp.MustCompile(`Oude Rotten\s+3 - 1\s+Jonge Honden`).MatchString(BoardText(m)) {
		t.Errorf("scorebord:\n%s", BoardText(m))
	}
	mo := NewModel(a)
	mo.Update(statsMsg{m: m, changed: true})
	mo.tab = TabControl
	if v := mo.View().Content; !strings.Contains(v, "teams: A Oude Rotten / B Jonge Honden") {
		t.Errorf("statusregel:\n%s", v)
	}
	// Players screen key 2 changes Team2 in the ini, stats follow.
	mo.tab = TabPlayers
	press(mo, "2", "ctrl+u")
	for _, r := range "Zolder" {
		mo.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	press(mo, "enter")
	if c := a.Config(); c.Team2 != "Zolder" {
		t.Fatalf("Team2 = %q (%s)", c.Team2, mo.flash)
	}
	m, _ = a.Rebuild(false)
	if got := m.TeamName(stats.TeamB); got != "Zolder" {
		t.Errorf("statistieken team B: %q", got)
	}
	d, err := stats.LoadPlayersINI(a.PlayersPath())
	if err != nil || d.TeamNames[stats.TeamA] != "Oude Rotten" || d.TeamNames[stats.TeamB] != "Zolder" {
		t.Errorf("spelers.ini: %v %v", d.TeamNames, err)
	}
}

// Herstel stap 6, punt 4: the tab bar fits in 80 columns.
func TestTabBarNarrow(t *testing.T) {
	a, _ := newTestApp(t)
	mo := NewModel(a)
	for _, w := range []int{80, 60, 40} {
		mo.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		for tab := range TabNames {
			mo.tab = tab
			if got := lipgloss.Width(mo.tabBar()); got > w && w >= 60 {
				t.Errorf("breedte %d, tab %d: tabbalk %d", w, tab, got)
			}
		}
	}
	mo.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	if !strings.Contains(mo.tabBar(), "F3 Statistieken") {
		t.Errorf("breed venster: %s", mo.tabBar())
	}
}
