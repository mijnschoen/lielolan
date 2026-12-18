package export

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"lielolan/cs2tui/internal/stats"
)

// DirName is the export folder inside lielolan-data.
const DirName = "export"

const bom = "\ufeff"

func newCSV(w io.Writer) (*csv.Writer, error) {
	if _, err := io.WriteString(w, bom); err != nil {
		return nil, err
	}
	c := csv.NewWriter(w)
	c.Comma = ';'
	c.UseCRLF = true
	return c, nil
}

// safeCell keeps Excel from reading a text cell as a formula: a value that
// starts with =, +, -, @, tab or CR (e.g. the name "-=Bas=-" or "=1+1") gets a
// leading apostrophe. Numbers, also negative ones with a decimal comma
// ("-3", "-1,50"), stay numbers.
func safeCell(v string) string {
	if v == "" || !strings.ContainsRune("=+-@\t\r", rune(v[0])) || isNumber(v) {
		return v
	}
	return "'" + v
}

func isNumber(v string) bool {
	v = strings.TrimPrefix(v, "-")
	digits, comma := 0, false
	for i := 0; i < len(v); i++ {
		switch c := v[i]; {
		case c >= '0' && c <= '9':
			digits++
		case c == ',' && !comma && digits > 0 && i < len(v)-1:
			comma = true
		default:
			return false
		}
	}
	return digits > 0
}

// write writes one CSV record with every cell made formula-safe.
func write(c *csv.Writer, rec []string) {
	for i := range rec {
		rec[i] = safeCell(rec[i])
	}
	c.Write(rec)
}

// Dec formats a float with a decimal comma and the given decimals ("112,25").
// Halves round away from zero (112,25 → 112,3 with one decimal).
func Dec(f float64, decimals int) string {
	p := math.Pow(10, float64(decimals))
	return strings.Replace(strconv.FormatFloat(math.Round(f*p)/p, 'f', decimals, 64), ".", ",", 1)
}

func hs(s stats.Stats) string {
	if p, ok := s.HSPercent(); ok {
		return Dec(p, 0)
	}
	return ""
}

func itoa(n int) string { return strconv.Itoa(n) }

const timeFmt = "2006-01-02 15:04"

var statHeader = []string{"K", "D", "A", "K/D", "ADR", "HS%", "Schade", "Vijandkills", "Teamkills",
	"Zelfmoorden", "Flash-assists", "Rondes", "Rondes gewonnen", "Wedstrijden", "Wedstrijden gewonnen",
	"MVP", "3k", "4k", "5k", "Utility-schade", "Geflitst"}

func statCells(s stats.Stats) []string {
	return []string{itoa(s.Kills), itoa(s.Deaths), itoa(s.Assists), Dec(s.KD(), 2), Dec(s.ADR(), 2), hs(s),
		itoa(s.Damage), itoa(s.EnemyKills), itoa(s.TeamKills), itoa(s.Suicides), itoa(s.FlashAssists),
		itoa(s.Rounds), itoa(s.RoundsWon), itoa(s.MatchesPlayed), itoa(s.MatchesWon),
		itoa(s.MVP), itoa(s.MultiKills[0]), itoa(s.MultiKills[1]), itoa(s.MultiKills[2]),
		itoa(s.UtilityDamage), itoa(s.EnemiesFlashed)}
}

// WritePlayersCSV writes one row per player (spelers_<scope>.csv).
func WritePlayersCSV(w io.Writer, m *stats.Model, rows []stats.PlayerRow) error {
	c, err := newCSV(w)
	if err != nil {
		return err
	}
	write(c, append([]string{"Speler", "Steam-ID", "Bot", "Team"}, statHeader...))
	for _, r := range rows {
		sid := ""
		if p := m.Players[r.ID]; p != nil && !p.IsBot {
			sid = fmt.Sprintf("[U:1:%d]", p.SteamID3)
		}
		bot := ""
		if r.IsBot {
			bot = "ja"
		}
		write(c, append([]string{r.Name, sid, bot, m.TeamName(r.Team)}, statCells(r.Stats)...))
	}
	c.Flush()
	return c.Error()
}

// WriteTeamsCSV writes team A and B (teams_<scope>.csv).
func WriteTeamsCSV(w io.Writer, m *stats.Model, rows []stats.TeamRow) error {
	c, err := newCSV(w)
	if err != nil {
		return err
	}
	write(c, append([]string{"Team", "Spelers"}, statHeader...))
	for _, r := range rows {
		names := make([]string, len(r.Players))
		for i, id := range r.Players {
			names[i] = m.PlayerName(id)
		}
		write(c, append([]string{r.Name, strings.Join(names, ", ")}, statCells(r.Stats)...))
	}
	c.Flush()
	return c.Error()
}

// WriteMatchesCSV writes all matches (wedstrijden.csv), incl. live, aborted and
// visible manual results (column Status).
func WriteMatchesCSV(w io.Writer, m *stats.Model) error {
	c, err := newCSV(w)
	if err != nil {
		return err
	}
	write(c, []string{"Wedstrijd-ID", "Dag", "Start", "Einde", "Map", "Status", "Telt mee", "Team A", "Score A",
		"Score B", "Team B", "Winnaar", "Rondes", "Serie", "Spelers A", "Spelers B"})
	for _, x := range m.Matches {
		if x.Status == stats.StatusManual && x.Hidden {
			continue
		}
		var pa, pb []string
		for id, t := range x.Teams {
			switch t {
			case stats.TeamA:
				pa = append(pa, m.PlayerName(id))
			case stats.TeamB:
				pb = append(pb, m.PlayerName(id))
			}
		}
		sortStrings(pa)
		sortStrings(pb)
		winner := ""
		if x.Winner != "" {
			winner = m.TeamName(x.Winner)
		}
		counts := "nee"
		if x.Counts() {
			counts = "ja"
		}
		series := ""
		if s := m.SeriesByID(x.Series); s != nil {
			series = m.Label(stats.Scope{Kind: stats.ScopeSeries, SeriesID: s.ID})
		}
		write(c, []string{x.ID, x.Day.Format("2006-01-02"), x.Start.Format(timeFmt), x.End.Format(timeFmt), x.Map,
			x.Status.Label(), counts, m.TeamName(stats.TeamA), itoa(x.ScoreA), itoa(x.ScoreB), m.TeamName(stats.TeamB),
			winner, itoa(len(x.Rounds)), series, strings.Join(pa, ", "), strings.Join(pb, ", ")})
	}
	c.Flush()
	return c.Error()
}

// WriteRoundsCSV writes every round of every logged match (rondes.csv).
func WriteRoundsCSV(w io.Writer, m *stats.Model) error {
	c, err := newCSV(w)
	if err != nil {
		return err
	}
	write(c, []string{"Wedstrijd-ID", "Map", "Status", "Ronde", "Start", "CT-team", "Winnaar", "Winnende kant",
		"Reden", "Score A", "Score B", "MVP", "Kills A", "Kills B", "Schade A", "Schade B"})
	for _, x := range m.Matches {
		for _, r := range x.Rounds {
			var mvp []string
			k := map[stats.TeamID]int{}
			d := map[stats.TeamID]int{}
			for id, pr := range r.Players {
				if pr.Stats.MVP > 0 {
					mvp = append(mvp, m.PlayerName(id))
				}
				k[pr.Team] += pr.Stats.Kills
				d[pr.Team] += pr.Stats.Damage
			}
			sortStrings(mvp)
			winner, side := "", ""
			if r.Ended {
				winner, side = m.TeamName(r.WinnerTeam), string(r.WinnerSide)
			}
			write(c, []string{x.ID, x.Map, x.Status.Label(), itoa(r.Number), r.Start.Format(timeFmt + ":05"),
				m.TeamName(r.CTTeam), winner, side, noticeLabel(r.Notice), itoa(r.ScoreA), itoa(r.ScoreB),
				strings.Join(mvp, ", "), itoa(k[stats.TeamA]), itoa(k[stats.TeamB]), itoa(d[stats.TeamA]), itoa(d[stats.TeamB])})
		}
	}
	c.Flush()
	return c.Error()
}

func noticeLabel(n string) string {
	switch n {
	case "SFUI_Notice_CTs_Win", "SFUI_Notice_Terrorists_Win":
		return "uitgeschakeld"
	case "SFUI_Notice_Target_Bombed":
		return "bom ontploft"
	case "SFUI_Notice_Bomb_Defused":
		return "bom onschadelijk"
	case "SFUI_Notice_Target_Saved":
		return "tijd op"
	case "":
		return ""
	}
	return strings.TrimPrefix(n, "SFUI_Notice_")
}

// ScopeFileName returns the file name part of a scope: "weekend", "dag_2026-12-19", "serie-1".
func ScopeFileName(s stats.Scope) string {
	switch s.Kind {
	case stats.ScopeDay:
		return "dag_" + s.Day.Format("2006-01-02")
	case stats.ScopeSeries:
		return s.SeriesID
	case stats.ScopeMatch:
		return "wedstrijd_" + safe(s.MatchID)
	}
	return string(s.Kind)
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '-'
	}, s)
}

// WriteAll writes into dir (created if needed): spelers_/teams_ per weekend,
// day and series, wedstrijden.csv, rondes.csv and samenvatting.txt. It returns
// the written paths.
func WriteAll(dir string, m *stats.Model) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var written []string
	write := func(name string, f func(io.Writer) error) error {
		p := filepath.Join(dir, name)
		if err := writeFile(p, f); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		written = append(written, p)
		return nil
	}
	var scopes []stats.Scope
	scopes = append(scopes, m.Scopes(stats.ScopeWeekend)...)
	scopes = append(scopes, m.Scopes(stats.ScopeDay)...)
	scopes = append(scopes, m.Scopes(stats.ScopeSeries)...)
	for _, s := range scopes {
		s := s
		if err := write("spelers_"+ScopeFileName(s)+".csv", func(w io.Writer) error {
			return WritePlayersCSV(w, m, m.PlayerTable(s))
		}); err != nil {
			return written, err
		}
		if err := write("teams_"+ScopeFileName(s)+".csv", func(w io.Writer) error {
			return WriteTeamsCSV(w, m, m.TeamTable(s))
		}); err != nil {
			return written, err
		}
	}
	steps := []struct {
		name string
		f    func(io.Writer) error
	}{
		{"wedstrijden.csv", func(w io.Writer) error { return WriteMatchesCSV(w, m) }},
		{"rondes.csv", func(w io.Writer) error { return WriteRoundsCSV(w, m) }},
		{"samenvatting.txt", func(w io.Writer) error { _, err := io.WriteString(w, Summary(m)); return err }},
	}
	for _, st := range steps {
		if err := write(st.name, st.f); err != nil {
			return written, err
		}
	}
	return written, nil
}

func writeFile(path string, f func(io.Writer) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".export-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	bw := bufio.NewWriter(tmp)
	if err := f(bw); err != nil {
		tmp.Close()
		return err
	}
	if err := bw.Flush(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path) // an open file in Excel makes this fail on Windows: the error says which file
}
