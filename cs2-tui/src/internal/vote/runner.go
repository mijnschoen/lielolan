package vote

import (
	"context"
	"errors"
	"sync"
	"time"

	"lielolan/cs2tui/internal/logline"
	"lielolan/cs2tui/internal/store"
)

// Clock gives the current time (tests use a fake clock).
type Clock interface{ Now() time.Time }

// RealClock is the wall clock.
type RealClock struct{}

// Now returns time.Now().
func (RealClock) Now() time.Time { return time.Now() }

// Deps are the side effects of a Runner.
type Deps struct {
	Clock Clock
	// Say sends chat lines in order (already made safe with SayText). It must
	// not block for long (queue them).
	Say func(lines []string)
	// Switch executes the winner (blocking; runs in its own goroutine).
	Switch func(o Option) error
	// Rand returns 0..n-1 for the tie-break.
	Rand func(n int) int
	// Logf receives Dutch progress messages (may be nil).
	Logf func(format string, args ...any)
}

// ErrActive: a vote is already running.
var ErrActive = errors.New("er loopt al een stemming")

// Runner runs at most one vote at a time. Safe for concurrent use: Feed is
// called by the store watcher, Tick by a timer, the rest by the UI.
type Runner struct {
	d        Deps
	mu       sync.Mutex
	s        *Session
	startSeq int64
	ver      uint64
}

// NewRunner creates a runner.
func NewRunner(d Deps) *Runner {
	if d.Clock == nil {
		d.Clock = RealClock{}
	}
	if d.Logf == nil {
		d.Logf = func(string, ...any) {}
	}
	return &Runner{d: d}
}

// Start opens a vote. startSeq is the store's last Seq at the start (only
// newer records count) and logStart the newest log time seen so far (chat
// lines with an older log time do not count; zero = no check).
func (r *Runner) Start(kind Kind, opts []Option, set Settings, startSeq int64, logStart time.Time) error {
	r.mu.Lock()
	if r.s != nil && r.s.Phase().Active() {
		r.mu.Unlock()
		return ErrActive
	}
	s, err := NewSession(kind, opts, set, r.d.Clock.Now(), r.d.Rand)
	if err != nil {
		r.mu.Unlock()
		return err
	}
	s.LogStart = logStart
	r.s, r.startSeq = s, startSeq
	r.ver++
	lines := s.OpenLines()
	r.mu.Unlock()
	r.d.Logf("Stemming gestart (%s, %d opties, %d s).", kind.Label(), len(opts), int(s.Settings.Duration/time.Second))
	r.say(lines)
	return nil
}

func (r *Runner) say(lines []string) {
	if len(lines) == 0 || r.d.Say == nil {
		return
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if t := SayText(l); t != "" {
			out = append(out, t)
			r.d.Logf("Chat: %s", t)
		}
	}
	r.d.Say(out)
}

// Feed processes new store records (only live HTTP lines after the start).
func (r *Runner) Feed(recs []store.Record) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.s == nil || r.s.Phase() != PhaseRunning {
		return
	}
	for _, rec := range recs {
		if rec.Seq <= r.startSeq || rec.Source != store.SourceHTTP {
			continue
		}
		c, ok := logline.ParseText(rec.Text).(logline.Chat)
		if !ok {
			continue
		}
		if r.s.Chat(c, rec.Time) {
			r.ver++
		}
	}
}

// Tick advances the vote to the clock's time (call it a few times a second).
func (r *Runner) Tick() {
	r.mu.Lock()
	if r.s == nil {
		r.mu.Unlock()
		return
	}
	s := r.s
	before := s.Phase()
	st := s.Step(r.d.Clock.Now())
	if s.Phase() != before || len(st.Say) > 0 {
		r.ver++
	}
	var win Option
	if st.Execute {
		i, _ := s.Winner()
		win = s.Options[i]
	}
	after := s.Phase()
	r.mu.Unlock()
	r.say(st.Say)
	if before == PhaseAnnounced && after == PhaseDone {
		r.d.Logf("Stemming klaar: %s blijft (geen wissel).", s.Options[mustWinner(s)].Label)
	}
	if st.Execute {
		r.d.Logf("Stemming: wissel naar %s.", win.Describe())
		go r.execute(s, win)
	}
}

func mustWinner(s *Session) int { i, _ := s.Winner(); return i }

func (r *Runner) execute(s *Session, o Option) {
	var err error
	if r.d.Switch == nil {
		err = errors.New("geen wisselfunctie")
	} else {
		err = r.d.Switch(o)
	}
	r.mu.Lock()
	s.Finish(err)
	r.ver++
	r.mu.Unlock()
	if err != nil {
		r.d.Logf("Stemming: wissel naar %s mislukt: %v", o.Label, err)
		r.say([]string{"Wissel mislukt, de host regelt het."})
	} else {
		r.d.Logf("Stemming: wissel naar %s klaar.", o.Label)
	}
}

// Cancel stops the running vote (before the switch).
func (r *Runner) Cancel() bool {
	r.mu.Lock()
	if r.s == nil {
		r.mu.Unlock()
		return false
	}
	lines := r.s.Cancel()
	if lines != nil {
		r.ver++
	}
	r.mu.Unlock()
	if lines == nil {
		return false
	}
	r.d.Logf("Stemming afgebroken.")
	r.say(lines)
	return true
}

// Decide lets the host pick option i (0-based) now.
func (r *Runner) Decide(i int) bool {
	r.mu.Lock()
	if r.s == nil {
		r.mu.Unlock()
		return false
	}
	lines := r.s.Decide(i, r.d.Clock.Now())
	if lines != nil {
		r.ver++
	}
	r.mu.Unlock()
	r.say(lines)
	return lines != nil
}

// AddManual adds votes for option i (0-based) entered by the host.
func (r *Runner) AddManual(i, delta int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.s != nil {
		r.s.AddManual(i, delta)
		r.ver++
	}
}

// Snapshot is a copy of the vote state for the UI.
type Snapshot struct {
	Active   bool // a session exists (also finished ones)
	Kind     Kind
	Phase    Phase
	Options  []Option
	Tally    []int
	Voters   map[string]int
	Left     time.Duration // time left for voting
	Winner   int
	Reason   string
	SwitchIn time.Duration // time until the switch (phase announced)
	Err      error
	Version  uint64
}

// Snapshot returns the current state.
func (r *Runner) Snapshot() Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.s == nil {
		return Snapshot{Winner: -1, Version: r.ver}
	}
	s := r.s
	now := r.d.Clock.Now()
	w, why := s.Winner()
	sn := Snapshot{Active: true, Kind: s.Kind, Phase: s.Phase(), Options: append([]Option(nil), s.Options...),
		Tally: s.Tally(), Voters: s.VoterChoice(), Winner: w, Reason: why, Err: s.Err, Version: r.ver}
	if s.Phase() == PhaseRunning {
		sn.Left = max(0, s.Deadline.Sub(now))
	}
	if s.Phase() == PhaseAnnounced {
		sn.SwitchIn = max(0, s.AnnouncedAt().Add(s.Settings.ResultDelay).Sub(now))
	}
	return sn
}

// Watch calls fn with every batch of new store records (arrival order),
// starting after Seq from, until ctx ends.
func Watch(ctx context.Context, st *store.Store, from int64, fn func([]store.Record)) {
	last := from
	for {
		ch := st.Changed()
		if recs := st.Since(last); len(recs) > 0 {
			last = recs[len(recs)-1].Seq
			fn(recs)
		}
		select {
		case <-ctx.Done():
			return
		case <-ch:
		}
	}
}
