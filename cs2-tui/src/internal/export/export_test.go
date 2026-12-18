package export

import (
	"bufio"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lielolan/cs2tui/internal/logline"
	"lielolan/cs2tui/internal/stats"
	"lielolan/cs2tui/internal/store"
)

func fixtureModel(t *testing.T, extra ...stats.Manual) *stats.Model {
	t.Helper()
	f, err := os.Open("../logline/testdata/match1.log")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var recs []store.Record
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l, _ := logline.ParseLine(sc.Text())
		recs = append(recs, store.Record{Seq: int64(len(recs) + 1), Time: l.Time, Text: l.Text})
	}
	for i, mm := range extra {
		rl := mm.RawLine(time.Date(2026, 12, 20, 15, i, 0, 0, time.Local))
		recs = append(recs, store.Record{Seq: int64(len(recs) + 1), Time: rl.Time, Text: rl.Text})
	}
	dir := stats.PlayerDirectory{Players: map[uint32]stats.DirEntry{1001: {Name: "Martijn é", Team: stats.TeamA}},
		TeamNames: map[stats.TeamID]string{stats.TeamA: "Woonkamer", stats.TeamB: "Zolder"}}
	return stats.Build(recs, dir, stats.Options{})
}

func readCSV(t *testing.T, path string) [][]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "\ufeff") {
		t.Fatalf("%s: no BOM", path)
	}
	if !strings.Contains(string(b), "\r\n") {
		t.Errorf("%s: no CRLF", path)
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(b), "\ufeff")))
	r.Comma = ';'
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return rows
}

func TestWriteAll(t *testing.T) {
	m := fixtureModel(t, stats.Manual{Kind: stats.ManualResultKind, Map: "de_dust2", ScoreA: 13, ScoreB: 11})
	dir := filepath.Join(t.TempDir(), DirName)
	files, err := WriteAll(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	want := "spelers_weekend.csv teams_weekend.csv spelers_dag_2026-12-19.csv teams_dag_2026-12-19.csv " +
		"spelers_dag_2026-12-20.csv teams_dag_2026-12-20.csv spelers_serie-1.csv teams_serie-1.csv " +
		"spelers_serie-2.csv teams_serie-2.csv wedstrijden.csv rondes.csv samenvatting.txt"
	if got := strings.Join(names, " "); got != want {
		t.Errorf("files:\n%s\nwant\n%s", got, want)
	}

	pl := readCSV(t, filepath.Join(dir, "spelers_dag_2026-12-19.csv"))
	if pl[0][0] != "Speler" || pl[0][8] != "ADR" || len(pl) != 6 {
		t.Fatalf("header/rows: %v (%d rows)", pl[0], len(pl))
	}
	if got := strings.Join(pl[1][:12], "|"); got != "Martijn é|[U:1:1001]||Woonkamer|5|1|1|5,00|112,25|60|449|5" {
		t.Errorf("Martijn row %q", got)
	}
	bot := pl[len(pl)-1]
	if bot[0] != "BOT Bert" || bot[2] != "ja" || bot[9] != "" {
		t.Errorf("bot row %v", bot)
	}

	tm := readCSV(t, filepath.Join(dir, "teams_weekend.csv"))
	if tm[1][0] != "Woonkamer" || tm[1][1] != "Henk, Martijn é" || tm[1][2] != "7" || tm[2][4] != "0" {
		t.Errorf("teams %v", tm)
	}

	ws := readCSV(t, filepath.Join(dir, "wedstrijden.csv"))
	if len(ws) != 4 {
		t.Fatalf("wedstrijden rows %d", len(ws))
	}
	if got := strings.Join(ws[1][:12], "|"); got != "de_inferno@2026-12-19T20:02:00|2026-12-19|2026-12-19 20:02|2026-12-19 20:06|de_inferno|afgelopen|ja|Woonkamer|3|1|Zolder|Woonkamer" {
		t.Errorf("match row %q", got)
	}
	if ws[2][5] != "afgebroken" || ws[2][6] != "nee" || ws[3][5] != "handmatig" || ws[3][9] != "11" {
		t.Errorf("rows %v / %v", ws[2], ws[3])
	}

	rs := readCSV(t, filepath.Join(dir, "rondes.csv"))
	if len(rs) != 1+4+1 {
		t.Fatalf("rondes rows %d", len(rs))
	}
	if got := strings.Join(rs[4], "|"); got != "de_inferno@2026-12-19T20:02:00|de_inferno|afgelopen|4|2026-12-19 20:05:26|Zolder|Woonkamer|T|bom ontploft|3|1||2|1|200|100" {
		t.Errorf("round 4 %q", got)
	}
	if rs[1][11] != "Henk" {
		t.Errorf("MVP round 1: %q", rs[1][11])
	}
}

func TestSummary(t *testing.T) {
	m := fixtureModel(t)
	s := Summary(m)
	for _, want := range []string{
		"*🎮 LieLoLan CS2 – hele weekend*\n1 wedstrijd · 4 rondes · Woonkamer *1–0* Zolder\n",
		"*🔫 Meeste kills*\n🥇 Martijn é – 5\n🥈 Henk – 2\n🥈 Klaas – 2\n",
		"*💥 Hoogste ADR (min. 2 rondes)*\n🥇 Martijn é – 112,3\n🥈 Henk – 71,0\n",
		"*🎯 Beste HS% (min. 2 rondes)*\n🥇 Henk – 100%\n🥇 Klaas – 100%\n🥇 Piet – 100%\n",
		"*⭐ Meeste MVP's*\n🥇 Martijn é – 1\n🥇 Henk – 1\n🥇 Klaas – 1\n",
		"*🏅 Meeste gewonnen wedstrijden*\n🥇 Martijn é – 1\n🥇 Henk – 1\n",
		"*⚖️ Beste K/D (min. 2 rondes)*\n🥇 Martijn é – 5,00\n🥈 Henk – 1,00\n🥉 Klaas – 0,50\n",
		"\n*📅 Zaterdag 19-12*\n1 wedstrijd · 4 rondes · Woonkamer *1–0* Zolder\n• 20:02 de_inferno: Woonkamer 3–1 Zolder\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("summary misses %q\n---\n%s", want, s)
		}
	}
	if strings.Contains(s, "BOT") {
		t.Error("bots must not be in the summary")
	}
	empty := Summary(stats.Build(nil, stats.PlayerDirectory{}, stats.Options{}))
	if !strings.Contains(empty, "Nog geen") {
		t.Errorf("empty summary %q", empty)
	}
}

func TestSafeCell(t *testing.T) {
	for in, want := range map[string]string{
		"-=Bas=-": "'-=Bas=-", "=1+1": "'=1+1", "+31": "'+31", "@piet": "'@piet", "\tx": "'\tx",
		"-3": "-3", "-1,50": "-1,50", "112,25": "112,25", "0": "0", "": "", "-": "'-", "-1,": "'-1,",
		"Henk": "Henk", "Kl;aas": "Kl;aas",
	} {
		if got := safeCell(in); got != want {
			t.Errorf("safeCell(%q) = %q, want %q", in, got, want)
		}
	}
	m := fixtureModel(t)
	rows := m.PlayerTable(stats.Scope{Kind: stats.ScopeWeekend})
	rows[0].Name = "=HYPERLINK(1)"
	rows[0].Stats.Kills = -2
	var b strings.Builder
	if err := WritePlayersCSV(&b, m, rows); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "\r\n'=HYPERLINK(1);") || !strings.Contains(b.String(), ";-2;") {
		t.Errorf("csv %q", b.String())
	}
}

func TestSummaryTwoDaysListsMatchesOnce(t *testing.T) {
	m := fixtureModel(t, stats.Manual{Kind: stats.ManualResultKind, Map: "de_dust2", ScoreA: 13, ScoreB: 11})
	s := Summary(m)
	for _, line := range []string{"• 20:02 de_inferno:", "• 15:00 de_dust2:"} {
		if n := strings.Count(s, line); n != 1 {
			t.Errorf("%q %d times\n%s", line, n, s)
		}
	}
	if !strings.Contains(s, "*📅 Zondag 20-12*") {
		t.Errorf("no second day\n%s", s)
	}
}
