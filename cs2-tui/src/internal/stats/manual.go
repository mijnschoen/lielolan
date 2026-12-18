package stats

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"lielolan/cs2tui/internal/store"
)

// ManualPrefix starts every synthetic line written by the tool itself.
//
// Format (one line, stored like a log line with its own time and key):
//
//	LIELO_MANUAL result map="de_dust2" a=13 b=9 n="k3x9q1"
//	    manual match result: map, score team A, score team B, and an optional
//	    entry token n (unique per entry, since stap 8). The line time is
//	    the time of the match. Shown only if no logged match on that map ended
//	    within Options.ManualWindow (default 3 h) of that time.
//	LIELO_MANUAL cancel id="de_dust2@2026-12-19T21:00:00#k3x9q1"
//	    withdraws an earlier manual result (the store is append-only). The ID
//	    is map@time, plus "#n" when the result has an entry token (lines
//	    without n, from before stap 8, keep the old ID).
//	LIELO_MANUAL series label="Finale"
//	    starts a new series with this label from this time on (until the next
//	    series line); label="" returns to automatic series.
//
// Strings are Go-quoted (strconv.Quote), numbers bare; unknown keys are ignored,
// so later versions can add keys.
const ManualPrefix = "LIELO_MANUAL"

// ManualKind is the kind of a LIELO_MANUAL line.
type ManualKind string

const (
	ManualResultKind ManualKind = "result"
	ManualCancelKind ManualKind = "cancel"
	ManualSeriesKind ManualKind = "series"
)

// Manual is one parsed LIELO_MANUAL line.
type Manual struct {
	Kind   ManualKind
	Map    string // result
	ScoreA int    // result
	ScoreB int    // result
	Entry  string // result: entry token n ("" for old lines)
	ID     string // cancel: match ID of the manual result
	Label  string // series
}

// IsManualText reports whether text is a synthetic LIELO_MANUAL line.
func IsManualText(text string) bool {
	return strings.HasPrefix(text, ManualPrefix+" ")
}

// Text renders the line text (without log prefix).
func (m Manual) Text() string {
	switch m.Kind {
	case ManualResultKind:
		s := fmt.Sprintf("%s result map=%s a=%d b=%d", ManualPrefix, strconv.Quote(m.Map), m.ScoreA, m.ScoreB)
		if m.Entry != "" {
			s += " n=" + strconv.Quote(m.Entry)
		}
		return s
	case ManualCancelKind:
		return fmt.Sprintf("%s cancel id=%s", ManualPrefix, strconv.Quote(m.ID))
	case ManualSeriesKind:
		return fmt.Sprintf("%s series label=%s", ManualPrefix, strconv.Quote(m.Label))
	}
	return ManualPrefix + " " + string(m.Kind)
}

// Validate checks the values before writing.
func (m Manual) Validate() error {
	switch m.Kind {
	case ManualResultKind:
		if strings.TrimSpace(m.Map) == "" {
			return fmt.Errorf("map ontbreekt")
		}
		if m.ScoreA < 0 || m.ScoreB < 0 || m.ScoreA > 99 || m.ScoreB > 99 {
			return fmt.Errorf("score moet tussen 0 en 99 liggen")
		}
	case ManualCancelKind:
		if m.ID == "" {
			return fmt.Errorf("wedstrijd-ID ontbreekt")
		}
	case ManualSeriesKind:
	default:
		return fmt.Errorf("onbekende soort %q", m.Kind)
	}
	return nil
}

// ResultID is the match ID of a manual result stored at time t (the ID that a
// cancel line must name).
func (m Manual) ResultID(t time.Time) string {
	id := m.Map + "@" + t.Format("2006-01-02T15:04:05")
	if m.Entry != "" {
		id += "#" + m.Entry
	}
	return id
}

// NewEntryToken returns a token for Manual.Entry that is unique per entry
// (time-based, base 36, plus a process counter).
func NewEntryToken() string {
	n := entrySeq.Add(1)
	return strconv.FormatInt(time.Now().UnixNano(), 36) + strconv.FormatUint(n, 36)
}

var entrySeq atomic.Uint64

// RawLine returns the store line for m at time t (Source manual, N 0).
// Append it with store.Append; the key makes a repeated save idempotent.
func (m Manual) RawLine(t time.Time) store.RawLine {
	return store.RawLine{Time: t.Truncate(time.Second), Text: m.Text(), Source: store.SourceManual}
}

// ParseManual parses a LIELO_MANUAL line text.
func ParseManual(text string) (Manual, error) {
	if !IsManualText(text) {
		return Manual{}, fmt.Errorf("geen %s-regel", ManualPrefix)
	}
	rest := strings.TrimSpace(text[len(ManualPrefix):])
	kind, rest, _ := strings.Cut(rest, " ")
	m := Manual{Kind: ManualKind(kind)}
	kv, err := parseKV(rest)
	if err != nil {
		return Manual{}, err
	}
	atoi := func(k string) (int, error) {
		n, err := strconv.Atoi(kv[k])
		if err != nil {
			return 0, fmt.Errorf("%s: geen getal: %q", k, kv[k])
		}
		return n, nil
	}
	switch m.Kind {
	case ManualResultKind:
		m.Map = kv["map"]
		if m.ScoreA, err = atoi("a"); err != nil {
			return Manual{}, err
		}
		if m.ScoreB, err = atoi("b"); err != nil {
			return Manual{}, err
		}
		m.Entry = kv["n"]
	case ManualCancelKind:
		m.ID = kv["id"]
	case ManualSeriesKind:
		m.Label = kv["label"]
	}
	return m, m.Validate()
}

func parseKV(s string) (map[string]string, error) {
	out := map[string]string{}
	for {
		s = strings.TrimLeft(s, " ")
		if s == "" {
			return out, nil
		}
		eq := strings.IndexByte(s, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("verwacht sleutel=waarde in %q", s)
		}
		k := s[:eq]
		s = s[eq+1:]
		if strings.HasPrefix(s, `"`) {
			q, err := strconv.QuotedPrefix(s)
			if err != nil {
				return nil, fmt.Errorf("%s: %v", k, err)
			}
			v, _ := strconv.Unquote(q)
			out[k] = v
			s = s[len(q):]
		} else {
			v, r, _ := strings.Cut(s, " ")
			out[k] = v
			s = r
		}
	}
}
