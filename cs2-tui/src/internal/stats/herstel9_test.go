package stats

import (
	"strings"
	"testing"
	"time"

	"lielolan/cs2tui/internal/store"
)

// fixtureUntilGameOver returns the fixture records up to and incl. Game Over.
func fixtureUntilGameOver(t *testing.T) []store.Record {
	recs := fixtureRecords(t)
	for i, r := range recs {
		if strings.HasPrefix(r.Text, "Game Over:") {
			return recs[:i+1]
		}
	}
	t.Fatal("no Game Over in fixture")
	return nil
}

// appendGen appends generated lines (renumbered) after recs, starting 1 min later.
func appendGen(recs []store.Record, f func(g *gen)) []store.Record {
	g := newGen(recs[len(recs)-1].Time.Add(time.Minute))
	f(g)
	out := append([]store.Record(nil), recs...)
	for _, r := range g.recs {
		r.Seq = int64(len(out) + 1)
		out = append(out, r)
	}
	return out
}

func completed(m *Model) []*Match {
	var out []*Match
	for _, x := range m.Matches {
		if x.Status == StatusCompleted {
			out = append(out, x)
		}
	}
	return out
}

// R4: after Game Over the next match on the same map is recognised, with a
// new Match_Start but without Loading map, and also without Match_Start.
func TestNextMatchAfterGameOver(t *testing.T) {
	a, b := []gp{pM, pH}, []gp{pK, pP}
	for _, withStart := range []bool{true, false} {
		recs := appendGen(fixtureUntilGameOver(t), func(g *gen) {
			g.match("de_inferno", a, b, []bool{true, true}, true)
		})
		var keep []store.Record
		for _, r := range recs {
			if r.Seq > 165 && (strings.HasPrefix(r.Text, "Loading map") ||
				(!withStart && strings.Contains(r.Text, `"Match_Start"`))) {
				continue
			}
			keep = append(keep, r)
		}
		m := Build(keep, PlayerDirectory{}, Options{})
		c := completed(m)
		if len(c) != 2 || len(c[1].Rounds) != 2 {
			t.Fatalf("withStart=%v: %d completed matches", withStart, len(c))
		}
		if !strings.HasPrefix(c[1].ID, "de_inferno@") {
			t.Fatalf("map: %s", c[1].ID)
		}
		for _, x := range m.Matches {
			if x.Status == StatusAborted {
				t.Fatalf("withStart=%v: unexpected aborted match %s", withStart, x.ID)
			}
		}
	}
}

// Warmup rounds after Game Over (Round_Start without a team win) followed by a
// real Match_Start leave no extra (aborted) match behind.
func TestWarmupAfterGameOverLeavesNoTrace(t *testing.T) {
	recs := appendGen(fixtureUntilGameOver(t), func(g *gen) {
		g.add(`World triggered "Round_Start"`)
		g.wait(20 * time.Second)
		g.add(`World triggered "Round_Start"`)
		g.wait(20 * time.Second)
		g.match("de_inferno", []gp{pM, pH}, []gp{pK, pP}, []bool{false}, true)
	})
	m := Build(recs, PlayerDirectory{}, Options{})
	if len(m.Matches) != 2 || len(completed(m)) != 2 {
		for _, x := range m.Matches {
			t.Logf("%s %s %d", x.ID, x.Status, len(x.Rounds))
		}
		t.Fatalf("%d matches", len(m.Matches))
	}
}

// R2: Deathmatch gives no counting match; the mode is known for the UI.
func TestDeathmatchNoStats(t *testing.T) {
	g := newGen(local(2026, 12, 19, 21, 0))
	g.add(`rcon from "127.0.0.1:5000": command "sv_gravity 800; mp_teammates_are_enemies 0; game_type 1; game_mode 2; changelevel de_dust2"`)
	g.add(`Loading map "de_dust2"`)
	g.add(`rcon from "127.0.0.1:5000": command "mp_timelimit 10; mp_teammates_are_enemies 1; mp_warmup_end"`)
	g.add(`World triggered "Match_Start" on "de_dust2"`)
	g.add(`World triggered "Round_Start"`)
	for i := 0; i < 3; i++ {
		g.wait(time.Second)
		g.add(`%s [0 0 0] killed %s [1 1 1] with "ak47"`, pM.ref("CT"), pH.ref("CT"))
	}
	g.add(`Game Over: deathmatch mg_dm de_dust2 score 0:0 after 10 min`)
	m := Build(g.recs, PlayerDirectory{}, Options{})
	if m.NoStatsMode != ModeDeathmatch {
		t.Fatalf("mode %q", m.NoStatsMode)
	}
	for _, x := range m.Matches {
		if x.Counts() {
			t.Fatalf("DM match counts: %+v", x)
		}
	}
	if rows := m.PlayerTable(Scope{Kind: ScopeWeekend}); len(rows) != 0 {
		t.Fatalf("weekend rows: %+v", rows)
	}
	// Arms Race via the map prefix only.
	g = newGen(local(2026, 12, 19, 22, 0))
	g.add(`Loading map "ar_baggage"`)
	if m := Build(g.recs, PlayerDirectory{}, Options{}); m.NoStatsMode != ModeArmsRace {
		t.Fatalf("AR: %q", m.NoStatsMode)
	}
}

// R2: with mp_teammates_are_enemies on, a kill on the same side is a normal
// kill (no teamkill, no -1) in a match that does count.
func TestTeammatesAreEnemiesNoTeamkill(t *testing.T) {
	for _, viaCvar := range []bool{false, true} {
		g := newGen(local(2026, 12, 19, 21, 0))
		if viaCvar {
			g.add(`server_cvar: "mp_teammates_are_enemies" "1"`)
		} else {
			g.add(`rcon from "127.0.0.1:5000": command "mp_teammates_are_enemies 0; mp_maxrounds 2; mp_teammates_are_enemies 1"`)
		}
		g.match("de_mirage", []gp{pM, pH}, []gp{pK, pP}, []bool{true, true}, true)
		// Insert a same-side kill in round 1 (Martijn kills Henk, both CT).
		var recs []store.Record
		done := false
		for _, r := range g.recs {
			recs = append(recs, r)
			if !done && r.Text == `World triggered "Round_Start"` {
				recs = append(recs, store.Record{Seq: r.Seq, Time: r.Time,
					Text: pM.ref("CT") + ` [0 0 0] killed ` + pH.ref("CT") + ` [1 1 1] with "ak47"`})
				done = true
			}
		}
		m := Build(recs, PlayerDirectory{}, Options{})
		row := findRow(m.PlayerTable(Scope{Kind: ScopeWeekend}), HumanID(1001))
		if row == nil || row.Stats.TeamKills != 0 || row.Stats.Kills != 5 {
			t.Fatalf("viaCvar=%v: %+v", viaCvar, row)
		}
	}
	// Without the setting it stays a teamkill.
	g := newGen(local(2026, 12, 19, 21, 0))
	g.match("de_mirage", []gp{pM, pH}, []gp{pK, pP}, []bool{true}, true)
	var recs []store.Record
	for _, r := range g.recs {
		recs = append(recs, r)
		if r.Text == `World triggered "Round_Start"` {
			recs = append(recs, store.Record{Time: r.Time, Text: pM.ref("CT") + ` [0 0 0] killed ` + pH.ref("CT") + ` [1 1 1] with "ak47"`})
		}
	}
	row := findRow(Build(recs, PlayerDirectory{}, Options{}).PlayerTable(Scope{Kind: ScopeWeekend}), HumanID(1001))
	if row == nil || row.Stats.TeamKills != 1 || row.Stats.Kills != 1 {
		t.Fatalf("teamkill: %+v", row)
	}
}

// R1b: the same kills from file and live stream in one match are flagged.
func TestDuplicateDiagnosis(t *testing.T) {
	recs := fixtureUntilGameOver(t)
	for i := range recs {
		recs[i].Source = store.SourceHTTP
	}
	m := Build(recs, PlayerDirectory{}, Options{})
	if len(m.DupSuspects()) != 0 {
		t.Fatalf("clean data flagged: %v", m.DupSuspects())
	}
	// The file copy 5 s later (not caught by the safety net).
	var dup []store.Record
	for _, r := range recs {
		dup = append(dup, r)
	}
	for _, r := range recs {
		if strings.Contains(r.Text, " killed ") {
			f := r
			f.Source, f.Time = store.SourceFile, r.Time.Add(5*time.Second)
			dup = append(dup, f)
		}
	}
	sortRecs(dup)
	m = Build(dup, PlayerDirectory{}, Options{})
	if len(m.DupSuspects()) != 1 {
		t.Fatalf("doubled kills not flagged: %v", m.DupSuspects())
	}
}

func sortRecs(rs []store.Record) {
	for i := 1; i < len(rs); i++ {
		for j := i; j > 0 && rs[j].Time.Before(rs[j-1].Time); j-- {
			rs[j], rs[j-1] = rs[j-1], rs[j]
		}
	}
	for i := range rs {
		rs[i].Seq = int64(i + 1)
	}
}
