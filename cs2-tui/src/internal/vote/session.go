package vote

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"lielolan/cs2tui/internal/logline"
)

// Phase is the state of a vote.
type Phase int

const (
	PhaseRunning   Phase = iota // collecting votes
	PhaseAnnounced              // result announced; switch after ResultDelay
	PhaseExecuting              // switching to the winner
	PhaseDone                   // finished (switched, or the current map stays)
	PhaseFailed                 // the switch failed
	PhaseCancelled              // cancelled by the host
)

// Label is the Dutch name of the phase.
func (p Phase) Label() string {
	switch p {
	case PhaseRunning:
		return "stemmen loopt"
	case PhaseAnnounced:
		return "uitslag bekend, wissel volgt"
	case PhaseExecuting:
		return "wisselen ..."
	case PhaseDone:
		return "klaar"
	case PhaseFailed:
		return "wissel mislukt"
	case PhaseCancelled:
		return "afgebroken"
	}
	return "?"
}

// Active reports whether the vote is still running (not finished).
func (p Phase) Active() bool { return p == PhaseRunning || p == PhaseAnnounced || p == PhaseExecuting }

// Settings of a vote.
type Settings struct {
	Duration    time.Duration // voting time (default 30 s)
	ResultDelay time.Duration // time between the result and the switch (default 5 s)
}

// DefaultSettings: 30 s voting, 5 s until the switch.
func DefaultSettings() Settings {
	return Settings{Duration: 30 * time.Second, ResultDelay: 5 * time.Second}
}

// Step is what the caller has to do after Step/Decide: send chat lines and/or
// start the switch to the winner.
type Step struct {
	Say     []string
	Execute bool
}

// Session is one vote. It is not safe for concurrent use (see Runner).
type Session struct {
	Kind     Kind
	Options  []Option
	Settings Settings
	Started  time.Time // tool time
	Deadline time.Time
	// LogStart: chat lines with an earlier log time do not count (zero = no check).
	LogStart time.Time

	phase       Phase
	halfDone    bool
	votes       map[uint32]int // Steam-ID3 → option index (0-based)
	names       map[uint32]string
	manual      []int
	winner      int
	reason      string
	announcedAt time.Time
	rnd         func(n int) int
	Err         error
}

// NewSession starts a vote at now. rnd(n) must return 0..n-1 (tie-break).
func NewSession(kind Kind, opts []Option, set Settings, now time.Time, rnd func(n int) int) (*Session, error) {
	if len(opts) < MinOptions || len(opts) > MaxOptions {
		return nil, fmt.Errorf("kies %d tot %d opties (nu %d)", MinOptions, MaxOptions, len(opts))
	}
	for i, o := range opts {
		if err := o.Validate(); err != nil {
			return nil, fmt.Errorf("optie %d (%s): %w", i+1, o.Label, err)
		}
	}
	if set.Duration <= 0 {
		set.Duration = DefaultSettings().Duration
	}
	if set.ResultDelay < 0 {
		set.ResultDelay = 0
	}
	if rnd == nil {
		return nil, errors.New("geen loting")
	}
	return &Session{
		Kind: kind, Options: append([]Option(nil), opts...), Settings: set,
		Started: now, Deadline: now.Add(set.Duration),
		votes: map[uint32]int{}, names: map[uint32]string{}, manual: make([]int, len(opts)),
		winner: -1, rnd: rnd,
	}, nil
}

// Phase returns the state.
func (s *Session) Phase() Phase { return s.phase }

// Winner returns the winning option index (-1 = not decided) and why.
func (s *Session) Winner() (int, string) { return s.winner, s.reason }

// AnnouncedAt is when the result was announced.
func (s *Session) AnnouncedAt() time.Time { return s.announcedAt }

// Voters returns the number of distinct chat voters.
func (s *Session) Voters() int { return len(s.votes) }

// VoterChoice returns the chosen option index per chat voter name.
func (s *Session) VoterChoice() map[string]int {
	out := map[string]int{}
	for id, i := range s.votes {
		n := s.names[id]
		if n == "" {
			n = fmt.Sprintf("[U:1:%d]", id)
		}
		out[n] = i
	}
	return out
}

// Tally returns the votes per option (chat + manual).
func (s *Session) Tally() []int {
	t := append([]int(nil), s.manual...)
	for _, i := range s.votes {
		t[i]++
	}
	return t
}

var voteRe = regexp.MustCompile(`^!\s*([0-9]{1,2})\s*$`)

// ParseVote returns the option number (1-based) in a chat message like "!2".
func ParseVote(msg string) (int, bool) {
	m := voteRe.FindStringSubmatch(strings.TrimSpace(msg))
	if m == nil {
		return 0, false
	}
	n := 0
	for _, c := range m[1] {
		n = n*10 + int(c-'0')
	}
	return n, n > 0
}

// Chat counts a chat line (say or say_team) with log time at. It returns
// whether the vote was counted. Bots, the console, lines before LogStart and
// numbers outside 1..N do not count; a later vote replaces an earlier one.
func (s *Session) Chat(c logline.Chat, at time.Time) bool {
	if s.phase != PhaseRunning {
		return false
	}
	if c.Player.IsBot || c.Player.SteamID3 == 0 || c.Player.IsConsole() {
		return false
	}
	if !s.LogStart.IsZero() && at.Before(s.LogStart.Truncate(time.Second)) {
		return false
	}
	n, ok := ParseVote(c.Message)
	if !ok || n > len(s.Options) {
		return false
	}
	s.votes[c.Player.SteamID3] = n - 1
	s.names[c.Player.SteamID3] = c.Player.Name
	return true
}

// AddManual adds (or with a negative delta removes) votes entered by the host.
func (s *Session) AddManual(i, delta int) {
	if s.phase != PhaseRunning || i < 0 || i >= len(s.manual) {
		return
	}
	s.manual[i] = max(0, s.manual[i]+delta)
}

// Step advances the vote to now: halfway standings, the result at the
// deadline, and the switch after ResultDelay.
func (s *Session) Step(now time.Time) Step {
	var st Step
	switch s.phase {
	case PhaseRunning:
		if !s.halfDone && !now.Before(s.Started.Add(s.Settings.Duration/2)) && now.Before(s.Deadline) {
			s.halfDone = true
			st.Say = s.standings(s.Deadline.Sub(now))
		}
		if !now.Before(s.Deadline) {
			st.Say = append(st.Say, s.decide(now)...)
		}
	case PhaseAnnounced:
		if !now.Before(s.announcedAt.Add(s.Settings.ResultDelay)) {
			if s.Options[s.winner].Current {
				s.phase = PhaseDone
			} else {
				s.phase = PhaseExecuting
				st.Execute = true
			}
		}
	}
	return st
}

// Decide lets the host pick the winner directly (also without a log stream).
func (s *Session) Decide(i int, now time.Time) []string {
	if s.phase != PhaseRunning || i < 0 || i >= len(s.Options) {
		return nil
	}
	s.winner, s.reason = i, "gekozen door de host"
	s.phase, s.announcedAt = PhaseAnnounced, now
	return []string{fmt.Sprintf("De host kiest: !%d %s. %s", i+1, s.Options[i].Label, s.afterText())}
}

// Cancel stops the vote (only before the switch starts).
func (s *Session) Cancel() []string {
	if s.phase != PhaseRunning && s.phase != PhaseAnnounced {
		return nil
	}
	s.phase = PhaseCancelled
	return []string{"Stemming afgebroken door de host."}
}

// Finish records the end of the switch.
func (s *Session) Finish(err error) {
	if s.phase != PhaseExecuting {
		return
	}
	s.Err = err
	if err != nil {
		s.phase = PhaseFailed
	} else {
		s.phase = PhaseDone
	}
}

func (s *Session) afterText() string {
	if s.Options[s.winner].Current {
		return "Die blijft, geen wissel."
	}
	return fmt.Sprintf("Wissel over %d s.", int(s.Settings.ResultDelay.Round(time.Second)/time.Second))
}

// decide picks the winner: most votes; on a tie the current map/package if it
// is among the tied, otherwise by lot.
func (s *Session) decide(now time.Time) []string {
	t := s.Tally()
	best := 0
	for _, v := range t {
		best = max(best, v)
	}
	var tied []int
	for i, v := range t {
		if v == best {
			tied = append(tied, i)
		}
	}
	s.winner = tied[0]
	switch {
	case len(tied) == 1:
		s.reason = fmt.Sprintf("%d stem(men)", best)
	default:
		cur := -1
		for _, i := range tied {
			if s.Options[i].Current {
				cur = i
			}
		}
		prefix := "gelijkspel"
		if best == 0 {
			prefix = "geen stemmen"
		}
		if cur >= 0 {
			s.winner, s.reason = cur, prefix+", de huidige blijft"
		} else {
			s.winner, s.reason = tied[s.rnd(len(tied))], prefix+", het lot beslist"
		}
	}
	s.phase, s.announcedAt = PhaseAnnounced, now
	o := s.Options[s.winner]
	return []string{fmt.Sprintf("Uitslag: !%d %s wint (%s). %s", s.winner+1, o.Label, s.reason, s.afterText())}
}

// OpenLines are the chat lines at the start.
func (s *Session) OpenLines() []string {
	secs := int(s.Settings.Duration.Round(time.Second) / time.Second)
	head := "MAPSTEMMING"
	if s.Kind == KindPackage {
		head = "STEMMING: wat spelen we hierna?"
	}
	lines := []string{fmt.Sprintf("%s Typ !1 t/m !%d in de chat. Je hebt %d s, je laatste stem telt.", head, len(s.Options), secs)}
	for i, o := range s.Options {
		l := fmt.Sprintf("!%d = %s", i+1, o.Label)
		if o.Current {
			l += " (huidige)"
		}
		lines = append(lines, l)
	}
	return lines
}

func (s *Session) standings(left time.Duration) []string {
	t := s.Tally()
	parts := make([]string, len(s.Options))
	for i, o := range s.Options {
		parts[i] = fmt.Sprintf("!%d %s: %d", i+1, o.Label, t[i])
	}
	head := fmt.Sprintf("Tussenstand, nog %d s:", int(left.Round(time.Second)/time.Second))
	return packLines(head, parts, 110)
}

// packLines joins parts with " | " into lines of at most width characters.
func packLines(head string, parts []string, width int) []string {
	var out []string
	cur := head
	for _, p := range parts {
		sep := " "
		if cur != head {
			sep = " | "
		}
		if len(cur)+len(sep)+len(p) > width && cur != "" {
			out = append(out, cur)
			cur, sep = "", ""
		}
		cur += sep + p
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// SayText makes chat text safe for "say": ASCII only (diacritics are
// simplified, other characters dropped), no quotes or semicolons, at most
// 120 characters.
func SayText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if x, ok := translit[r]; ok {
			b.WriteString(x)
			continue
		}
		switch {
		case r == '"':
			b.WriteByte('\'')
		case r == ';': // would split the RCON command
			b.WriteByte(',')
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteByte(' ')
		case r < 0x20 || r > 0x7e:
			// dropped
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if len(out) > 120 {
		out = out[:117] + "..."
	}
	return out
}

var translit = map[rune]string{
	'à': "a", 'á': "a", 'â': "a", 'ä': "a", 'ã': "a", 'å': "a",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i",
	'ò': "o", 'ó': "o", 'ô': "o", 'ö': "o", 'õ': "o",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ñ': "n", 'ç': "c", 'ÿ': "y",
	'À': "A", 'Á': "A", 'Ä': "A", 'È': "E", 'É': "E", 'Ë': "E", 'Ï': "I", 'Ö': "O", 'Ü': "U",
	'–': "-", '—': "-", '‘': "'", '’': "'", '“': "'", '”': "'", '…': "...", '·': "-",
}
