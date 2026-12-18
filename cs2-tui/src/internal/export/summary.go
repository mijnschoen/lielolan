package export

import (
	"fmt"
	"sort"
	"strings"

	"lielolan/cs2tui/internal/stats"
)

func sortStrings(s []string) { sort.Strings(s) }

type category struct {
	title  string
	key    stats.SortKey
	format func(stats.Stats) string
	ratio  bool // only players with enough rounds (see minRounds)
	ok     func(stats.Stats) bool
}

var categories = []category{
	{"🔫 Meeste kills", stats.SortKills, func(s stats.Stats) string { return itoa(s.Kills) }, false, func(s stats.Stats) bool { return s.Kills > 0 }},
	{"💥 Hoogste ADR", stats.SortADR, func(s stats.Stats) string { return Dec(s.ADR(), 1) }, true, func(s stats.Stats) bool { return s.Damage > 0 }},
	{"⚖️ Beste K/D", stats.SortKD, func(s stats.Stats) string { return Dec(s.KD(), 2) }, true, func(s stats.Stats) bool { return s.Kills > 0 }},
	{"🎯 Beste HS%", stats.SortHS, func(s stats.Stats) string { return hs(s) + "%" }, true, func(s stats.Stats) bool { return s.Headshots > 0 }},
	{"🤝 Meeste assists", stats.SortAssists, func(s stats.Stats) string { return itoa(s.Assists) }, false, func(s stats.Stats) bool { return s.Assists > 0 }},
	{"⭐ Meeste MVP's", stats.SortMVP, func(s stats.Stats) string { return itoa(s.MVP) }, false, func(s stats.Stats) bool { return s.MVP > 0 }},
	{"🏅 Meeste gewonnen wedstrijden", stats.SortMatchesWon, func(s stats.Stats) string { return itoa(s.MatchesWon) }, false, func(s stats.Stats) bool { return s.MatchesWon > 0 }},
}

var medals = []string{"🥇", "🥈", "🥉"}

// minRounds: ratio categories (ADR, K/D, HS%) only list players who played at
// least a third of the rounds of the most active player in the scope.
func minRounds(rows []stats.PlayerRow) int {
	most := 0
	for _, r := range rows {
		most = max(most, r.Stats.Rounds)
	}
	return max(1, (most+2)/3)
}

// Summary renders samenvatting.txt: a group-chat text (WhatsApp/Signal style
// *bold*) with the results and the top 3 per category, first for the whole
// weekend and then per LAN day. Bots are left out unless Options.BotsInTotals.
func Summary(m *stats.Model) string {
	var b strings.Builder
	days := m.Days()
	matches := m.MatchesIn(stats.Scope{Kind: stats.ScopeWeekend})
	if len(matches) == 0 {
		return "*🎮 LieLoLan CS2*\nNog geen afgelopen wedstrijden.\n"
	}
	fmt.Fprintf(&b, "*🎮 LieLoLan CS2 – hele weekend*\n")
	section(&b, m, stats.Scope{Kind: stats.ScopeWeekend}, false) // the day sections list the matches
	for _, d := range days {
		fmt.Fprintf(&b, "\n*📅 %s*\n", capitalize(stats.DayLabel(d)))
		section(&b, m, stats.Scope{Kind: stats.ScopeDay, Day: d}, true)
	}
	return b.String()
}

func section(b *strings.Builder, m *stats.Model, s stats.Scope, listMatches bool) {
	matches := m.MatchesIn(s)
	rounds := 0
	winsA, winsB := 0, 0
	for _, x := range matches {
		rounds += x.ScoreA + x.ScoreB
		switch x.Winner {
		case stats.TeamA:
			winsA++
		case stats.TeamB:
			winsB++
		}
	}
	fmt.Fprintf(b, "%d %s · %d rondes · %s *%d–%d* %s\n", len(matches), plural(len(matches), "wedstrijd", "wedstrijden"),
		rounds, m.TeamName(stats.TeamA), winsA, winsB, m.TeamName(stats.TeamB))
	if listMatches {
		for _, x := range matches {
			extra := ""
			if x.Status == stats.StatusManual {
				extra = " (handmatig)"
			}
			fmt.Fprintf(b, "• %s %s: %s %d–%d %s%s\n", x.Start.Format("15:04"), x.Map,
				m.TeamName(stats.TeamA), x.ScoreA, x.ScoreB, m.TeamName(stats.TeamB), extra)
		}
	}
	all := m.PlayerTable(s)
	var rows []stats.PlayerRow
	for _, r := range all {
		if !r.IsBot || m.Options.BotsInTotals {
			rows = append(rows, r)
		}
	}
	minR := minRounds(rows)
	for _, c := range categories {
		var cand []stats.PlayerRow
		for _, r := range rows {
			if c.ok(r.Stats) && (!c.ratio || r.Stats.Rounds >= minR) {
				cand = append(cand, r)
			}
		}
		if len(cand) == 0 {
			continue
		}
		stats.SortPlayers(cand, c.key, true)
		title := c.title
		if c.ratio && minR > 1 {
			title += fmt.Sprintf(" (min. %d rondes)", minR)
		}
		fmt.Fprintf(b, "\n*%s*\n", title)
		rank := 0 // equal values share a medal
		for i, r := range cand[:min(3, len(cand))] {
			if i > 0 && r.Stats.Value(c.key) != cand[i-1].Stats.Value(c.key) {
				rank = i
			}
			fmt.Fprintf(b, "%s %s – %s\n", medals[rank], r.Name, c.format(r.Stats))
		}
	}
}

func plural(n int, one, more string) string {
	if n == 1 {
		return one
	}
	return more
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
