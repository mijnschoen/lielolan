package logline

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out
}

func parseFixture(t *testing.T, path string) (lines []Line, posts int) {
	t.Helper()
	posts = 1
	for i, raw := range readLines(t, path) {
		if raw == "--- POST ---" {
			posts++
			continue
		}
		l, ok := ParseLine(raw)
		if !ok {
			t.Fatalf("%s:%d: no valid prefix: %q", path, i+1, raw)
		}
		lines = append(lines, l)
	}
	return lines, posts
}

func TestFixturesSameContent(t *testing.T) {
	file, _ := parseFixture(t, "testdata/match1.log")
	http, posts := parseFixture(t, "testdata/match1.http.txt")
	if posts != 3 {
		t.Errorf("http fixture has %d POST bodies, want 3", posts)
	}
	if len(file) != len(http) || len(file) < 200 {
		t.Fatalf("line counts: file %d, http %d", len(file), len(http))
	}
	dupes := 0
	for i := range file {
		f, h := file[i], http[i]
		if f.Text != h.Text || !f.Time.Equal(h.Time.Truncate(time.Second)) || f.HasMillis || !h.HasMillis {
			t.Fatalf("line %d differs:\n%v %q\n%v %q", i, f.Time, f.Text, h.Time, h.Text)
		}
		if i > 0 && f.Text == file[i-1].Text && f.Time.Equal(file[i-1].Time) {
			dupes++
		}
	}
	if dupes == 0 {
		t.Error("fixture needs two identical lines in the same second (dedup test in step 2)")
	}
	// Only the deliberately unknown lines may be Unknown.
	for _, l := range file {
		if _, u := l.Event.(Unknown); u && !strings.HasPrefix(l.Text, "rcon from ") && !strings.Contains(l.Text, `triggered "Planted_The_Bomb"`) {
			t.Errorf("unexpected Unknown: %q", l.Text)
		}
	}
	// round_stats: one block per Freeze period, also when a block spans two POSTs.
	for name, lines := range map[string][]Line{"file": file, "http": http} {
		var a RoundStatsAssembler
		var rounds []int
		var last RoundStatsJSON
		freezes := 0
		for _, l := range lines {
			if _, ok := l.Event.(FreezeStart); ok {
				freezes++
			}
			if rs, ok := a.Feed(l); ok {
				rounds = append(rounds, rs.RoundNumber)
				if rs.RoundNumber == 4 {
					last = rs
				}
			}
		}
		if got := fmt.Sprint(freezes, rounds); got != "6 [1 2 3 4 1 2]" {
			t.Errorf("%s: freezes:rounds = %s", name, got)
		}
		if p := last.Players[0]; p.AccountID != 1001 || p.Side != SideT || p.Int("kills") != 3 || p.Int("dmg") != 249 {
			t.Errorf("%s: round 4 block (floats) wrong: %+v", name, p)
		}
	}
}

// tally is a minimal re-derivation of the rules in testdata/README.md, used to
// check the hand-computed golden totals. The real derivation lives in stats (step 3).
type tally struct {
	K, EK, D, A, TK, S, HS, Dmg, Played, Won int
}

func playerKey(p PlayerRef) string {
	if p.IsBot {
		return "BOT " + p.Name
	}
	return strconv.FormatUint(uint64(p.SteamID3), 10)
}

func TestFixtureGoldenTotals(t *testing.T) {
	lines, _ := parseFixture(t, "testdata/match1.log")
	// Match 1 = first Match_Start .. Game Over.
	start, end := -1, -1
	for i, l := range lines {
		switch e := l.Event.(type) {
		case WorldTrigger:
			if e.Name == "Match_Start" && start < 0 {
				start = i
			}
		case GameOver:
			if end < 0 {
				end = i
			}
		}
	}
	// Match 2 must be aborted: a Match_Start after Game Over, then a restart, no second Game Over.
	var m2, restart, over2 bool
	for _, l := range lines[end+1:] {
		switch e := l.Event.(type) {
		case WorldTrigger:
			if e.Name == "Match_Start" {
				m2 = true
			}
			if m2 && e.IsRestart() {
				restart = true
			}
		case GameOver:
			over2 = true
		}
	}
	if start < 0 || end < 0 || !m2 || !restart || over2 {
		t.Fatalf("fixture structure: start %d end %d m2 %v restart %v over2 %v", start, end, m2, restart, over2)
	}

	tl := map[string]*tally{}
	get := func(p PlayerRef) *tally {
		k := playerKey(p)
		if tl[k] == nil {
			tl[k] = &tally{}
		}
		return tl[k]
	}
	side := map[string]Side{}
	team := map[string]string{} // A = CT in round 1
	hp := map[string]int{}
	round := 0
	scoreA, scoreB := 0, 0
	seen := func(p PlayerRef) {
		if p.Side == SideCT || p.Side == SideT {
			side[playerKey(p)] = p.Side
		}
	}
	for _, l := range lines[start : end+1] {
		switch e := l.Event.(type) {
		case WorldTrigger:
			if e.Name == "Round_Start" {
				round++
				hp = map[string]int{}
			}
		case SwitchTeam:
			side[playerKey(e.Player)] = e.To
		case Attack:
			seen(e.Attacker)
			seen(e.Victim)
			v := playerKey(e.Victim)
			if _, ok := hp[v]; !ok {
				hp[v] = 100
			}
			d := min(e.Damage, hp[v])
			hp[v] -= d
			if e.Attacker.Side != e.Victim.Side {
				get(e.Attacker).Dmg += d
			}
		case Kill:
			seen(e.Attacker)
			seen(e.Victim)
			get(e.Victim).D++
			if e.TeamKill() {
				get(e.Attacker).TK++
				get(e.Attacker).K--
			} else {
				get(e.Attacker).K++
				get(e.Attacker).EK++
				if e.Headshot {
					get(e.Attacker).HS++
				}
			}
		case Assist:
			if e.Assister.Side != e.Victim.Side {
				get(e.Assister).A++
			}
		case Suicide:
			get(e.Player).D++
			get(e.Player).S++
		case BombDeath:
			get(e.Player).D++
		case TeamWin:
			for k, s := range side {
				if round == 1 && team[k] == "" {
					team[k] = map[Side]string{SideCT: "A", SideT: "B"}[s]
				}
				p := tl[k]
				if p == nil {
					p = &tally{}
					tl[k] = p
				}
				p.Played++
				if s == e.Side {
					p.Won++
				}
			}
			winner := "B"
			for k, s := range side {
				if s == e.Side {
					winner = team[k]
					break
				}
			}
			if winner == "A" {
				scoreA++
			} else {
				scoreB++
			}
		}
	}
	// Golden values: keep in sync with testdata/README.md.
	want := map[string]tally{
		"1001":     {K: 5, EK: 5, D: 1, A: 1, HS: 3, Dmg: 449, Played: 4, Won: 3},
		"1002":     {K: 2, EK: 2, D: 2, A: 1, HS: 2, Dmg: 284, Played: 4, Won: 3},
		"1003":     {K: 2, EK: 2, D: 4, A: 0, S: 1, HS: 2, Dmg: 200, Played: 4, Won: 1},
		"1004":     {K: 0, EK: 1, D: 3, A: 0, TK: 1, HS: 1, Dmg: 97, Played: 4, Won: 1},
		"BOT Bert": {K: 0, EK: 0, D: 3, A: 1, Dmg: 89, Played: 4, Won: 1},
	}
	if len(tl) != len(want) {
		t.Errorf("players: got %d, want %d", len(tl), len(want))
	}
	for k, w := range want {
		if g := tl[k]; g == nil || *g != w {
			t.Errorf("%s: got %+v, want %+v", k, g, w)
		}
	}
	wantTeam := map[string]string{"1001": "A", "1002": "A", "1003": "B", "1004": "B", "BOT Bert": "B"}
	for k, w := range wantTeam {
		if team[k] != w {
			t.Errorf("team %s = %q, want %q", k, team[k], w)
		}
	}
	if round != 4 || scoreA != 3 || scoreB != 1 {
		t.Errorf("rounds %d, score A %d : B %d; want 4, 3:1", round, scoreA, scoreB)
	}
}
