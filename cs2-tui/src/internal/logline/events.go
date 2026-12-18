package logline

// Side is the team side of a player as written in the log.
type Side string

const (
	SideNone       Side = ""
	SideCT         Side = "CT"
	SideT          Side = "T"
	SideSpectator  Side = "Spectator"
	SideUnassigned Side = "Unassigned"
)

// ParseSide maps the log spelling (CT, TERRORIST, T, Spectator, Unassigned)
// to a Side. Unrecognised values become SideNone.
func ParseSide(s string) Side {
	switch s {
	case "CT":
		return SideCT
	case "TERRORIST", "T":
		return SideT
	case "Spectator", "SPECTATOR":
		return SideSpectator
	case "Unassigned", "UNASSIGNED":
		return SideUnassigned
	}
	return SideNone
}

// Opponent returns the other playing side (CT <-> T), else SideNone.
func (s Side) Opponent() Side {
	switch s {
	case SideCT:
		return SideT
	case SideT:
		return SideCT
	}
	return SideNone
}

// PlayerRef identifies a player as written in a log line:
// "Name<userid><[U:1:N]><TEAM>". SteamID3 is N (0 for bots and Console).
type PlayerRef struct {
	Name     string
	UserID   int
	SteamID3 uint32
	IsBot    bool
	Side     Side
}

// IsConsole reports whether this is the server console ("Console<0>").
func (p PlayerRef) IsConsole() bool { return p.Name == "Console" && p.SteamID3 == 0 && !p.IsBot }

// Same reports whether two refs denote the same player (Steam-ID, or for
// bots/console the name).
func (p PlayerRef) Same(o PlayerRef) bool {
	if p.SteamID3 != 0 || o.SteamID3 != 0 {
		return p.SteamID3 == o.SteamID3
	}
	return p.IsBot == o.IsBot && p.Name == o.Name
}

// Event is one parsed log event. The concrete types are listed below.
type Event interface{ Kind() string }

// Kill: "A" [pos] killed "V" [pos] with "weapon" (flags).
type Kill struct {
	Attacker, Victim PlayerRef
	Weapon           string
	Headshot         bool
	Flags            []string // e.g. headshot, penetrated, noscope, attackerinair
}

// TeamKill reports whether attacker and victim were on the same side.
func (k Kill) TeamKill() bool {
	return k.Attacker.Side != SideNone && k.Attacker.Side == k.Victim.Side && !k.Attacker.Same(k.Victim)
}

// Attack: damage event (mp_logdetail >= 1). Health is the victim's HP after the hit.
type Attack struct {
	Attacker, Victim PlayerRef
	Weapon           string
	Damage           int
	DamageArmor      int
	Health           int
	Armor            int
	Hitgroup         string
}

// Assist: "A" assisted killing "V".
type Assist struct{ Assister, Victim PlayerRef }

// FlashAssist: "A" flash-assisted killing "V" (format not verified).
type FlashAssist struct{ Assister, Victim PlayerRef }

// Suicide: "P" [pos] committed suicide with "weapon".
type Suicide struct {
	Player PlayerRef
	Weapon string
}

// BombDeath: "P" [pos] was killed by the bomb.
type BombDeath struct{ Player PlayerRef }

// Blinded: "V" blinded for 1.01 by "A" from flashbang entindex 568.
type Blinded struct {
	Victim, Attacker PlayerRef
	Duration         float64
	Source           string
	EntIndex         int
}

// Connect: "P" connected, address "ip:port".
type Connect struct {
	Player  PlayerRef
	Address string
}

// Enter: "P" entered the game.
type Enter struct{ Player PlayerRef }

// Disconnect: "P" disconnected (reason "...").
type Disconnect struct {
	Player PlayerRef
	Reason string
}

// SwitchTeam: "P" switched from team <A> to <B>. Player.Side is SideNone.
type SwitchTeam struct {
	Player   PlayerRef
	From, To Side
}

// Chat: "P" say "msg" / say_team "msg".
type Chat struct {
	Player  PlayerRef
	TeamMsg bool
	Message string
}

// TeamWin: Team "X" triggered "SFUI_Notice_*" (CT "a") (T "b"). Side is the winner.
type TeamWin struct {
	Side            Side
	Notice          string
	ScoreCT, ScoreT int
}

// TeamScored: Team "X" scored "8" with "5" players.
type TeamScored struct {
	Side    Side
	Score   int
	Players int
}

// MatchStatus: MatchStatus: Score: a:b on map "m" RoundsPlayed: n.
// Score1/Score2 are in log order (assumed CT:T, not verified).
type MatchStatus struct {
	Score1, Score2 int
	Map            string
	RoundsPlayed   int
}

// WorldTrigger: World triggered "Name" [on "map"] (Match_Start, Round_Start,
// Round_End, Game_Commencing, Restart_Round_(1_second), ...).
type WorldTrigger struct {
	Name string
	Map  string
}

// IsRestart reports a Restart_Round_* trigger (mp_restartgame).
func (w WorldTrigger) IsRestart() bool {
	return len(w.Name) >= len("Restart_Round") && w.Name[:len("Restart_Round")] == "Restart_Round"
}

// FreezeStart: Starting Freeze period.
type FreezeStart struct{}

// GameOver: Game Over: mode mapgroup map score a:b after n min.
// Score1/Score2 are in log order (assumed CT:T, not verified).
type GameOver struct {
	Mode, MapGroup, Map string
	Score1, Score2      int
	Minutes             int
}

// LoadingMap: Loading map "m".
type LoadingMap struct{ Map string }

// ServerCvar: server_cvar: "name" "value" (extra, e.g. mp_maxrounds).
type ServerCvar struct{ Name, Value string }

// JSONFragment is one line of a multi-line JSON block (JSON_BEGIN{ … }}JSON_END).
// Feed it to a RoundStatsAssembler.
type JSONFragment struct{ Text string }

// RoundStatsJSON is an assembled round_stats block. Values are match totals so far.
type RoundStatsJSON struct {
	RoundNumber     int
	ScoreT, ScoreCT int
	Map, Server     string
	Fields          []string
	Players         []RoundStatsPlayer
}

// RoundStatsPlayer is one "player_N" row. AccountID 0 = bot or empty slot.
type RoundStatsPlayer struct {
	AccountID uint32
	Side      Side // from team: 2 = T, 3 = CT, other = SideNone
	Values    map[string]float64
}

// Get returns a column value by name (0 if absent).
func (p RoundStatsPlayer) Get(name string) float64 { return p.Values[name] }

// Int returns a column value rounded to the nearest integer.
func (p RoundStatsPlayer) Int(name string) int {
	v := p.Values[name]
	if v < 0 {
		return int(v - 0.5)
	}
	return int(v + 0.5)
}

// Unknown is any line with a valid prefix that is not recognised.
type Unknown struct{}

func (Kill) Kind() string           { return "kill" }
func (Attack) Kind() string         { return "attack" }
func (Assist) Kind() string         { return "assist" }
func (FlashAssist) Kind() string    { return "flash_assist" }
func (Suicide) Kind() string        { return "suicide" }
func (BombDeath) Kind() string      { return "bomb_death" }
func (Blinded) Kind() string        { return "blinded" }
func (Connect) Kind() string        { return "connect" }
func (Enter) Kind() string          { return "enter" }
func (Disconnect) Kind() string     { return "disconnect" }
func (SwitchTeam) Kind() string     { return "switch_team" }
func (Chat) Kind() string           { return "chat" }
func (TeamWin) Kind() string        { return "team_win" }
func (TeamScored) Kind() string     { return "team_scored" }
func (MatchStatus) Kind() string    { return "match_status" }
func (WorldTrigger) Kind() string   { return "world_trigger" }
func (FreezeStart) Kind() string    { return "freeze_start" }
func (GameOver) Kind() string       { return "game_over" }
func (LoadingMap) Kind() string     { return "loading_map" }
func (ServerCvar) Kind() string     { return "server_cvar" }
func (JSONFragment) Kind() string   { return "json_fragment" }
func (RoundStatsJSON) Kind() string { return "round_stats" }
func (Unknown) Kind() string        { return "unknown" }
