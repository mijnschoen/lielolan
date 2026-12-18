package ui

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"lielolan/cs2tui/internal/config"
	"lielolan/cs2tui/internal/control"
	"lielolan/cs2tui/internal/rcon/rcontest"
	"lielolan/cs2tui/internal/stats"
)

const testPW = "geheim123"

func newTestApp(t *testing.T) (*App, *rcontest.Server) {
	t.Helper()
	srv, err := rcontest.Start(testPW)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	host, port, _ := strings.Cut(srv.Addr(), ":")
	dir := t.TempDir()
	ini := filepath.Join(dir, config.FileName)
	text := fmt.Sprintf("Server=%s\r\nPort=%s\r\nPassword=%s\r\nRole=stats\r\nSecret=test42\r\n", host, port, testPW)
	if err := os.WriteFile(ini, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := NewApp(Options{ConfigPath: ini, ListenAddr: "127.0.0.1:0", NoServerLogs: true, NoLogSetup: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.Ctrl.SetTiming(control.Timing{MinWait: 10 * time.Millisecond, MaxWait: 3 * time.Second, Poll: 20 * time.Millisecond,
		Settle: 10 * time.Millisecond, Attempt: 2 * time.Second, Second: 10 * time.Millisecond})
	return a, srv
}

func press(m *Model, keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "shift+tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "f3":
			msg = tea.KeyPressMsg{Code: tea.KeyF3}
		case "ctrl+u":
			msg = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
		default:
			r := []rune(k)[0]
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}
		_, cmd = m.Update(msg)
	}
	return cmd
}

func typeText(m *Model, s string) {
	for _, r := range s {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// runCmd executes a command synchronously and feeds the result back.
func runCmd(t *testing.T, m *Model, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("geen commando")
	}
	msg := cmd()
	if _, ok := msg.(actionMsg); !ok {
		t.Fatalf("verwacht actionMsg, kreeg %T", msg)
	}
	m.Update(msg)
}

func TestTabSwitch(t *testing.T) {
	a, _ := newTestApp(t)
	m := NewModel(a)
	if press(m, "tab"); m.Tab() != TabLive {
		t.Fatalf("tab: %d", m.Tab())
	}
	if press(m, "shift+tab", "shift+tab"); m.Tab() != TabVote { // Stemming is the last tab (F7)
		t.Fatalf("shift+tab: %d", m.Tab())
	}
	if press(m, "f3"); m.Tab() != TabStats {
		t.Fatalf("f3: %d", m.Tab())
	}
	press(m, "tab", "tab", "tab", "tab", "tab") // → Bediening
	if m.Tab() != TabControl {
		t.Fatalf("rond: %d", m.Tab())
	}
	press(m, "v")
	if m.Tab() != TabSettings {
		t.Fatalf("V: %d", m.Tab())
	}
	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"}); cmd == nil {
		t.Fatal("q moet afsluiten")
	}
	// View must render on every tab without panics.
	for i := range TabNames {
		m.tab = i
		if v := m.View(); !strings.Contains(v.Content, TabNames[i]) {
			t.Fatalf("tab %d niet getoond", i)
		}
	}
}

func TestSimpleActionsSendCommands(t *testing.T) {
	a, srv := newTestApp(t)
	m := NewModel(a)
	for _, c := range []struct{ key, cmd string }{
		{"w", control.CmdEndWarmup}, {"P", control.CmdPause}, {"u", control.CmdUnpause},
		{"s", control.CmdSwapTeams}, {"b", control.CmdKickBots},
	} {
		runCmd(t, m, press(m, c.key))
		got := srv.Commands()
		if len(got) == 0 || got[len(got)-1] != c.cmd {
			t.Fatalf("%s: commando's %q", c.key, got)
		}
	}
	if a.Busy() != 0 {
		t.Fatalf("busy %d", a.Busy())
	}
}

func TestRestartNeedsConfirmation(t *testing.T) {
	a, srv := newTestApp(t)
	m := NewModel(a)
	if cmd := press(m, "r"); cmd != nil || m.dlg == nil {
		t.Fatal("R moet eerst om bevestiging vragen")
	}
	press(m, "n")
	if m.dlg != nil || len(srv.Commands()) != 0 {
		t.Fatal("N moet annuleren zonder commando")
	}
	press(m, "r")
	runCmd(t, m, press(m, "j"))
	if got := srv.Commands(); len(got) != 1 || got[0] != control.CmdRestart {
		t.Fatalf("commando's %q", got)
	}
	// H also asks first; Esc cancels.
	press(m, "h")
	if m.dlg == nil || m.dlg.kind != dlgConfirm {
		t.Fatal("H moet om bevestiging vragen")
	}
	press(m, "esc")
	if m.dlg != nil {
		t.Fatal("Esc moet annuleren")
	}
}

func TestCompetitiveSwitchSendsStages(t *testing.T) {
	a, srv := newTestApp(t)
	m := NewModel(a)
	if press(m, "1"); m.dlg == nil || m.dlg.kind != dlgList {
		t.Fatal("1 moet een maplijst tonen")
	}
	cmd := press(m, "down", "enter") // tweede map: de_inferno
	runCmd(t, m, cmd)
	got := srv.CommandsExcept("status")
	if len(got) != 3 {
		t.Fatalf("verwacht stap 1, stap 2, logsetup; kreeg %q", got)
	}
	if !strings.Contains(got[0], "changelevel de_inferno") || !strings.Contains(got[0], "game_mode 1") {
		t.Fatalf("stap 1: %q", got[0])
	}
	if !strings.Contains(got[1], "mp_maxrounds 24") {
		t.Fatalf("stap 2: %q", got[1])
	}
	if !strings.Contains(got[2], "logaddress_add_http") || !strings.Contains(got[2], "/log/test42") {
		t.Fatalf("logsetup: %q", got[2])
	}
	if !strings.Contains(m.flash, "klaar") {
		t.Fatalf("flash %q", m.flash)
	}
}

func TestFunAndCustomAndUneven(t *testing.T) {
	a, srv := newTestApp(t)
	m := NewModel(a)
	press(m, "5")
	press(m, "enter") // eerste fun-ronde
	runCmd(t, m, press(m, "enter"))
	got := srv.CommandsExcept("status")
	if len(got) < 2 || !strings.Contains(got[0], "changelevel de_dust2") {
		t.Fatalf("fun: %q", got)
	}
	press(m, "c")
	typeText(m, "say hoi allemaal")
	runCmd(t, m, press(m, "enter"))
	got = srv.Commands()
	if got[len(got)-1] != "say hoi allemaal" {
		t.Fatalf("eigen commando: %q", got[len(got)-1])
	}
	press(m, "o")
	runCmd(t, m, press(m, "enter"))
	got = srv.Commands()
	if !strings.Contains(got[len(got)-1], "cash_team_bonus_shorthanded 1000") {
		t.Fatalf("oneven: %q", got[len(got)-1])
	}
}

func TestSettingsSaved(t *testing.T) {
	a, _ := newTestApp(t)
	m := NewModel(a)
	m.tab = TabSettings
	press(m, "down", "enter", "ctrl+u") // Poort
	typeText(m, "27016")
	press(m, "enter")
	press(m, "down", "down", "enter", "ctrl+u") // Team1
	typeText(m, "Zolder")
	press(m, "enter")
	c, err := config.Load(a.CfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 27016 || c.Team1 != "Zolder" {
		t.Fatalf("niet opgeslagen: port %d team1 %q (%s)", c.Port, c.Team1, m.flash)
	}
	if p := a.Ctrl.Params(); p.Team1 != "Zolder" {
		t.Fatalf("controller-teams niet bijgewerkt: %q", p.Team1)
	}
	// Invalid port is refused.
	m.setSel = 1
	press(m, "enter", "ctrl+u")
	typeText(m, "abc")
	press(m, "enter")
	if a.Config().Port != 27016 || !strings.Contains(m.flash, "Niet opgeslagen") {
		t.Fatalf("ongeldige poort geaccepteerd: %d %q", a.Config().Port, m.flash)
	}
}

func postFixture(t *testing.T, a *App) {
	t.Helper()
	data, err := os.ReadFile("../logline/testdata/match1.http.txt")
	if err != nil {
		t.Fatal(err)
	}
	addr, _ := a.ListenStatus()
	if addr == "" {
		t.Fatal("logontvanger luistert niet")
	}
	url := "http://" + addr + "/log/" + a.Config().Secret
	for _, body := range strings.Split(string(data), "--- POST ---\n") {
		resp, err := http.Post(url, "text/plain", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("status %d", resp.StatusCode)
		}
	}
}

// TestEndToEnd: app core without a terminal against rcontest; the fixture is
// posted to the HTTP listener; the scoreboard must show the golden totals of
// logline/testdata/README.md.
func TestEndToEnd(t *testing.T) {
	a, _ := newTestApp(t)
	a.Start()
	postFixture(t, a)
	postFixture(t, a) // again: deduplicated
	if n := a.Store.Len(); n != 222 {
		t.Fatalf("opgeslagen regels: %d, verwacht 222", n)
	}
	m, changed := a.Rebuild(false)
	if !changed || m == nil {
		t.Fatal("geen herberekening")
	}
	text := BoardText(m)
	want := []string{
		`de_inferno\s+19-12 20:02\s+\(laatste wedstrijd`,
		`Team A\s+3 - 1\s+Team B`,
		`Rondes: 1:A 2:B \| 3:A 4:A`,
		`Martijn\s+5\s+1\s+1\s+112,3\s+60%\s+449`,
		`Henk\s+2\s+2\s+1\s+71,0\s+100%\s+284`,
		`Klaas\s+2\s+4\s+0\s+50,0\s+100%\s+200`,
		`Piet\s+0\s+3\s+0\s+24,3\s+100%\s+97`,
	}
	for _, w := range want {
		if !regexp.MustCompile(w).MatchString(text) {
			t.Errorf("scorebord mist %q:\n%s", w, text)
		}
	}
	// Order: team A block before team B, Martijn before Henk.
	if strings.Index(text, "Martijn") > strings.Index(text, "Henk") || strings.Index(text, "Henk") > strings.Index(text, "Klaas") {
		t.Errorf("volgorde:\n%s", text)
	}
	// Weekend table (only the completed match counts).
	if wk := WeekendText(m); !regexp.MustCompile(`A Martijn\s+5\s+1\s+1\s+5,00\s+112,3`).MatchString(wk) {
		t.Errorf("weekend:\n%s", wk)
	}

	// The TUI shows the same after a stats message.
	mo := NewModel(a)
	mo.Update(statsMsg{m: m, changed: true})
	mo.tab = TabLive
	if v := mo.View().Content; !strings.Contains(v, "112,3") || !strings.Contains(v, "Logstroom: laatste regel") {
		t.Errorf("Live-scherm:\n%s", v)
	}
	mo.tab = TabStats
	if v := mo.View().Content; !strings.Contains(v, "Martijn") {
		t.Errorf("Statistieken-scherm:\n%s", v)
	}
	press(mo, "t")
	if v := mo.View().Content; !strings.Contains(v, "Team A") {
		t.Errorf("teams:\n%s", v)
	}

	// Spelers: assign Martijn to team B, saved in spelers.ini, stats follow.
	mo.tab = TabPlayers
	rows := mo.playerRows()
	for i, r := range rows {
		if r.id == 1001 {
			mo.plSel = i
		}
	}
	press(mo, "B")
	d, err := stats.LoadPlayersINI(a.PlayersPath())
	if err != nil || d.Players[1001].Team != stats.TeamB || d.Players[1001].Name != "Martijn" {
		t.Fatalf("spelers.ini: %+v %v", d.Players, err)
	}
	if _, changed := a.Rebuild(false); !changed {
		t.Fatal("wijziging spelers.ini moet een herberekening geven")
	}

	// Export.
	out, err := a.Export()
	if err != nil || !strings.Contains(out, "export") {
		t.Fatalf("export: %q %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(a.DataDir, "export", "samenvatting.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestHeadless(t *testing.T) {
	a, _ := newTestApp(t)
	a.StartListener()
	postFixture(t, a)
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	var b strings.Builder
	RunHeadless(ctx, a, &b, time.Hour)
	if !regexp.MustCompile(`Martijn\s+5\s+1\s+1\s+112,3`).MatchString(b.String()) {
		t.Fatalf("headless-uitvoer:\n%s", b.String())
	}
}

func TestResolveConfigPath(t *testing.T) {
	exe, wd := t.TempDir(), t.TempDir()
	o := Options{ExeDir: exe, WorkDir: wd}
	if p := ResolveConfigPath(o); p != filepath.Join(exe, config.FileName) {
		t.Fatalf("standaard: %s", p)
	}
	os.WriteFile(filepath.Join(wd, config.FileName), nil, 0o644)
	if p := ResolveConfigPath(o); p != filepath.Join(wd, config.FileName) {
		t.Fatalf("werkmap: %s", p)
	}
	os.WriteFile(filepath.Join(exe, config.FileName), nil, 0o644)
	if p := ResolveConfigPath(o); p != filepath.Join(exe, config.FileName) {
		t.Fatalf("exe-map: %s", p)
	}
	if p := ResolveConfigPath(Options{ConfigPath: "x.ini", ExeDir: exe}); p != "x.ini" {
		t.Fatal(p)
	}
}
