package stats

import (
	"bufio"
	"fmt"
	"os"
	"testing"
	"time"

	"lielolan/cs2tui/internal/logline"
	"lielolan/cs2tui/internal/store"
)

const fixtureLog = "../logline/testdata/match1.log"

// fixtureRecords reads match1.log as store records (in file order).
func fixtureRecords(t testing.TB) []store.Record {
	t.Helper()
	f, err := os.Open(fixtureLog)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []store.Record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		l, ok := logline.ParseLine(sc.Text())
		if !ok {
			t.Fatalf("bad fixture line %q", sc.Text())
		}
		out = append(out, store.Record{Seq: int64(len(out) + 1), Time: l.Time, Text: l.Text})
	}
	return out
}

// gen builds synthetic log lines.
type gen struct {
	t    time.Time
	recs []store.Record
}

func newGen(t time.Time) *gen { return &gen{t: t} }

func (g *gen) add(format string, a ...any) {
	g.recs = append(g.recs, store.Record{Seq: int64(len(g.recs) + 1), Time: g.t, Text: fmt.Sprintf(format, a...)})
}

func (g *gen) wait(d time.Duration) { g.t = g.t.Add(d) }

type gp struct {
	name string
	id   uint32 // 0 = bot
}

func (p gp) ref(side string) string {
	if p.id == 0 {
		return fmt.Sprintf(`"%s<9><BOT><%s>"`, p.name, side)
	}
	return fmt.Sprintf(`"%s<%d><[U:1:%d]><%s>"`, p.name, p.id%100, p.id, side)
}

func longSide(s string) string {
	if s == "T" {
		return "TERRORIST"
	}
	return s
}

// match writes a full match: team a starts CT, halftime after rounds/2.
// winners[i] true = team a wins round i. In each round the winning team's
// first player kills every opponent with one 100-damage headshot.
func (g *gen) match(mapName string, a, b []gp, winners []bool, gameOver bool) {
	g.add(`Loading map "%s"`, mapName)
	sideA, sideB := "CT", "T"
	for _, p := range a {
		g.add(`%s switched from team <Unassigned> to <%s>`, p.ref("")[:len(p.ref(""))-3]+`"`, longSide(sideA))
	}
	for _, p := range b {
		g.add(`%s switched from team <Unassigned> to <%s>`, p.ref("")[:len(p.ref(""))-3]+`"`, longSide(sideB))
	}
	g.wait(30 * time.Second)
	g.add(`World triggered "Match_Start" on "%s"`, mapName)
	ct, t := 0, 0
	for i, aWins := range winners {
		if i == len(winners)/2 && i > 0 {
			sideA, sideB = sideB, sideA
			ct, t = t, ct // scores follow the teams
			for _, p := range a {
				g.add(`%s switched from team <%s> to <%s>`, p.ref("")[:len(p.ref(""))-3]+`"`, longSide(sideB), longSide(sideA))
			}
			for _, p := range b {
				g.add(`%s switched from team <%s> to <%s>`, p.ref("")[:len(p.ref(""))-3]+`"`, longSide(sideA), longSide(sideB))
			}
		}
		g.wait(15 * time.Second)
		g.add(`World triggered "Round_Start"`)
		win, lose, ws, ls := a, b, sideA, sideB
		if !aWins {
			win, lose, ws, ls = b, a, sideB, sideA
		}
		for _, v := range lose {
			g.wait(time.Second)
			g.add(`%s [0 0 0] attacked %s [1 1 1] with "ak47" (damage "100") (damage_armor "0") (health "0") (armor "0") (hitgroup "head")`,
				win[0].ref(longSide(ws)), v.ref(longSide(ls)))
			g.add(`%s [0 0 0] killed %s [1 1 1] with "ak47" (headshot)`, win[0].ref(longSide(ws)), v.ref(longSide(ls)))
		}
		if ws == "CT" {
			ct++
		} else {
			t++
		}
		notice := "SFUI_Notice_CTs_Win"
		if ws == "T" {
			notice = "SFUI_Notice_Terrorists_Win"
		}
		g.add(`Team "%s" triggered "%s" (CT "%d") (T "%d")`, longSide(ws), notice, ct, t)
		g.add(`World triggered "Round_End"`)
	}
	if gameOver {
		g.add(`Game Over: competitive mg_active %s score %d:%d after 30 min`, mapName, ct, t)
	}
}

var (
	pM = gp{"Martijn", 1001}
	pH = gp{"Henk", 1002}
	pK = gp{"Klaas", 1003}
	pP = gp{"Piet", 1004}
	pB = gp{"Bert", 0}
)

func local(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, time.Local)
}

func findRow(rows []PlayerRow, id PlayerID) *PlayerRow {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

// RawLineRecord is RawLine as a store record (for tests without a store).
func (m Manual) RawLineRecord(t time.Time, seq int) store.Record {
	rl := m.RawLine(t)
	return store.Record{Seq: int64(seq), Time: rl.Time, Text: rl.Text, Source: rl.Source}
}
