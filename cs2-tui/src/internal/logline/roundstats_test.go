package logline

import (
	"strings"
	"testing"
)

// Real block from docs/ONDERZOEK.md §3.
const realBlock = `L 07/03/2024 - 23:50:19: JSON_BEGIN{
L 07/03/2024 - 23:50:19: "name": "round_stats",
L 07/03/2024 - 23:50:19: "round_number" : "19",
L 07/03/2024 - 23:50:19: "score_t" : "12",
L 07/03/2024 - 23:50:19: "score_ct" : "6",
L 07/03/2024 - 23:50:19: "map" : "de_mirage",
L 07/03/2024 - 23:50:19: "server" : "LieLoLan",
L 07/03/2024 - 23:50:19: "fields" : "             accountid,   team,  money,  kills, deaths,assists,    dmg,    hsp,    kdr,    adr,    mvp,     ef,     ud,     3k,     4k,     5k,clutchk, firstk,pistolk,sniperk, blindk,  bombk,firedmg,uniquek,  dinks,chickenk"
L 07/03/2024 - 23:50:19: "players" : {
L 07/03/2024 - 23:50:19: "player_1" : "              610675,      2,   8550,     19,      9,      4,   1953,  42.11,   2.11,    108,      4,      5,     67,      1,      0,      0,      0,      2,      3,      0,      0,      1,     56,     11,      6,      1"
L 07/03/2024 - 23:50:19: "player_10" : "                   0,      0,    800,      0,      0,      0,      0,   0.00,   0.00,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0"
L 07/03/2024 - 23:50:19: }}JSON_END`

func feedAll(t *testing.T, a *RoundStatsAssembler, text string) []RoundStatsJSON {
	t.Helper()
	var out []RoundStatsJSON
	for _, raw := range strings.Split(text, "\n") {
		l, ok := ParseLine(raw)
		if !ok {
			continue
		}
		if rs, done := a.Feed(l); done {
			out = append(out, rs)
		}
	}
	return out
}

func TestRoundStatsReal(t *testing.T) {
	var a RoundStatsAssembler
	got := feedAll(t, &a, realBlock)
	if len(got) != 1 {
		t.Fatalf("got %d blocks", len(got))
	}
	rs := got[0]
	if rs.RoundNumber != 19 || rs.ScoreT != 12 || rs.ScoreCT != 6 || rs.Map != "de_mirage" || rs.Server != "LieLoLan" || len(rs.Fields) != 26 || len(rs.Players) != 2 {
		t.Fatalf("header wrong: %+v", rs)
	}
	p := rs.Players[0]
	if p.AccountID != 610675 || p.Side != SideT || p.Int("kills") != 19 || p.Int("deaths") != 9 || p.Int("assists") != 4 ||
		p.Int("dmg") != 1953 || p.Get("hsp") != 42.11 || p.Int("mvp") != 4 || p.Int("3k") != 1 || p.Int("chickenk") != 1 {
		t.Errorf("player_1 wrong: %+v", p)
	}
	if q := rs.Players[1]; q.AccountID != 0 || q.Side != SideNone || q.Int("money") != 800 {
		t.Errorf("player_10 wrong: %+v", q)
	}
	if a.Pending() {
		t.Error("still pending")
	}
}

func TestRoundStatsFloatsAndOrder(t *testing.T) {
	// Different column order, floats, and an interleaved non-JSON line.
	block := `10/01/2026 - 10:00:00.001 - JSON_BEGIN{
10/01/2026 - 10:00:00.002 - "name": "round_stats",
10/01/2026 - 10:00:00.003 - "round_number" : "3.000000",
10/01/2026 - 10:00:00.004 - "fields" : " team, kills, accountid, dmg"
10/01/2026 - 10:00:00.005 - World triggered "Round_Start"
10/01/2026 - 10:00:00.006 - "players" : {
10/01/2026 - 10:00:00.007 - "player_1" : "3.000000, 2.000000, 1001.000000, 133.500000"
10/01/2026 - 10:00:00.008 - "player_2" : "2, 1"
10/01/2026 - 10:00:00.009 - }}JSON_END`
	var a RoundStatsAssembler
	got := feedAll(t, &a, block)
	if len(got) != 1 {
		t.Fatalf("got %d", len(got))
	}
	rs := got[0]
	p := rs.Players[0]
	if rs.RoundNumber != 3 || p.AccountID != 1001 || p.Side != SideCT || p.Int("kills") != 2 || p.Get("dmg") != 133.5 {
		t.Errorf("wrong: %+v", rs)
	}
	if q := rs.Players[1]; q.Side != SideT || q.Int("kills") != 1 || q.AccountID != 0 {
		t.Errorf("short row wrong: %+v", q)
	}
}

func TestRoundStatsBroken(t *testing.T) {
	var a RoundStatsAssembler
	// end without begin, other JSON names, a restarted block, missing fields
	text := `L 07/03/2024 - 23:50:19: }}JSON_END
L 07/03/2024 - 23:50:19: JSON_BEGIN{
L 07/03/2024 - 23:50:19: "name": "something_else",
L 07/03/2024 - 23:50:19: "fields" : "a"
L 07/03/2024 - 23:50:19: }}JSON_END
L 07/03/2024 - 23:50:19: JSON_BEGIN{
L 07/03/2024 - 23:50:19: "name": "round_stats",
L 07/03/2024 - 23:50:19: }}JSON_END
L 07/03/2024 - 23:50:19: JSON_BEGIN{
L 07/03/2024 - 23:50:19: "name": "round_stats",
L 07/03/2024 - 23:50:19: "fields" : "accountid"
` + realBlock
	got := feedAll(t, &a, text)
	if len(got) != 1 || got[0].RoundNumber != 19 {
		t.Fatalf("got %+v", got)
	}
	// oversized block is dropped
	var b strings.Builder
	b.WriteString("L 07/03/2024 - 23:50:19: JSON_BEGIN{\n")
	for i := 0; i < maxJSONLines+5; i++ {
		b.WriteString("L 07/03/2024 - 23:50:19: \"name\": \"round_stats\",\n")
	}
	b.WriteString("L 07/03/2024 - 23:50:19: }}JSON_END")
	if got := feedAll(t, &a, b.String()); len(got) != 0 {
		t.Errorf("oversized block accepted")
	}
}
