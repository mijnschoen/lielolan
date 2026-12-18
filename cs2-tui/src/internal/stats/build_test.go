package stats

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"lielolan/cs2tui/internal/ingest"
	"lielolan/cs2tui/internal/logline"
	"lielolan/cs2tui/internal/store"
)

// golden values from logline/testdata/README.md (match 1).
type goldRow struct {
	id                                           PlayerID
	team                                         TeamID
	k, ek, d, a, tk, s, hs, dmg, rounds, won, mw int
	adr                                          float64
}

var gold = []goldRow{
	{"U:1001", TeamA, 5, 5, 1, 1, 0, 0, 3, 449, 4, 3, 1, 112.25},
	{"U:1002", TeamA, 2, 2, 2, 1, 0, 0, 2, 284, 4, 3, 1, 71.00},
	{"U:1003", TeamB, 2, 2, 4, 0, 0, 1, 2, 200, 4, 1, 0, 50.00},
	{"U:1004", TeamB, 0, 1, 3, 0, 1, 0, 1, 97, 4, 1, 0, 24.25},
	{"BOT:Bert", TeamB, 0, 0, 3, 1, 0, 0, 0, 89, 4, 1, 0, 22.25},
}

func checkGold(t *testing.T, m *Model, s Scope) {
	t.Helper()
	rows := m.PlayerTable(s)
	if len(rows) != len(gold) {
		t.Fatalf("%s: %d rows, want %d: %+v", s.Kind, len(rows), len(gold), rows)
	}
	for _, g := range gold {
		r := findRow(rows, g.id)
		if r == nil {
			t.Fatalf("%s: no row for %s", s.Kind, g.id)
		}
		st := r.Stats
		got := []int{st.Kills, st.EnemyKills, st.Deaths, st.Assists, st.TeamKills, st.Suicides, st.Headshots, st.Damage, st.Rounds, st.RoundsWon, st.MatchesWon}
		want := []int{g.k, g.ek, g.d, g.a, g.tk, g.s, g.hs, g.dmg, g.rounds, g.won, g.mw}
		if !reflect.DeepEqual(got, want) || r.Team != g.team || st.ADR() != g.adr || st.MatchesPlayed != 1 {
			t.Errorf("%s %s: got %v team %s adr %.2f mp %d, want %v team %s adr %.2f", s.Kind, g.id, got, r.Team, st.ADR(), st.MatchesPlayed, want, g.team, g.adr)
		}
	}
	if r := findRow(rows, "U:1001"); r.Name != "Martijn" {
		t.Errorf("name %q", r.Name)
	}
	if r := findRow(rows, "BOT:Bert"); r.Name != "BOT Bert" || !r.IsBot {
		t.Errorf("bot row %+v", r)
	}
	if r := findRow(rows, "U:1001"); func() float64 { p, _ := r.Stats.HSPercent(); return p }() != 60 {
		t.Errorf("Martijn HS%% %v", r.Stats)
	}
	if _, ok := findRow(rows, "BOT:Bert").Stats.HSPercent(); ok {
		t.Error("bot HS% should be undefined")
	}
}

func TestGoldenFixture(t *testing.T) {
	m := Build(fixtureRecords(t), PlayerDirectory{}, Options{})
	if len(m.Matches) != 2 {
		t.Fatalf("%d matches, want 2 (completed + aborted)", len(m.Matches))
	}
	x := m.Matches[0]
	if x.Status != StatusCompleted || x.Map != "de_inferno" || x.ID != "de_inferno@2026-12-19T20:02:00" {
		t.Fatalf("match 1: %+v", x)
	}
	if x.ScoreA != 3 || x.ScoreB != 1 || x.Winner != TeamA {
		t.Errorf("score %d-%d winner %q, want 3-1 A", x.ScoreA, x.ScoreB, x.Winner)
	}
	// Halftime: rounds go to teams, not sides.
	wantCT := []TeamID{TeamA, TeamA, TeamB, TeamB}
	wantWin := []TeamID{TeamA, TeamB, TeamA, TeamA}
	if len(x.Rounds) != 4 {
		t.Fatalf("%d rounds", len(x.Rounds))
	}
	for i, r := range x.Rounds {
		if r.Number != i+1 || r.CTTeam != wantCT[i] || r.WinnerTeam != wantWin[i] {
			t.Errorf("round %d: number %d CT %s winner %s, want CT %s winner %s", i, r.Number, r.CTTeam, r.WinnerTeam, wantCT[i], wantWin[i])
		}
	}
	if r := x.Rounds[3]; r.Notice != "SFUI_Notice_Target_Bombed" || r.ScoreA != 3 || r.ScoreB != 1 {
		t.Errorf("round 4: %+v", r)
	}
	checkGold(t, m, Scope{Kind: ScopeMatch, MatchID: x.ID})
	// Weekend = day = series = match 1 only (warmup and aborted match do not count).
	checkGold(t, m, Scope{Kind: ScopeWeekend})
	checkGold(t, m, Scope{Kind: ScopeDay, Day: local(2026, 12, 19, 0, 0)})
	if len(m.Series) != 1 {
		t.Fatalf("series: %+v", m.Series)
	}
	checkGold(t, m, Scope{Kind: ScopeSeries, SeriesID: m.Series[0].ID})

	// Team totals (without bot).
	tt := m.TeamTable(Scope{Kind: ScopeWeekend})
	a, b := tt[0].Stats, tt[1].Stats
	if a.Kills != 7 || a.Deaths != 3 || a.Assists != 2 || a.Damage != 733 || a.Rounds != 4 || a.RoundsWon != 3 || a.MatchesWon != 1 {
		t.Errorf("team A %+v", a)
	}
	if b.Kills != 2 || b.EnemyKills != 3 || b.Deaths != 7 || b.TeamKills != 1 || b.Suicides != 1 || b.Damage != 297 || b.RoundsWon != 1 || b.MatchesWon != 0 || b.MatchesPlayed != 1 {
		t.Errorf("team B %+v", b)
	}
	if got := strings.Join([]string{string(tt[0].Players[0]), string(tt[0].Players[1])}, ","); got != "U:1002,U:1001" || len(tt[1].Players) != 2 {
		t.Errorf("members A %v B %v", tt[0].Players, tt[1].Players)
	}
	// With bots in totals.
	mb := Build(fixtureRecords(t), PlayerDirectory{}, Options{BotsInTotals: true})
	bb := mb.TeamTable(Scope{Kind: ScopeWeekend})[1].Stats
	if bb.Deaths != 10 || bb.Assists != 1 || bb.Damage != 386 {
		t.Errorf("team B with bot %+v", bb)
	}

	// MVPs from round_stats: R1 Henk, R2 Klaas, R3 Martijn, R4 not logged.
	mvp := map[int]PlayerID{}
	for _, r := range x.Rounds {
		for id, pr := range r.Players {
			if pr.Stats.MVP > 0 {
				if _, dup := mvp[r.Number]; dup {
					t.Errorf("two MVPs in round %d", r.Number)
				}
				mvp[r.Number] = id
			}
		}
	}
	if !reflect.DeepEqual(mvp, map[int]PlayerID{1: "U:1002", 2: "U:1003", 3: "U:1001"}) {
		t.Errorf("MVPs %v", mvp)
	}
}

func TestAbortedMatchAndWarmup(t *testing.T) {
	m := Build(fixtureRecords(t), PlayerDirectory{}, Options{})
	x := m.Matches[1]
	if x.Status != StatusAborted || x.Counts() || len(x.Rounds) != 1 || !x.Start.Equal(local(2026, 12, 19, 20, 7).Add(time.Second)) {
		t.Fatalf("aborted match: %+v", x)
	}
	r := x.Rounds[0]
	if r.WinnerSide != logline.SideCT || r.WinnerTeam != TeamB || r.CTTeam != TeamB {
		t.Errorf("aborted round 1: winner %s/%s CT %s, want CT = team B", r.WinnerSide, r.WinnerTeam, r.CTTeam)
	}
	rows := m.PlayerTable(Scope{Kind: ScopeMatch, MatchID: x.ID})
	for id, want := range map[PlayerID][2]int{"U:1003": {1, 0}, "U:1004": {1, 0}, "U:1002": {0, 1}, "U:1001": {0, 1}} {
		if row := findRow(rows, id); row == nil || row.Stats.Kills != want[0] || row.Stats.Deaths != want[1] || row.Stats.MatchesWon != 0 {
			t.Errorf("aborted %s: %+v", id, row)
		}
	}
	if m.Live() != nil {
		t.Error("no live match expected")
	}
	if len(m.Scopes(ScopeMatch)) != 2 || len(m.RoundScopes(x.ID)) != 1 {
		t.Error("scopes")
	}
}

func TestDirectoryTeams(t *testing.T) {
	// Fixed teams swapped relative to the default: Klaas and Piet = A.
	dir := PlayerDirectory{Players: map[uint32]DirEntry{
		1001: {"Martijn S.", TeamB}, 1002: {"Henk", TeamB}, 1003: {"Klaas", TeamA}, 1004: {"", TeamA},
	}, TeamNames: map[TeamID]string{TeamA: "Zolder"}}
	m := Build(fixtureRecords(t), dir, Options{})
	x := m.Matches[0]
	if x.ScoreA != 1 || x.ScoreB != 3 || x.Winner != TeamB || x.Rounds[0].CTTeam != TeamB {
		t.Errorf("with ini: %d-%d %s", x.ScoreA, x.ScoreB, x.Winner)
	}
	rows := m.PlayerTable(Scope{Kind: ScopeWeekend})
	if r := findRow(rows, "U:1001"); r.Name != "Martijn S." || r.Team != TeamB || r.Stats.MatchesWon != 1 {
		t.Errorf("Martijn %+v", r)
	}
	if r := findRow(rows, "U:1004"); r.Name != "Piet" || r.Team != TeamA {
		t.Errorf("Piet %+v", r)
	}
	if m.TeamName(TeamA) != "Zolder" || m.TeamName(TeamB) != "Team B" {
		t.Error("team names")
	}
	// The bot follows the majority of its side: team A (with Klaas and Piet).
	if x.Teams["BOT:Bert"] != TeamA {
		t.Errorf("bot team %s", x.Teams["BOT:Bert"])
	}
}

func TestRestartBeforeFirstRoundDoesNotAbort(t *testing.T) {
	g := newGen(local(2026, 12, 19, 21, 0))
	g.match("de_dust2", []gp{pM, pH}, []gp{pK, pP}, nil, false)
	g.add(`World triggered "Restart_Round_(1_second)"`)
	g.wait(time.Second)
	for i, w := range []bool{true, true} {
		g.wait(10 * time.Second)
		g.add(`World triggered "Round_Start"`)
		g.add(`%s [0 0 0] killed %s [1 1 1] with "ak47"`, pM.ref("CT"), pK.ref("TERRORIST"))
		if w {
			g.add(`Team "CT" triggered "SFUI_Notice_CTs_Win" (CT "%d") (T "0")`, i+1)
		}
	}
	g.add(`Game Over: competitive mg_active de_dust2 score 2:0 after 3 min`)
	m := Build(g.recs, PlayerDirectory{}, Options{})
	if len(m.Matches) != 1 || m.Matches[0].Status != StatusCompleted || m.Matches[0].ScoreA != 2 {
		t.Fatalf("matches: %+v", m.Matches)
	}
	if r := findRow(m.PlayerTable(Scope{Kind: ScopeWeekend}), "U:1001"); r.Stats.Kills != 2 {
		t.Errorf("Martijn %+v", r.Stats)
	}
}

func TestImplicitMatchAndLive(t *testing.T) {
	// The log starts mid-match (no Loading map, no Match_Start).
	g := newGen(local(2026, 12, 20, 14, 0))
	for i := 1; i <= 2; i++ {
		g.add(`World triggered "Round_Start"`)
		g.add(`%s [0 0 0] killed %s [1 1 1] with "ak47" (headshot)`, pM.ref("T"), pK.ref("CT"))
		g.add(`Team "TERRORIST" triggered "SFUI_Notice_Terrorists_Win" (CT "3") (T "%d")`, 5+i)
		g.add(`MatchStatus: Score: 3:%d on map "de_nuke" RoundsPlayed: %d`, 5+i, 8+i)
		g.wait(time.Minute)
	}
	g.add(`World triggered "Round_Start"`)
	g.add(`%s [0 0 0] attacked %s [1 1 1] with "ak47" (damage "40") (damage_armor "0") (health "60") (armor "0") (hitgroup "chest")`, pK.ref("CT"), pM.ref("TERRORIST"))
	m := Build(g.recs, PlayerDirectory{}, Options{})
	v, ok := m.LiveView()
	if !ok {
		t.Fatal("no live match")
	}
	x := v.Match
	if !x.Implicit || x.Map != "de_nuke" || x.Status != StatusLive || len(x.Rounds) != 3 || x.Rounds[2].Ended {
		t.Fatalf("live match %+v", x)
	}
	// Unknown teams: CT in round 1 = A; score taken from TeamWin.
	if v.ScoreA != 3 || v.ScoreB != 7 || v.CTTeam != TeamA {
		t.Errorf("live score %d-%d CT %s", v.ScoreA, v.ScoreB, v.CTTeam)
	}
	if r := findRow(v.Players, "U:1003"); r.Stats.Damage != 40 || r.Stats.Rounds != 2 {
		t.Errorf("Klaas live %+v", r.Stats)
	}
	if len(m.Days()) != 0 || len(m.PlayerTable(Scope{Kind: ScopeWeekend})) != 0 {
		t.Error("live match must not count in totals")
	}
}

func TestWarmupWithRoundStartDoesNotCount(t *testing.T) {
	g := newGen(local(2026, 12, 19, 22, 0))
	g.add(`Loading map "de_mirage"`)
	g.add(`World triggered "Game_Commencing"`)
	g.add(`World triggered "Round_Start"`)
	g.add(`%s [0 0 0] killed %s [1 1 1] with "ak47"`, pM.ref("CT"), pK.ref("TERRORIST"))
	m := Build(g.recs, PlayerDirectory{}, Options{})
	if len(m.Matches) != 0 {
		t.Fatalf("warmup made a match: %+v", m.Matches[0])
	}
}

func TestNonPlayersIgnored(t *testing.T) {
	g := newGen(local(2026, 12, 19, 22, 0))
	g.match("de_mirage", []gp{pM}, []gp{pK}, []bool{true}, true)
	recs := g.recs[:len(g.recs)-3] // before TeamWin, Round_End, Game Over
	g2 := newGen(recs[len(recs)-1].Time)
	g2.recs = append([]store.Record{}, recs...)
	g2.add(`"chicken<99><>" [0 0 0] killed %s [1 1 1] with "world"`, pM.ref("CT"))
	g2.add(`%s [0 0 0] killed "chicken<99><>" [1 1 1] with "knife"`, pM.ref("CT"))
	g2.add(`%s [0 0 0] attacked "chicken<99><>" [1 1 1] with "knife" (damage "50") (damage_armor "0") (health "0") (armor "0") (hitgroup "generic")`, pM.ref("CT"))
	g2.add(`Team "CT" triggered "SFUI_Notice_CTs_Win" (CT "1") (T "0")`)
	g2.add(`Game Over: competitive mg_active de_mirage score 1:0 after 1 min`)
	m := Build(g2.recs, PlayerDirectory{}, Options{})
	rows := m.PlayerTable(Scope{Kind: ScopeWeekend})
	if len(rows) != 2 {
		t.Fatalf("rows %+v", rows)
	}
	if r := findRow(rows, "U:1001"); r.Stats.Kills != 1 || r.Stats.Deaths != 1 || r.Stats.Damage != 100 {
		t.Errorf("Martijn %+v", r.Stats)
	}
}

func TestDaySplitAt0600(t *testing.T) {
	g := newGen(local(2026, 12, 20, 5, 50))
	g.match("de_dust2", []gp{pM}, []gp{pK}, []bool{true}, true) // starts 05:50:30 → Saturday
	g.t = local(2026, 12, 20, 5, 59)
	g.match("de_dust2", []gp{pM}, []gp{pK}, []bool{false}, true) // Match_Start 05:59:30 → Saturday
	g.t = local(2026, 12, 20, 5, 59).Add(30 * time.Second)
	g.match("de_nuke", []gp{pM}, []gp{pK}, []bool{true}, true) // Match_Start 06:00:00 → Sunday
	m := Build(g.recs, PlayerDirectory{}, Options{})
	days := m.Days()
	if len(days) != 2 || !days[0].Equal(local(2026, 12, 19, 0, 0)) || !days[1].Equal(local(2026, 12, 20, 0, 0)) {
		t.Fatalf("days %v", days)
	}
	sat := m.PlayerTable(Scope{Kind: ScopeDay, Day: days[0]})
	sun := m.PlayerTable(Scope{Kind: ScopeDay, Day: days[1]})
	if r := findRow(sat, "U:1001"); r.Stats.MatchesPlayed != 2 || r.Stats.MatchesWon != 1 {
		t.Errorf("saturday %+v", r.Stats)
	}
	if r := findRow(sun, "U:1001"); r.Stats.MatchesPlayed != 1 || r.Stats.MatchesWon != 1 {
		t.Errorf("sunday %+v", r.Stats)
	}
	if got := DayLabel(days[0]); got != "zaterdag 19-12" {
		t.Errorf("label %q", got)
	}
	// Day change also splits the series.
	if len(m.Series) != 2 {
		t.Errorf("series %d", len(m.Series))
	}
}

func TestSeries(t *testing.T) {
	g := newGen(local(2026, 12, 19, 14, 0))
	g.match("de_dust2", []gp{pM, pH}, []gp{pK, pP}, []bool{true, true}, true)
	g.wait(time.Minute)
	g.match("de_nuke", []gp{pM, pH}, []gp{pK, pP}, []bool{false, false}, true)
	g.wait(time.Minute)
	g.match("de_inferno", []gp{pM, pK}, []gp{pH, pP}, []bool{true, true}, true) // roster change
	g.wait(time.Minute)
	g.recs = append(g.recs, Manual{Kind: ManualSeriesKind, Label: "Finale"}.RawLineRecord(g.t, len(g.recs)+1))
	g.wait(time.Minute)
	g.match("de_mirage", []gp{pM, pH}, []gp{pK, pP}, []bool{true, false, true, true}, true)
	m := Build(g.recs, PlayerDirectory{}, Options{})
	if len(m.Series) != 3 {
		t.Fatalf("series: %d", len(m.Series))
	}
	s0, s2 := m.Series[0], m.Series[2]
	if len(s0.Matches) != 2 || s0.WinsA != 1 || s0.WinsB != 1 || s2.Label != "Finale" || len(s2.Matches) != 1 {
		t.Errorf("series %+v %+v %+v", s0, m.Series[1], s2)
	}
	if got := m.Label(Scope{Kind: ScopeSeries, SeriesID: s2.ID}); got != "Finale (zaterdag 19-12, 1–0)" {
		t.Errorf("label %q", got)
	}
	r := findRow(m.PlayerTable(Scope{Kind: ScopeSeries, SeriesID: s0.ID}), "U:1003")
	if r.Stats.Kills != 4 || r.Stats.MatchesWon != 1 || r.Stats.Rounds != 4 {
		t.Errorf("Klaas series %+v", r.Stats)
	}
}

func TestManualResults(t *testing.T) {
	recs := fixtureRecords(t)
	add := func(at time.Time, mm Manual) {
		recs = append(recs, mm.RawLineRecord(at, len(recs)+1))
	}
	add(local(2026, 12, 19, 20, 30), Manual{Kind: ManualResultKind, Map: "de_inferno", ScoreA: 1, ScoreB: 3}) // covered by the log (3-1, swapped)
	add(local(2026, 12, 19, 23, 30), Manual{Kind: ManualResultKind, Map: "de_dust2", ScoreA: 7, ScoreB: 13})  // no log data
	add(local(2026, 12, 19, 23, 40), Manual{Kind: ManualResultKind, Map: "de_nuke", ScoreA: 1, ScoreB: 0})
	add(local(2026, 12, 19, 23, 41), Manual{Kind: ManualCancelKind, ID: "de_nuke@2026-12-19T23:40:00"})
	recs = append(recs, store.Record{Time: local(2026, 12, 19, 23, 42), Text: "LIELO_MANUAL result map=kapot"})
	dir := PlayerDirectory{Players: map[uint32]DirEntry{1001: {Team: TeamA}, 1003: {Team: TeamB}}}
	m := Build(recs, dir, Options{})
	if m.Unparsed != 1 {
		t.Errorf("unparsed %d", m.Unparsed)
	}
	var vis, hidden []*Match
	for _, x := range m.Matches {
		if x.Status == StatusManual {
			if x.Hidden {
				hidden = append(hidden, x)
			} else {
				vis = append(vis, x)
			}
		}
	}
	if len(vis) != 1 || vis[0].Map != "de_dust2" || vis[0].Winner != TeamB || len(hidden) != 1 || hidden[0].Map != "de_inferno" {
		t.Fatalf("manual visible %v hidden %v", vis, hidden)
	}
	if len(m.Scopes(ScopeMatch)) != 3 {
		t.Errorf("match scopes %d (hidden manual must not be listed)", len(m.Scopes(ScopeMatch)))
	}
	tt := m.TeamTable(Scope{Kind: ScopeWeekend})
	if tt[0].Stats.MatchesPlayed != 2 || tt[0].Stats.MatchesWon != 1 || tt[1].Stats.MatchesWon != 1 || tt[1].Stats.Rounds != 4+20 || tt[1].Stats.RoundsWon != 1+13 {
		t.Errorf("teams %+v / %+v", tt[0].Stats, tt[1].Stats)
	}
	rows := m.PlayerTable(Scope{Kind: ScopeWeekend})
	if r := findRow(rows, "U:1003"); r.Stats.MatchesPlayed != 2 || r.Stats.MatchesWon != 1 || r.Stats.Kills != 2 {
		t.Errorf("Klaas %+v", r.Stats)
	}
}

func TestManualFormat(t *testing.T) {
	cases := []Manual{
		{Kind: ManualResultKind, Map: "de_dust2", ScoreA: 16, ScoreB: 14},
		{Kind: ManualResultKind, Map: `rare "map" naam`, ScoreA: 0, ScoreB: 0},
		{Kind: ManualCancelKind, ID: "de_dust2@2026-12-19T21:00:00"},
		{Kind: ManualSeriesKind, Label: "Finale – zolder vs woonkamer"},
		{Kind: ManualSeriesKind},
	}
	for _, c := range cases {
		txt := c.Text()
		got, err := ParseManual(txt)
		if err != nil || got != c {
			t.Errorf("%q → %+v, %v", txt, got, err)
		}
		if logline.ParseText(txt).Kind() != (logline.Unknown{}).Kind() {
			t.Errorf("%q should be Unknown for logline", txt)
		}
	}
	if got := cases[0].Text(); got != `LIELO_MANUAL result map="de_dust2" a=16 b=14` {
		t.Errorf("format %q", got)
	}
	for _, bad := range []string{"LIELO_MANUAL result a=1 b=2", `LIELO_MANUAL result map="x" a=x b=1`, "LIELO_MANUAL wat", `LIELO_MANUAL result map="x a=1`, "LIELO_MANUAL result map=x a=1 b=200"} {
		if _, err := ParseManual(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	if m, err := ParseManual(`LIELO_MANUAL result map=de_dust2 a=1 b=2 extra="later"`); err != nil || m.Map != "de_dust2" {
		t.Errorf("unknown keys must be ignored: %v", err)
	}
	rl := cases[0].RawLine(time.Date(2026, 12, 19, 21, 0, 0, 500, time.Local))
	if rl.Source != store.SourceManual || rl.Time.Nanosecond() != 0 {
		t.Errorf("rawline %+v", rl)
	}
}

// Idempotence: the same lines imported twice (file and again) via the store give the same model.
func TestIdempotentViaStore(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	in := ingest.New(st)
	for i := 0; i < 2; i++ {
		if _, err := in.ImportFile(fixtureLog); err != nil {
			t.Fatal(err)
		}
	}
	mm := Manual{Kind: ManualResultKind, Map: "de_dust2", ScoreA: 13, ScoreB: 3}
	for i := 0; i < 2; i++ {
		if _, err := st.Append([]store.RawLine{mm.RawLine(local(2026, 12, 19, 23, 0))}); err != nil {
			t.Fatal(err)
		}
	}
	once := Build(st.All(), PlayerDirectory{}, Options{})
	st.Close()
	st2, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	if _, err := ingest.New(st2).ImportDir(filepath.Dir(fixtureLog)); err != nil {
		t.Fatal(err)
	}
	again := Build(st2.All(), PlayerDirectory{}, Options{})
	for _, s := range []Scope{{Kind: ScopeWeekend}, {Kind: ScopeMatch, MatchID: once.Matches[0].ID}} {
		if !reflect.DeepEqual(once.PlayerTable(s), again.PlayerTable(s)) || !reflect.DeepEqual(once.TeamTable(s), again.TeamTable(s)) {
			t.Errorf("%s differs after re-import", s.Kind)
		}
	}
	checkGold(t, again, Scope{Kind: ScopeMatch, MatchID: again.Matches[0].ID})
	if len(again.Matches) != 3 {
		t.Errorf("matches %d (2 logged + 1 manual)", len(again.Matches))
	}
}

func TestSorting(t *testing.T) {
	m := Build(fixtureRecords(t), PlayerDirectory{}, Options{})
	rows := m.PlayerTable(Scope{Kind: ScopeWeekend})
	if rows[0].ID != "U:1001" || rows[1].ID != "U:1002" || rows[2].ID != "U:1003" {
		t.Errorf("default order %v %v %v", rows[0].ID, rows[1].ID, rows[2].ID)
	}
	SortPlayers(rows, SortDeaths, true)
	if rows[0].ID != "U:1003" {
		t.Errorf("by deaths: %v", rows[0].ID)
	}
	SortPlayers(rows, SortName, false)
	if rows[0].Name != "BOT Bert" || rows[4].Name != "Piet" {
		t.Errorf("by name: %v … %v", rows[0].Name, rows[4].Name)
	}
	SortPlayers(rows, SortADR, false)
	if rows[0].Name != "BOT Bert" || rows[4].Name != "Martijn" {
		t.Errorf("by ADR asc: %v … %v", rows[0].Name, rows[4].Name)
	}
	tt := m.TeamTable(Scope{Kind: ScopeWeekend})
	SortTeams(tt, SortDeaths, true)
	if tt[0].Team != TeamB {
		t.Error("teams by deaths")
	}
	for _, k := range SortKeys {
		_ = rows[0].Stats.Value(k.Key)
	}
}

func TestRoundScope(t *testing.T) {
	m := Build(fixtureRecords(t), PlayerDirectory{}, Options{})
	id := m.Matches[0].ID
	s := Scope{Kind: ScopeRound, MatchID: id, Round: 1} // round 2: Klaas kills Martijn, Piet team-kills Klaas
	rows := m.PlayerTable(s)
	if r := findRow(rows, "U:1004"); r.Stats.Kills != 0 || r.Stats.TeamKills != 1 || r.Stats.EnemyKills != 1 || r.Stats.Damage != 70 || r.Team != TeamB || r.Stats.RoundsWon != 1 {
		t.Errorf("Piet round 2 %+v", r)
	}
	tt := m.TeamTable(s)
	if tt[1].Stats.RoundsWon != 1 || tt[0].Stats.RoundsWon != 0 || tt[0].Stats.Rounds != 1 {
		t.Errorf("round teams %+v", tt)
	}
	if got := m.Label(s); !strings.HasPrefix(got, "Ronde 2 – de_inferno 20:02 · Team A 3–1 Team B") {
		t.Errorf("label %q", got)
	}
}

func TestDirectoryTeamsMixedTieHalftime(t *testing.T) {
	// spelers.ini says A={Martijn,Henk}, B={Klaas,Piet}, but the real teams
	// are mixed: {Martijn,Klaas} vs {Henk,Piet}, so every vote is a tie.
	// Group 1 wins all 4 rounds: after halftime it must still be the same
	// team, giving 4-0 (not 2-2 or 0-4).
	g := newGen(local(2026, 12, 19, 20, 0))
	g.match("de_dust2", []gp{pM, pK}, []gp{pH, pP}, []bool{true, true, true, true}, true)
	dir := PlayerDirectory{Players: map[uint32]DirEntry{
		1001: {Team: TeamA}, 1002: {Team: TeamA}, 1003: {Team: TeamB}, 1004: {Team: TeamB},
	}}
	m := Build(g.recs, dir, Options{})
	x := m.Matches[0]
	if x.Rounds[0].CTTeam != TeamA {
		t.Fatalf("round 1 CT team %s", x.Rounds[0].CTTeam)
	}
	for i, r := range x.Rounds {
		if r.WinnerTeam != TeamA {
			t.Errorf("round %d winner %s (CT=%s, %d-%d)", i+1, r.WinnerTeam, r.CTTeam, r.ScoreA, r.ScoreB)
		}
		if r.ScoreA != i+1 || r.ScoreB != 0 {
			t.Errorf("round %d score %d-%d", i+1, r.ScoreA, r.ScoreB)
		}
	}
	if x.ScoreA != 4 || x.ScoreB != 0 || x.Winner != TeamA {
		t.Errorf("match %d-%d winner %s", x.ScoreA, x.ScoreB, x.Winner)
	}
	if x.Teams[HumanID(1001)] != TeamA || x.Teams[HumanID(1003)] != TeamA ||
		x.Teams[HumanID(1002)] != TeamB || x.Teams[HumanID(1004)] != TeamB {
		t.Errorf("teams %v", x.Teams)
	}
}

func TestCacheConcurrentBuilds(t *testing.T) {
	recs := fixtureRecords(t)
	want := Build(recs, PlayerDirectory{}, Options{}).PlayerTable(Scope{Kind: ScopeWeekend})
	c := NewCache()
	done := make(chan []PlayerRow, 4)
	for i := 0; i < 4; i++ {
		go func() {
			done <- BuildCached(recs, PlayerDirectory{}, Options{}, c).PlayerTable(Scope{Kind: ScopeWeekend})
		}()
	}
	for i := 0; i < 4; i++ {
		got := <-done
		if len(got) != len(want) {
			t.Fatalf("rows %d, want %d", len(got), len(want))
		}
		for j := range got {
			if got[j].ID != want[j].ID || got[j].Stats.Kills != want[j].Stats.Kills || got[j].Stats.Damage != want[j].Stats.Damage {
				t.Errorf("row %d: %+v, want %+v", j, got[j], want[j])
			}
		}
	}
}

func TestManualSameMapOtherScoreStaysVisible(t *testing.T) {
	// dust2 logged at 20:00 (3-1); a second dust2 at 21:30 has no log and is
	// entered by hand with another score: it must count.
	g := newGen(local(2026, 12, 19, 20, 0))
	g.match("de_dust2", []gp{pM, pH}, []gp{pK, pP}, []bool{true, true, true, false}, true)
	g.recs = append(g.recs, Manual{Kind: ManualResultKind, Map: "de_dust2", ScoreA: 13, ScoreB: 9}.RawLineRecord(local(2026, 12, 19, 21, 30), len(g.recs)+1))
	g.recs = append(g.recs, Manual{Kind: ManualResultKind, Map: "de_dust2", ScoreA: 3, ScoreB: 1}.RawLineRecord(local(2026, 12, 19, 21, 0), len(g.recs)+1))
	m := Build(g.recs, PlayerDirectory{}, Options{})
	var vis, hidden []string
	for _, x := range m.Matches {
		if x.Status == StatusManual {
			s := fmt.Sprintf("%d-%d", x.ScoreA, x.ScoreB)
			if x.Hidden {
				hidden = append(hidden, s)
			} else {
				vis = append(vis, s)
			}
		}
	}
	if fmt.Sprint(vis) != "[13-9]" || fmt.Sprint(hidden) != "[3-1]" {
		t.Errorf("visible %v hidden %v", vis, hidden)
	}
}

// Correcting a manual result: withdraw it and enter it again with the same map
// and time. The new entry must stay visible (entry token in the ID), while old
// lines without a token keep their old ID.
func TestManualCorrection(t *testing.T) {
	var recs []store.Record
	add := func(at time.Time, mm Manual) {
		recs = append(recs, mm.RawLineRecord(at, len(recs)+1))
	}
	at := local(2026, 12, 19, 10, 30)
	old := Manual{Kind: ManualResultKind, Map: "de_mirage", ScoreA: 5, ScoreB: 13} // pre-stap-8 line
	add(at, old)
	add(at.Add(time.Minute), Manual{Kind: ManualCancelKind, ID: old.ResultID(at)})
	if old.ResultID(at) != "de_mirage@2026-12-19T10:30:00" {
		t.Fatalf("old ID %q", old.ResultID(at))
	}
	first := Manual{Kind: ManualResultKind, Map: "de_dust2", ScoreA: 13, ScoreB: 9, Entry: NewEntryToken()}
	add(at, first)
	add(at.Add(time.Minute), Manual{Kind: ManualCancelKind, ID: first.ResultID(at)})
	fixed := Manual{Kind: ManualResultKind, Map: "de_dust2", ScoreA: 13, ScoreB: 7, Entry: NewEntryToken()}
	add(at, fixed)
	twin := Manual{Kind: ManualResultKind, Map: "de_dust2", ScoreA: 13, ScoreB: 7, Entry: NewEntryToken()} // a second real match
	add(at, twin)
	if first.Entry == fixed.Entry || fixed.Entry == twin.Entry {
		t.Fatal("entry tokens must differ")
	}
	m := Build(recs, PlayerDirectory{}, Options{})
	var vis []string
	for _, x := range m.Matches {
		if x.Status == StatusManual && !x.Hidden {
			vis = append(vis, x.ID)
		}
	}
	if len(vis) != 2 || vis[0] == vis[1] || (vis[0] != fixed.ResultID(at) && vis[1] != fixed.ResultID(at)) {
		t.Fatalf("visible %v", vis)
	}
	// Round trip of the line with n=.
	got, err := ParseManual(fixed.Text())
	if err != nil || got != fixed {
		t.Fatalf("parse %q: %+v %v", fixed.Text(), got, err)
	}
}
