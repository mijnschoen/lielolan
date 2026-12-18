package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"lielolan/cs2tui/internal/export"
	"lielolan/cs2tui/internal/stats"
)

// Board is the scoreboard of the running match, or else of the last
// completed match.
type Board struct {
	Live    bool
	Match   *stats.Match
	ScoreA  int
	ScoreB  int
	Players []stats.PlayerRow
	Teams   []stats.TeamRow
}

// CurrentBoard picks the live match, else the last match that counts.
func CurrentBoard(m *stats.Model) (Board, bool) {
	if m == nil {
		return Board{}, false
	}
	if lv, ok := m.LiveView(); ok && lv.Match != nil {
		return Board{Live: true, Match: lv.Match, ScoreA: lv.ScoreA, ScoreB: lv.ScoreB, Players: lv.Players, Teams: lv.Teams}, true
	}
	for i := len(m.Matches) - 1; i >= 0; i-- {
		x := m.Matches[i]
		if x.Counts() && x.Status != stats.StatusManual {
			sc := stats.Scope{Kind: stats.ScopeMatch, MatchID: x.ID}
			return Board{Match: x, ScoreA: x.ScoreA, ScoreB: x.ScoreB, Players: m.PlayerTable(sc), Teams: m.TeamTable(sc)}, true
		}
	}
	return Board{}, false
}

// pad pads or cuts s to n display cells (runes; names are plain text).
func pad(s string, n int) string {
	c := utf8.RuneCountInString(s)
	if c > n {
		r := []rune(s)
		return string(r[:n-1]) + "."
	}
	return s + strings.Repeat(" ", n-c)
}

func hsText(s stats.Stats) string {
	if p, ok := s.HSPercent(); ok {
		return export.Dec(p, 0) + "%"
	}
	return "-"
}

// boardHeader is the column header of a scoreboard row.
var boardHeader = pad("Speler", 20) + fmt.Sprintf("%4s %4s %4s %7s %5s %6s", "K", "D", "A", "ADR", "HS%", "Schade")

func boardRow(r stats.PlayerRow) string {
	s := r.Stats
	return pad(r.Name, 20) + fmt.Sprintf("%4d %4d %4d %7s %5s %6d", s.Kills, s.Deaths, s.Assists, export.Dec(s.ADR(), 1), hsText(s), s.Damage)
}

// Timeline renders the rounds as "1:A 2:B | 3:A" (| = change of sides).
func Timeline(x *stats.Match) string {
	var b strings.Builder
	var prevCT stats.TeamID
	for i, r := range x.Rounds {
		if i > 0 && r.CTTeam != prevCT && prevCT != "" && r.CTTeam != "" {
			b.WriteString("| ")
		}
		prevCT = r.CTTeam
		w := string(r.WinnerTeam)
		if !r.Ended {
			w = "..."
		} else if w == "" {
			w = "?"
		}
		fmt.Fprintf(&b, "%d:%s ", i+1, w)
	}
	return strings.TrimSpace(b.String())
}

// BoardLines renders the scoreboard as plain text lines (also for --headless).
func BoardLines(m *stats.Model) []string {
	bd, ok := CurrentBoard(m)
	if !ok {
		return []string{"Nog geen wedstrijd. Start een modus of wacht op de logstroom van de server."}
	}
	x := bd.Match
	state := "LIVE"
	if !bd.Live {
		state = "laatste wedstrijd, " + x.Status.Label()
	}
	lines := []string{
		fmt.Sprintf("%s  %s  (%s)", x.Map, x.Start.Format("02-01 15:04"), state),
		fmt.Sprintf("%s  %d - %d  %s", m.TeamName(stats.TeamA), bd.ScoreA, bd.ScoreB, m.TeamName(stats.TeamB)),
		"Rondes: " + Timeline(x),
	}
	for _, t := range []stats.TeamID{stats.TeamA, stats.TeamB} {
		var rows []stats.PlayerRow
		for _, r := range bd.Players {
			if r.Team == t {
				rows = append(rows, r)
			}
		}
		stats.SortPlayers(rows, stats.SortKills, true)
		title := m.TeamName(t)
		if title != "Team "+string(t) {
			title = "Team " + string(t) + ": " + title
		}
		lines = append(lines, "", title, boardHeader)
		for _, r := range rows {
			lines = append(lines, boardRow(r))
		}
	}
	var other []stats.PlayerRow
	for _, r := range bd.Players {
		if r.Team != stats.TeamA && r.Team != stats.TeamB {
			other = append(other, r)
		}
	}
	if len(other) > 0 {
		lines = append(lines, "", "Zonder team", boardHeader)
		for _, r := range other {
			lines = append(lines, boardRow(r))
		}
	}
	return lines
}

// BoardText is BoardLines joined.
func BoardText(m *stats.Model) string { return strings.Join(BoardLines(m), "\n") + "\n" }

// StatsColumns are the columns of the Statistieken screen.
var playerCols = []struct {
	Title string
	Width int
	Key   stats.SortKey
}{
	{"Naam", 20, stats.SortName}, {"K", 4, stats.SortKills}, {"D", 4, stats.SortDeaths}, {"A", 4, stats.SortAssists},
	{"K/D", 5, stats.SortKD}, {"ADR", 6, stats.SortADR}, {"HS%", 5, stats.SortHS}, {"Schade", 7, stats.SortDamage},
	{"Rnd", 4, stats.SortRounds}, {"RW", 4, stats.SortRoundsWon}, {"WW", 3, stats.SortMatchesWon}, {"MVP", 4, stats.SortMVP},
	{"Util", 5, stats.SortUtility}, {"Flits", 5, stats.SortEnemiesFlashd}, {"TK", 3, stats.SortTeamKills},
}

func statCells(name string, s stats.Stats) []string {
	return []string{
		name, fmt.Sprint(s.Kills), fmt.Sprint(s.Deaths), fmt.Sprint(s.Assists), export.Dec(s.KD(), 2),
		export.Dec(s.ADR(), 1), hsText(s), fmt.Sprint(s.Damage), fmt.Sprint(s.Rounds), fmt.Sprint(s.RoundsWon),
		fmt.Sprint(s.MatchesWon), fmt.Sprint(s.MVP), fmt.Sprint(s.UtilityDamage), fmt.Sprint(s.EnemiesFlashed), fmt.Sprint(s.TeamKills),
	}
}

func tableLine(cells []string) string {
	var b strings.Builder
	for i, c := range cells {
		w := playerCols[i].Width
		if i == 0 {
			b.WriteString(pad(c, w))
		} else {
			b.WriteString(" ")
			b.WriteString(strings.Repeat(" ", max(0, w-utf8.RuneCountInString(c))) + c)
		}
	}
	return b.String()
}

// sortKeyIndex returns the index of k in playerCols.
func sortKeyIndex(k stats.SortKey) int {
	for i, c := range playerCols {
		if c.Key == k {
			return i
		}
	}
	return 0
}

// StatsLines renders a player or team table for a scope (header first).
func StatsLines(m *stats.Model, sc stats.Scope, teams bool, key stats.SortKey, desc bool) []string {
	hdr := make([]string, len(playerCols))
	for i, c := range playerCols {
		hdr[i] = c.Title
		if c.Key == key {
			if desc {
				hdr[i] = "v" + hdr[i]
			} else {
				hdr[i] = "^" + hdr[i]
			}
		}
	}
	out := []string{tableLine(hdr)}
	if teams {
		rows := m.TeamTable(sc)
		stats.SortTeams(rows, key, desc)
		for _, r := range rows {
			out = append(out, tableLine(statCells(r.Name, r.Stats)))
		}
		return out
	}
	rows := m.PlayerTable(sc)
	stats.SortPlayers(rows, key, desc)
	for _, r := range rows {
		name := r.Name
		if r.Team != "" {
			name = string(r.Team) + " " + name
		}
		out = append(out, tableLine(statCells(name, r.Stats)))
	}
	return out
}

// WeekendText is the weekend player table as plain text.
func WeekendText(m *stats.Model) string {
	lines := append([]string{"Weekend (afgelopen wedstrijden)"}, StatsLines(m, stats.Scope{Kind: stats.ScopeWeekend}, false, stats.SortKills, true)...)
	return strings.Join(lines, "\n")
}
