package logline

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Line is one log line with its prefix removed.
type Line struct {
	Time      time.Time // local time; includes milliseconds for the HTTP format
	HasMillis bool      // true for the HTTP format
	Text      string    // the line without prefix and without trailing CR/LF
	Event     Event
}

// ParseLine parses one raw log line in either prefix format:
//
//	file: "L MM/DD/YYYY - HH:MM:SS: <text>"
//	HTTP: "MM/DD/YYYY - HH:MM:SS.mmm - <text>"
//
// ok is false if the prefix is missing or invalid (console noise). With a
// valid prefix the line always parses; unknown text yields Unknown.
func ParseLine(raw string) (Line, bool) {
	raw = strings.TrimRight(raw, "\r\n")
	t, text, ms, ok := parsePrefix(raw)
	if !ok {
		return Line{}, false
	}
	return Line{Time: t, HasMillis: ms, Text: text, Event: ParseText(text)}, true
}

// parsePrefix splits off and decodes the timestamp prefix.
func parsePrefix(s string) (t time.Time, text string, hasMS, ok bool) {
	file := false
	if strings.HasPrefix(s, "L ") {
		file = true
		s = s[2:]
	}
	// "MM/DD/YYYY - HH:MM:SS" = 21 bytes
	if len(s) < 21 || s[2] != '/' || s[5] != '/' || s[10:13] != " - " || s[15] != ':' || s[18] != ':' {
		return
	}
	mo, ok1 := num(s[0:2])
	d, ok2 := num(s[3:5])
	y, ok3 := num(s[6:10])
	h, ok4 := num(s[13:15])
	mi, ok5 := num(s[16:18])
	se, ok6 := num(s[19:21])
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) || mo < 1 || mo > 12 || d < 1 || d > 31 || h > 23 || mi > 59 || se > 59 {
		return
	}
	rest := s[21:]
	msec := 0
	if file {
		if !strings.HasPrefix(rest, ": ") {
			return
		}
		text = rest[2:]
	} else {
		if len(rest) < 7 || rest[0] != '.' || rest[4:7] != " - " {
			return
		}
		var ok7 bool
		if msec, ok7 = num(rest[1:4]); !ok7 {
			return
		}
		text = rest[7:]
		hasMS = true
	}
	t = time.Date(y, time.Month(mo), d, h, mi, se, msec*int(time.Millisecond), time.Local)
	// time.Date silently normalises impossible dates (02/31 -> 03/03); reject them.
	if t.Day() != d || int(t.Month()) != mo || t.Year() != y {
		return time.Time{}, "", false, false
	}
	return t, text, hasMS, true
}

func num(s string) (int, bool) {
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, len(s) > 0
}

// Player block inside quotes: Name<userid>[<steam>][<TEAM>].
//
// Deliberately strict: the name and the angle blocks may not contain '"'.
// Otherwise a chat message such as
//
//	"A<1><[U:1:1]><CT>" say "x<1>" [0] killed "B<2><[U:1:2]><TERRORIST>" [0] with "ak47"
//
// could be read as a Kill/Attack/SwitchTeam with a forged attacker. Known
// residual risk: a player whose name contains '"' (not verified whether CS2
// allows that) yields Unknown for all their lines instead of real events.
const pb = `"([^"]*?<-?\d+>(?:<[^>"]*>){0,2})"`
const pos = `\[[^\]]*\]`

var (
	rePlayer      = regexp.MustCompile(`^(.*?)<(-?\d+)>(?:<([^>]*)>)?(?:<([^>]*)>)?$`)
	reSteam       = regexp.MustCompile(`^\[U:1:(\d+)\]$`)
	reKill        = regexp.MustCompile(`^` + pb + ` ` + pos + ` killed ` + pb + ` ` + pos + ` with "([^"]*)"(?: \(([^)]*)\))?$`)
	reAttack      = regexp.MustCompile(`^` + pb + ` ` + pos + ` attacked ` + pb + ` ` + pos + ` with "([^"]*)"(.*)$`)
	reKV          = regexp.MustCompile(`\((\w+) "([^"]*)"\)`)
	reAssist      = regexp.MustCompile(`^` + pb + ` (flash-)?assisted killing ` + pb + `$`)
	reSuicide     = regexp.MustCompile(`^` + pb + `(?: ` + pos + `)? committed suicide with "([^"]*)"$`)
	reBomb        = regexp.MustCompile(`^` + pb + `(?: ` + pos + `)? was killed by the bomb\.?$`)
	reBlinded     = regexp.MustCompile(`^` + pb + ` blinded for ([0-9.]+) by ` + pb + ` from (\S+) entindex (\d+)\s*$`)
	reConnect     = regexp.MustCompile(`^` + pb + ` connected, address "([^"]*)"$`)
	reEnter       = regexp.MustCompile(`^` + pb + ` entered the game$`)
	reDisconnect  = regexp.MustCompile(`^` + pb + ` disconnected(?: \(reason "(.*)"\))?$`)
	reSwitch      = regexp.MustCompile(`^` + pb + ` switched from team <([^>]*)> to <([^>]*)>$`)
	reChat        = regexp.MustCompile(`^` + pb + ` (say|say_team) "(.*)"$`)
	reTeamWin     = regexp.MustCompile(`^Team "([^"]*)" triggered "([^"]*)" \(CT "(\d+)"\) \(T "(\d+)"\)$`)
	reTeamScored  = regexp.MustCompile(`^Team "([^"]*)" scored "(\d+)" with "(\d+)" players$`)
	reMatchStatus = regexp.MustCompile(`^MatchStatus: Score: (\d+):(\d+) on map "([^"]*)" RoundsPlayed: (-?\d+)$`)
	reWorld       = regexp.MustCompile(`^World triggered "([^"]*)"(?: on "([^"]*)")?$`)
	reGameOver    = regexp.MustCompile(`^Game Over: (\S+) (\S+) (\S+) score (\d+):(\d+) after (\d+) min$`)
	reLoadingMap  = regexp.MustCompile(`^Loading map "([^"]*)"$`)
	reCvar        = regexp.MustCompile(`^server_cvar: "([^"]*)" "([^"]*)"$`)
	reJSONKey     = regexp.MustCompile(`^"[A-Za-z0-9_]+"\s*:`)
)

// parsePlayer decodes the text between the quotes of a player block.
func parsePlayer(s string) PlayerRef {
	m := rePlayer.FindStringSubmatch(s)
	if m == nil {
		return PlayerRef{Name: s}
	}
	p := PlayerRef{Name: m[1], UserID: atoi(m[2])}
	steam := m[3]
	switch {
	case steam == "BOT":
		p.IsBot = true
	default:
		if sm := reSteam.FindStringSubmatch(steam); sm != nil {
			n, err := strconv.ParseUint(sm[1], 10, 32)
			if err == nil {
				p.SteamID3 = uint32(n)
			}
		}
	}
	p.Side = ParseSide(m[4])
	return p
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

// ParseText classifies the text of a line (without prefix).
func ParseText(s string) Event {
	if s == "" {
		return Unknown{}
	}
	switch s[0] {
	case '"':
		if reJSONKey.MatchString(s) {
			return JSONFragment{Text: s}
		}
		return parsePlayerLine(s)
	case '}', '{':
		return JSONFragment{Text: s}
	}
	switch {
	case strings.HasPrefix(s, "JSON_BEGIN"):
		return JSONFragment{Text: s}
	case strings.HasPrefix(s, "World triggered "):
		if m := reWorld.FindStringSubmatch(s); m != nil {
			return WorldTrigger{Name: m[1], Map: m[2]}
		}
	case strings.HasPrefix(s, "Team "):
		if m := reTeamWin.FindStringSubmatch(s); m != nil {
			return TeamWin{Side: ParseSide(m[1]), Notice: m[2], ScoreCT: atoi(m[3]), ScoreT: atoi(m[4])}
		}
		if m := reTeamScored.FindStringSubmatch(s); m != nil {
			return TeamScored{Side: ParseSide(m[1]), Score: atoi(m[2]), Players: atoi(m[3])}
		}
	case s == "Starting Freeze period":
		return FreezeStart{}
	case strings.HasPrefix(s, "MatchStatus: "):
		if m := reMatchStatus.FindStringSubmatch(s); m != nil {
			return MatchStatus{Score1: atoi(m[1]), Score2: atoi(m[2]), Map: m[3], RoundsPlayed: atoi(m[4])}
		}
	case strings.HasPrefix(s, "Game Over: "):
		if m := reGameOver.FindStringSubmatch(s); m != nil {
			return GameOver{Mode: m[1], MapGroup: m[2], Map: m[3], Score1: atoi(m[4]), Score2: atoi(m[5]), Minutes: atoi(m[6])}
		}
	case strings.HasPrefix(s, "Loading map "):
		if m := reLoadingMap.FindStringSubmatch(s); m != nil {
			return LoadingMap{Map: m[1]}
		}
	case strings.HasPrefix(s, "server_cvar: "):
		if m := reCvar.FindStringSubmatch(s); m != nil {
			return ServerCvar{Name: m[1], Value: m[2]}
		}
	}
	return Unknown{}
}

// parsePlayerLine handles lines that start with a player block.
func parsePlayerLine(s string) Event {
	// Chat first: with the strict player block a chat line can only match
	// reChat, whatever the (player-controlled) message contains.
	if strings.Contains(s, " say") {
		if m := reChat.FindStringSubmatch(s); m != nil {
			return Chat{Player: parsePlayer(m[1]), TeamMsg: m[2] == "say_team", Message: m[3]}
		}
	}
	if strings.Contains(s, "] attacked \"") {
		if m := reAttack.FindStringSubmatch(s); m != nil {
			a := Attack{Attacker: parsePlayer(m[1]), Victim: parsePlayer(m[2]), Weapon: m[3]}
			for _, kv := range reKV.FindAllStringSubmatch(m[4], -1) {
				switch kv[1] {
				case "damage":
					a.Damage = atoi(kv[2])
				case "damage_armor":
					a.DamageArmor = atoi(kv[2])
				case "health":
					a.Health = atoi(kv[2])
				case "armor":
					a.Armor = atoi(kv[2])
				case "hitgroup":
					a.Hitgroup = kv[2]
				}
			}
			return a
		}
	}
	if strings.Contains(s, "] killed \"") {
		if m := reKill.FindStringSubmatch(s); m != nil {
			k := Kill{Attacker: parsePlayer(m[1]), Victim: parsePlayer(m[2]), Weapon: m[3]}
			if m[4] != "" {
				k.Flags = strings.Fields(m[4])
				for _, f := range k.Flags {
					if f == "headshot" {
						k.Headshot = true
					}
				}
			}
			return k
		}
	}
	if strings.Contains(s, "assisted killing \"") {
		if m := reAssist.FindStringSubmatch(s); m != nil {
			if m[2] != "" {
				return FlashAssist{Assister: parsePlayer(m[1]), Victim: parsePlayer(m[3])}
			}
			return Assist{Assister: parsePlayer(m[1]), Victim: parsePlayer(m[3])}
		}
	}
	if strings.Contains(s, " committed suicide with ") {
		if m := reSuicide.FindStringSubmatch(s); m != nil {
			return Suicide{Player: parsePlayer(m[1]), Weapon: m[2]}
		}
	}
	if strings.Contains(s, " was killed by the bomb") {
		if m := reBomb.FindStringSubmatch(s); m != nil {
			return BombDeath{Player: parsePlayer(m[1])}
		}
	}
	if strings.Contains(s, " blinded for ") {
		if m := reBlinded.FindStringSubmatch(s); m != nil {
			d, _ := strconv.ParseFloat(m[2], 64)
			return Blinded{Victim: parsePlayer(m[1]), Duration: d, Attacker: parsePlayer(m[3]), Source: m[4], EntIndex: atoi(m[5])}
		}
	}
	// Short fixed-form lines; chat is already handled above.
	if m := reSwitch.FindStringSubmatch(s); m != nil {
		return SwitchTeam{Player: parsePlayer(m[1]), From: ParseSide(m[2]), To: ParseSide(m[3])}
	}
	if m := reConnect.FindStringSubmatch(s); m != nil {
		return Connect{Player: parsePlayer(m[1]), Address: m[2]}
	}
	if m := reEnter.FindStringSubmatch(s); m != nil {
		return Enter{Player: parsePlayer(m[1])}
	}
	if m := reDisconnect.FindStringSubmatch(s); m != nil {
		return Disconnect{Player: parsePlayer(m[1]), Reason: m[2]}
	}
	return Unknown{}
}
