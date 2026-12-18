package stats

import (
	"strconv"
	"time"

	"lielolan/cs2tui/internal/logline"
)

// PlayerID identifies a player across matches: "U:<SteamID3>" for humans,
// "BOT:<name>" for bots.
type PlayerID string

// BotPrefix is the prefix of bot IDs and of their display names.
const BotPrefix = "BOT"

// TeamID is a fixed team (one per room): A or B. "" = unknown.
type TeamID string

const (
	TeamA TeamID = "A"
	TeamB TeamID = "B"
)

// Other returns the opposite team.
func (t TeamID) Other() TeamID {
	switch t {
	case TeamA:
		return TeamB
	case TeamB:
		return TeamA
	}
	return ""
}

// HumanID returns the PlayerID of a SteamID3.
func HumanID(steamID3 uint32) PlayerID {
	return PlayerID("U:" + strconv.FormatUint(uint64(steamID3), 10))
}

// MatchStatus is the state of a match.
type MatchStatus string

const (
	StatusLive      MatchStatus = "live"      // still running (last match, no Game Over yet)
	StatusCompleted MatchStatus = "completed" // ended with Game Over; counts in totals
	StatusAborted   MatchStatus = "aborted"   // interrupted by mp_restartgame / map change; does not count
	StatusManual    MatchStatus = "manual"    // manual result (LIELO_MANUAL), shown only without log data
)

// Label returns the Dutch UI label.
func (s MatchStatus) Label() string {
	switch s {
	case StatusLive:
		return "bezig"
	case StatusCompleted:
		return "afgelopen"
	case StatusAborted:
		return "afgebroken"
	case StatusManual:
		return "handmatig"
	}
	return string(s)
}

// Stats is one stat line (a player or team in some scope). See README rules.
type Stats struct {
	Kills         int // enemy kills − team kills (scoreboard style)
	EnemyKills    int
	Deaths        int
	Assists       int // assists on enemies (no flash assists)
	FlashAssists  int
	TeamKills     int
	Suicides      int
	Headshots     int // headshot kills on enemies
	Damage        int // enemy damage, capped at remaining HP
	Rounds        int // rounds played
	RoundsWon     int
	MatchesPlayed int
	MatchesWon    int
	MultiKills    [3]int // rounds with 3, 4, 5+ enemy kills
	// From round_stats (only when present; the last round of a match is never logged).
	MVP            int
	UtilityDamage  int
	EnemiesFlashed int
}

// Add adds o to s.
func (s *Stats) Add(o Stats) {
	s.Kills += o.Kills
	s.EnemyKills += o.EnemyKills
	s.Deaths += o.Deaths
	s.Assists += o.Assists
	s.FlashAssists += o.FlashAssists
	s.TeamKills += o.TeamKills
	s.Suicides += o.Suicides
	s.Headshots += o.Headshots
	s.Damage += o.Damage
	s.Rounds += o.Rounds
	s.RoundsWon += o.RoundsWon
	s.MatchesPlayed += o.MatchesPlayed
	s.MatchesWon += o.MatchesWon
	for i := range s.MultiKills {
		s.MultiKills[i] += o.MultiKills[i]
	}
	s.MVP += o.MVP
	s.UtilityDamage += o.UtilityDamage
	s.EnemiesFlashed += o.EnemiesFlashed
}

// ADR = damage / rounds played (0 without rounds).
func (s Stats) ADR() float64 {
	if s.Rounds == 0 {
		return 0
	}
	return float64(s.Damage) / float64(s.Rounds)
}

// HSPercent = headshots / enemy kills × 100; ok is false without enemy kills.
func (s Stats) HSPercent() (pct float64, ok bool) {
	if s.EnemyKills == 0 {
		return 0, false
	}
	return 100 * float64(s.Headshots) / float64(s.EnemyKills), true
}

// KD = kills / deaths (kills when deaths is 0).
func (s Stats) KD() float64 {
	if s.Deaths == 0 {
		return float64(s.Kills)
	}
	return float64(s.Kills) / float64(s.Deaths)
}

// Player is a known player (from the logs and/or spelers.ini).
type Player struct {
	ID       PlayerID
	Name     string // spelers.ini name, else the last name seen in the logs; bots: "BOT <name>"
	SteamID3 uint32 // 0 for bots
	IsBot    bool
	Fixed    TeamID // team from spelers.ini ("" = none)
}

// PlayerRound is one player's part in one round.
type PlayerRound struct {
	Side  logline.Side // side at the end of the round
	Team  TeamID       // team of that side in this round
	Won   bool
	Stats Stats // Rounds = 1, RoundsWon = 0/1, no match counters
}

// Round is one round of a match.
type Round struct {
	Number     int // CT score + T score after the round (estimated for an unfinished round)
	Start, End time.Time
	Ended      bool
	WinnerSide logline.Side
	WinnerTeam TeamID
	Notice     string // SFUI_Notice_*
	CTTeam     TeamID // team on CT side in this round
	ScoreA     int    // team scores after this round
	ScoreB     int
	Players    map[PlayerID]*PlayerRound
	scoreCT    int
	scoreT     int
}

// Match is one match (Match_Start … Game Over), or a manual result.
type Match struct {
	ID         string // map + "@" + start "2006-01-02T15:04:05"
	Map        string
	Start, End time.Time
	Status     MatchStatus
	Implicit   bool // started without Match_Start (log began mid-match)
	Rounds     []*Round
	ScoreA     int
	ScoreB     int
	Winner     TeamID // "" = draw/unknown
	Teams      map[PlayerID]TeamID
	Players    map[PlayerID]*Stats // per-match totals incl. match counters
	TeamStats  map[TeamID]*Stats
	Series     string // series ID (completed and manual matches only)
	Day        time.Time
	Manual     *Manual // set for StatusManual
	Hidden     bool    // manual result superseded by a logged match
	DupSuspect bool    // kill lines from file and live stream look doubled (see LEESMIJ)
	rsBlocks   []logline.RoundStatsJSON
	roundStart bool // a Round_Start was seen
}

// Counts reports whether the match counts in series/day/weekend totals.
func (m *Match) Counts() bool {
	return m.Status == StatusCompleted || (m.Status == StatusManual && !m.Hidden)
}

// Series is a run of consecutive matches of the same two teams (or a manual label).
type Series struct {
	ID      string
	Label   string // manual label, or "" (UI shows "Serie n")
	Day     time.Time
	Matches []string
	WinsA   int
	WinsB   int
}

// Model is the result of Build.
type Model struct {
	Matches   []*Match // chronological, incl. aborted, live and manual
	Players   map[PlayerID]*Player
	Series    []*Series
	Directory PlayerDirectory
	Options   Options
	Unparsed  int // LIELO_MANUAL lines that could not be read
	// NoStatsMode is ModeDeathmatch or ModeArmsRace when the last map was
	// loaded in such a mode (from rcon/server_cvar lines or Game Over), else "".
	NoStatsMode string
	byID        map[string]*Match
}

// Options controls the derivation.
type Options struct {
	// BotsInTotals counts bots in team totals and in the summary top lists.
	// Default false: bots are listed as "BOT <name>" but kept out of totals.
	BotsInTotals bool
	// DayStartHour is the hour at which a LAN day starts (default 6).
	DayStartHour int
	// ManualWindow: a manual result is hidden when a logged match on the same
	// map ended within this window of it (default 3 h).
	ManualWindow time.Duration
}

func (o Options) withDefaults() Options {
	if o.DayStartHour == 0 {
		o.DayStartHour = 6
	}
	if o.ManualWindow == 0 {
		o.ManualWindow = 3 * time.Hour
	}
	return o
}

// DayOf returns the LAN day of t: days run from DayStartHour to DayStartHour
// local time. The result is midnight (local) of that day.
func (o Options) DayOf(t time.Time) time.Time {
	o = o.withDefaults()
	t = t.Add(-time.Duration(o.DayStartHour) * time.Hour)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// Match returns the match with this ID, or nil.
func (m *Model) Match(id string) *Match { return m.byID[id] }

// Live returns the running match (the last one, without Game Over), or nil.
func (m *Model) Live() *Match {
	for i := len(m.Matches) - 1; i >= 0; i-- {
		x := m.Matches[i]
		if x.Status == StatusManual {
			continue
		}
		if x.Status == StatusLive {
			return x
		}
		return nil
	}
	return nil
}

// DupSuspects returns the IDs of the matches with a possible duplication.
func (m *Model) DupSuspects() []string {
	var out []string
	for _, x := range m.Matches {
		if x.DupSuspect {
			out = append(out, x.ID)
		}
	}
	return out
}

// PlayerName returns the display name of a player.
func (m *Model) PlayerName(id PlayerID) string {
	if p := m.Players[id]; p != nil {
		return p.Name
	}
	return string(id)
}

// TeamName returns the display name of a team ("Team A" unless spelers.ini says otherwise).
func (m *Model) TeamName(t TeamID) string {
	if n := m.Directory.TeamNames[t]; n != "" {
		return n
	}
	if t == "" {
		return "?"
	}
	return "Team " + string(t)
}
