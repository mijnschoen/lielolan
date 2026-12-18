package logline

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// maxJSONLines caps a JSON block; longer blocks are dropped (protects memory).
const maxJSONLines = 512

// RoundStatsAssembler collects the lines of a multi-line JSON block
// (JSON_BEGIN{ … }}JSON_END) and returns a RoundStatsJSON when a
// round_stats block is complete. Non-fragment lines in between are ignored.
// The zero value is ready to use; not safe for concurrent use.
type RoundStatsAssembler struct {
	open  bool
	lines []string
}

// Feed processes one parsed line. ok is true when a round_stats block was
// completed by this line.
func (a *RoundStatsAssembler) Feed(l Line) (rs RoundStatsJSON, ok bool) {
	f, isFrag := l.Event.(JSONFragment)
	if !isFrag {
		return rs, false
	}
	switch {
	case strings.HasPrefix(f.Text, "JSON_BEGIN"):
		a.open, a.lines = true, a.lines[:0]
	case !a.open:
	case strings.HasPrefix(f.Text, "}}JSON_END"):
		a.open = false
		return ParseRoundStats(a.lines)
	default:
		if len(a.lines) >= maxJSONLines {
			a.open, a.lines = false, a.lines[:0]
			return rs, false
		}
		a.lines = append(a.lines, f.Text)
	}
	return rs, false
}

// Pending reports whether a block is open (begin seen, end not yet).
func (a *RoundStatsAssembler) Pending() bool { return a.open }

var reJSONPair = regexp.MustCompile(`^"([^"]+)"\s*:\s*"(.*)"\s*,?\s*$`)

// ParseRoundStats parses the body lines between JSON_BEGIN{ and }}JSON_END.
// It needs "name": "round_stats" and a "fields" line; columns are matched by
// name, numbers may be ints or floats.
func ParseRoundStats(lines []string) (RoundStatsJSON, bool) {
	var rs RoundStatsJSON
	kv := map[string]string{}
	var playerRows []string
	for _, ln := range lines {
		m := reJSONPair.FindStringSubmatch(strings.TrimSpace(ln))
		if m == nil {
			continue
		}
		if strings.HasPrefix(m[1], "player_") {
			playerRows = append(playerRows, m[2])
			continue
		}
		kv[m[1]] = m[2]
	}
	if kv["name"] != "round_stats" || kv["fields"] == "" {
		return rs, false
	}
	rs.RoundNumber = int(numF(kv["round_number"]))
	rs.ScoreT = int(numF(kv["score_t"]))
	rs.ScoreCT = int(numF(kv["score_ct"]))
	rs.Map, rs.Server = kv["map"], kv["server"]
	for _, f := range strings.Split(kv["fields"], ",") {
		rs.Fields = append(rs.Fields, strings.TrimSpace(f))
	}
	for _, row := range playerRows {
		cells := strings.Split(row, ",")
		p := RoundStatsPlayer{Values: make(map[string]float64, len(rs.Fields))}
		for i, name := range rs.Fields {
			if i >= len(cells) || name == "" {
				break
			}
			p.Values[name] = numF(cells[i])
		}
		acc := p.Values["accountid"]
		if acc > 0 && acc <= 0xFFFFFFFF {
			p.AccountID = uint32(acc)
		}
		switch p.Int("team") {
		case 2:
			p.Side = SideT
		case 3:
			p.Side = SideCT
		}
		rs.Players = append(rs.Players, p)
	}
	return rs, true
}

// numF parses an int or float cell; invalid input gives 0.
func numF(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}
