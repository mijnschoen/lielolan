package stats

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlayersINI(t *testing.T) {
	src := "\ufeff; commentaar\r\n[teams]\r\nA = Woonkamer\r\nB=Zolder\r\n\r\n[U:1:1001]\r\nnaam = Martijn\r\nteam = a\r\n" +
		"[76561197960266730]\nnaam=Henk Ü\nteam=B\n[1003]\nnaam = Klaas\nteam =\n[STEAM_1:0:502]\nnaam=Piet\n" +
		"[geen-id]\nnaam=x\n[1005]\nteam=C\nzomaar\n"
	d, err := ReadPlayersINI(strings.NewReader(src))
	if err == nil || !strings.Contains(err.Error(), "regel 18") || !strings.Contains(err.Error(), "geen-id") || !strings.Contains(err.Error(), "team \"C\"") {
		t.Errorf("errors: %v", err)
	}
	want := map[uint32]DirEntry{1001: {"Martijn", TeamA}, 1002: {"Henk Ü", TeamB}, 1003: {"Klaas", ""}, 1004: {"Piet", ""}, 1005: {}}
	if len(d.Players) != len(want) {
		t.Fatalf("players %+v", d.Players)
	}
	for id, w := range want {
		if d.Players[id] != w {
			t.Errorf("%d: %+v, want %+v", id, d.Players[id], w)
		}
	}
	if d.TeamNames[TeamA] != "Woonkamer" || d.TeamNames[TeamB] != "Zolder" {
		t.Errorf("teams %v", d.TeamNames)
	}
	// Round trip through a file.
	path := filepath.Join(t.TempDir(), PlayersFileName)
	if err := SavePlayersINI(path, d); err != nil {
		t.Fatal(err)
	}
	d2, err := LoadPlayersINI(path)
	if err != nil {
		t.Fatal(err)
	}
	var b1, b2 bytes.Buffer
	d.WriteINI(&b1)
	d2.WriteINI(&b2)
	if b1.String() != b2.String() || !strings.Contains(b1.String(), "[U:1:1002]\r\nnaam = Henk Ü\r\nteam = B\r\n") {
		t.Errorf("round trip:\n%s\n---\n%s", b1.String(), b2.String())
	}
	empty, err := LoadPlayersINI(filepath.Join(t.TempDir(), "bestaat-niet.ini"))
	if err != nil || len(empty.Players) != 0 {
		t.Errorf("missing file: %v", err)
	}
	for in, want := range map[string]uint32{"[U:1:42]": 42, "U:1:42": 42, "42": 42, "76561197960265770": 42, "STEAM_0:0:21": 42, "x": 0, "0": 0, "STEAM_1:2:3": 0} {
		if got, _ := ParseSteamID(in); got != want {
			t.Errorf("ParseSteamID(%q) = %d, want %d", in, got, want)
		}
	}
}

// genWeekend makes at least n log lines: 10 players, MR12 matches with many hits.
func genWeekend(n int) *gen {
	g := newGen(local(2026, 12, 19, 12, 0))
	a := []gp{{"A1", 2001}, {"A2", 2002}, {"A3", 2003}, {"A4", 2004}, {"Bot", 0}}
	b := []gp{{"B1", 3001}, {"B2", 3002}, {"B3", 3003}, {"B4", 3004}, {"B5", 3005}}
	winners := make([]bool, 24)
	for i := range winners {
		winners[i] = i%3 != 0
	}
	for len(g.recs) < n {
		g.match("de_dust2", a, b, winners, true)
		// Extra noise per match: chip damage and chat.
		for i := 0; i < 600; i++ {
			g.add(`%s [0 0 0] attacked %s [1 1 1] with "ak47" (damage "12") (damage_armor "1") (health "88") (armor "99") (hitgroup "stomach")`, a[i%5].ref("CT"), b[i%5].ref("TERRORIST"))
			g.add(`%s say "gg %d"`, b[i%5].ref("TERRORIST"), i)
		}
		g.wait(5 * time.Minute)
	}
	return g
}

func TestBuildPerformance(t *testing.T) {
	if raceEnabled || testing.Short() {
		t.Skip("timing test")
	}
	g := genWeekend(100_000)
	// Best of 3 cold builds: go test runs packages in parallel, which skews a single run.
	var m *Model
	d := time.Hour
	for i := 0; i < 3; i++ {
		start := time.Now()
		m = Build(g.recs, PlayerDirectory{}, Options{})
		d = min(d, time.Since(start))
	}
	t.Logf("%d lines, %d matches: %v (cold, best of 3)", len(g.recs), len(m.Matches), d)
	if len(m.Matches) == 0 || m.Matches[0].ScoreA != 16 {
		t.Fatalf("unexpected result: %d matches", len(m.Matches))
	}
	if d > time.Second {
		t.Errorf("Build of %d lines took %v (> 1 s)", len(g.recs), d)
	}
	// Rebuild with a warm cache (the live case: only new lines are parsed).
	c := NewCache()
	BuildCached(g.recs[:len(g.recs)-1000], PlayerDirectory{}, Options{}, c)
	start := time.Now()
	m2 := BuildCached(g.recs, PlayerDirectory{}, Options{}, c)
	d2 := time.Since(start)
	t.Logf("rebuild with cache: %v", d2)
	if len(m2.Matches) != len(m.Matches) {
		t.Error("cached build differs")
	}
	if d2 > 500*time.Millisecond {
		t.Errorf("cached rebuild took %v", d2)
	}
}

func BenchmarkBuild100k(b *testing.B) {
	g := genWeekend(100_000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Build(g.recs, PlayerDirectory{}, Options{})
	}
}
