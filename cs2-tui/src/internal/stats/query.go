package stats

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// ScopeKind is the kind of overview.
type ScopeKind string

const (
	ScopeRound   ScopeKind = "ronde"
	ScopeMatch   ScopeKind = "wedstrijd"
	ScopeSeries  ScopeKind = "serie"
	ScopeDay     ScopeKind = "dag"
	ScopeWeekend ScopeKind = "weekend"
)

// Scope selects a part of the data. Round and match scopes show any match
// (also live or aborted); series, day and weekend only count completed matches
// and visible manual results.
type Scope struct {
	Kind     ScopeKind
	MatchID  string    // round, match
	Round    int       // round: index in Match.Rounds
	SeriesID string    // series
	Day      time.Time // day: midnight of the LAN day (Options.DayOf)
}

// PlayerRow is one player in an overview.
type PlayerRow struct {
	ID    PlayerID
	Name  string
	IsBot bool
	Team  TeamID // fixed team, else the team of most of his rounds in the scope
	Stats Stats
}

// TeamRow is one team in an overview. Stats.Rounds/RoundsWon/Matches* are team
// values; the other counters are the sum of the players (bots only with BotsInTotals).
type TeamRow struct {
	Team    TeamID
	Name    string
	Players []PlayerID
	Stats   Stats
}

// Scopes lists the available scopes of a kind, chronologically. For rounds
// use RoundScopes.
func (m *Model) Scopes(kind ScopeKind) []Scope {
	var out []Scope
	switch kind {
	case ScopeMatch:
		for _, x := range m.Matches {
			if x.Status != StatusManual || !x.Hidden {
				out = append(out, Scope{Kind: ScopeMatch, MatchID: x.ID})
			}
		}
	case ScopeSeries:
		for _, s := range m.Series {
			out = append(out, Scope{Kind: ScopeSeries, SeriesID: s.ID})
		}
	case ScopeDay:
		for _, d := range m.Days() {
			out = append(out, Scope{Kind: ScopeDay, Day: d})
		}
	case ScopeWeekend:
		out = append(out, Scope{Kind: ScopeWeekend})
	}
	return out
}

// RoundScopes lists the rounds of a match.
func (m *Model) RoundScopes(matchID string) []Scope {
	x := m.Match(matchID)
	if x == nil {
		return nil
	}
	out := make([]Scope, len(x.Rounds))
	for i := range x.Rounds {
		out[i] = Scope{Kind: ScopeRound, MatchID: matchID, Round: i}
	}
	return out
}

// Days returns the LAN days with counting matches.
func (m *Model) Days() []time.Time {
	var out []time.Time
	for _, x := range m.Matches {
		if x.Counts() && (len(out) == 0 || !out[len(out)-1].Equal(x.Day)) {
			out = append(out, x.Day)
		}
	}
	return out
}

// SeriesByID returns a series or nil.
func (m *Model) SeriesByID(id string) *Series {
	for _, s := range m.Series {
		if s.ID == id {
			return s
		}
	}
	return nil
}

var dayNames = [...]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}

// DayLabel: "zaterdag 19-12".
func DayLabel(d time.Time) string {
	return fmt.Sprintf("%s %s", dayNames[d.Weekday()], d.Format("02-01"))
}

// Label returns a Dutch description of the scope.
func (m *Model) Label(s Scope) string {
	switch s.Kind {
	case ScopeRound:
		if x := m.Match(s.MatchID); x != nil && s.Round >= 0 && s.Round < len(x.Rounds) {
			return fmt.Sprintf("Ronde %d – %s", x.Rounds[s.Round].Number, m.MatchLabel(x))
		}
	case ScopeMatch:
		if x := m.Match(s.MatchID); x != nil {
			return m.MatchLabel(x)
		}
	case ScopeSeries:
		if se := m.SeriesByID(s.SeriesID); se != nil {
			name := se.Label
			if name == "" {
				name = "Serie " + strings.TrimPrefix(se.ID, "serie-")
			}
			return fmt.Sprintf("%s (%s, %d–%d)", name, DayLabel(se.Day), se.WinsA, se.WinsB)
		}
	case ScopeDay:
		return DayLabel(s.Day) + " (06:00–06:00)"
	case ScopeWeekend:
		return "Hele weekend"
	}
	return string(s.Kind)
}

// MatchLabel: "de_inferno 20:02 · Team A 3–1 Team B (afgelopen)".
func (m *Model) MatchLabel(x *Match) string {
	return fmt.Sprintf("%s %s · %s %d–%d %s (%s)", x.Map, x.Start.Format("15:04"),
		m.TeamName(TeamA), x.ScoreA, x.ScoreB, m.TeamName(TeamB), x.Status.Label())
}

// MatchesIn returns the matches of a scope (round: the match of that round).
func (m *Model) MatchesIn(s Scope) []*Match {
	var out []*Match
	switch s.Kind {
	case ScopeRound, ScopeMatch:
		if x := m.Match(s.MatchID); x != nil {
			out = append(out, x)
		}
	default:
		for _, x := range m.Matches {
			if !x.Counts() {
				continue
			}
			if (s.Kind == ScopeSeries && x.Series == s.SeriesID) ||
				(s.Kind == ScopeDay && x.Day.Equal(s.Day)) || s.Kind == ScopeWeekend {
				out = append(out, x)
			}
		}
	}
	return out
}

// PlayerTable returns one row per player in the scope, sorted by kills
// (then ADR, name). Bots are included as "BOT <name>" rows (IsBot).
func (m *Model) PlayerTable(s Scope) []PlayerRow {
	rows := map[PlayerID]*PlayerRow{}
	teamCount := map[PlayerID]map[TeamID]int{}
	get := func(id PlayerID) *PlayerRow {
		r := rows[id]
		if r == nil {
			r = &PlayerRow{ID: id, Name: m.PlayerName(id), IsBot: isBotID(id)}
			rows[id] = r
			teamCount[id] = map[TeamID]int{}
		}
		return r
	}
	if s.Kind == ScopeRound {
		if r := m.round(s); r != nil {
			for id, pr := range r.Players {
				row := get(id)
				row.Stats.Add(pr.Stats)
				row.Team = pr.Team
			}
		}
	} else {
		for _, x := range m.MatchesIn(s) {
			for id, st := range x.Players {
				row := get(id)
				row.Stats.Add(*st)
				teamCount[id][x.Teams[id]] += max(st.Rounds, 1)
			}
		}
		for id, row := range rows {
			if p := m.Players[id]; p != nil && p.Fixed != "" {
				row.Team = p.Fixed
				continue
			}
			best := 0
			for _, t := range []TeamID{TeamA, TeamB} {
				if teamCount[id][t] > best {
					best, row.Team = teamCount[id][t], t
				}
			}
		}
	}
	out := make([]PlayerRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	SortPlayers(out, SortKills, true)
	return out
}

// TeamTable returns team A and team B for the scope.
func (m *Model) TeamTable(s Scope) []TeamRow {
	ta := &TeamRow{Team: TeamA, Name: m.TeamName(TeamA)}
	tb := &TeamRow{Team: TeamB, Name: m.TeamName(TeamB)}
	row := map[TeamID]*TeamRow{TeamA: ta, TeamB: tb}
	members := map[TeamID]map[PlayerID]bool{TeamA: {}, TeamB: {}}
	inTotals := func(id PlayerID) bool { return m.Options.BotsInTotals || !isBotID(id) }
	if s.Kind == ScopeRound {
		if r := m.round(s); r != nil {
			for id, pr := range r.Players {
				if pr.Team == "" || !inTotals(id) {
					continue
				}
				st := pr.Stats
				st.Rounds, st.RoundsWon = 0, 0
				row[pr.Team].Stats.Add(st)
				members[pr.Team][id] = true
			}
			if r.Ended {
				ta.Stats.Rounds, tb.Stats.Rounds = 1, 1
				if w := row[r.WinnerTeam]; w != nil {
					w.Stats.RoundsWon = 1
				}
			}
		}
	} else {
		for _, x := range m.MatchesIn(s) {
			for t, st := range x.TeamStats {
				if row[t] != nil {
					row[t].Stats.Add(*st)
				}
			}
			for id, t := range x.Teams {
				if members[t] != nil && inTotals(id) {
					members[t][id] = true
				}
			}
		}
	}
	for t, set := range members {
		for id := range set {
			row[t].Players = append(row[t].Players, id)
		}
		sort.Slice(row[t].Players, func(i, j int) bool {
			return strings.ToLower(m.PlayerName(row[t].Players[i])) < strings.ToLower(m.PlayerName(row[t].Players[j]))
		})
	}
	return []TeamRow{*ta, *tb}
}

func (m *Model) round(s Scope) *Round {
	x := m.Match(s.MatchID)
	if x == nil || s.Round < 0 || s.Round >= len(x.Rounds) {
		return nil
	}
	return x.Rounds[s.Round]
}

// LiveView is the scoreboard of the running match.
type LiveView struct {
	Match   *Match
	Round   *Round // current (possibly unfinished) round, or nil
	ScoreA  int
	ScoreB  int
	CTTeam  TeamID // team on CT side in the current round
	Players []PlayerRow
	Teams   []TeamRow
}

// Live returns the scoreboard of the running match; ok is false when no match is running.
func (m *Model) LiveView() (LiveView, bool) {
	x := m.Live()
	if x == nil {
		return LiveView{}, false
	}
	v := LiveView{Match: x, ScoreA: x.ScoreA, ScoreB: x.ScoreB, CTTeam: TeamA}
	if n := len(x.Rounds); n > 0 {
		v.Round = x.Rounds[n-1]
		v.CTTeam = v.Round.CTTeam
	}
	sc := Scope{Kind: ScopeMatch, MatchID: x.ID}
	v.Players = m.PlayerTable(sc)
	v.Teams = m.TeamTable(sc)
	return v, true
}

// SortKey selects a sort column.
type SortKey string

const (
	SortName          SortKey = "naam"
	SortKills         SortKey = "k"
	SortDeaths        SortKey = "d"
	SortAssists       SortKey = "a"
	SortKD            SortKey = "kd"
	SortADR           SortKey = "adr"
	SortHS            SortKey = "hs"
	SortDamage        SortKey = "schade"
	SortRounds        SortKey = "rondes"
	SortRoundsWon     SortKey = "rondes-gewonnen"
	SortMatchesWon    SortKey = "wedstrijden-gewonnen"
	SortMVP           SortKey = "mvp"
	SortUtility       SortKey = "utility"
	SortTeamKills     SortKey = "tk"
	SortEnemiesFlashd SortKey = "geflitst"
)

// SortKeys lists the sort columns with Dutch labels, in UI order.
var SortKeys = []struct {
	Key   SortKey
	Label string
}{
	{SortName, "Naam"}, {SortKills, "K"}, {SortDeaths, "D"}, {SortAssists, "A"}, {SortKD, "K/D"},
	{SortADR, "ADR"}, {SortHS, "HS%"}, {SortDamage, "Schade"}, {SortRounds, "Rondes"},
	{SortRoundsWon, "Rondes gewonnen"}, {SortMatchesWon, "Wedstrijden gewonnen"}, {SortMVP, "MVP"},
	{SortUtility, "Utility-schade"}, {SortEnemiesFlashd, "Geflitst"}, {SortTeamKills, "Teamkills"},
}

// Value returns the numeric value of a sort column (0 for SortName).
func (s Stats) Value(k SortKey) float64 {
	switch k {
	case SortKills:
		return float64(s.Kills)
	case SortDeaths:
		return float64(s.Deaths)
	case SortAssists:
		return float64(s.Assists)
	case SortKD:
		return s.KD()
	case SortADR:
		return s.ADR()
	case SortHS:
		p, _ := s.HSPercent()
		return p
	case SortDamage:
		return float64(s.Damage)
	case SortRounds:
		return float64(s.Rounds)
	case SortRoundsWon:
		return float64(s.RoundsWon)
	case SortMatchesWon:
		return float64(s.MatchesWon)
	case SortMVP:
		return float64(s.MVP)
	case SortUtility:
		return float64(s.UtilityDamage)
	case SortEnemiesFlashd:
		return float64(s.EnemiesFlashed)
	case SortTeamKills:
		return float64(s.TeamKills)
	}
	return 0
}

// SortPlayers sorts rows by key (stable; ties: ADR desc, then name).
func SortPlayers(rows []PlayerRow, k SortKey, desc bool) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if k == SortName {
			if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
				return (c < 0) != desc
			}
			return a.ID < b.ID
		}
		if va, vb := a.Stats.Value(k), b.Stats.Value(k); va != vb {
			return (va < vb) != desc
		}
		if va, vb := a.Stats.ADR(), b.Stats.ADR(); va != vb {
			return va > vb
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c < 0
		}
		return a.ID < b.ID
	})
}

// SortTeams sorts team rows by key.
func SortTeams(rows []TeamRow, k SortKey, desc bool) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if k != SortName {
			if va, vb := a.Stats.Value(k), b.Stats.Value(k); va != vb {
				return (va < vb) != desc
			}
		}
		return (a.Team < b.Team) != (desc && k == SortName)
	})
}
