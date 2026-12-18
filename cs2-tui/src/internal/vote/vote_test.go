package vote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"lielolan/cs2tui/internal/control"
	"lielolan/cs2tui/internal/ingest"
	"lielolan/cs2tui/internal/logline"
	"lielolan/cs2tui/internal/presets"
	"lielolan/cs2tui/internal/rcon"
	"lielolan/cs2tui/internal/rcon/rcontest"
	"lielolan/cs2tui/internal/store"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

var t0 = time.Date(2026, 12, 19, 21, 0, 0, 0, time.Local)

func chat(name string, id uint32, msg string) logline.Chat {
	return logline.Chat{Player: logline.PlayerRef{Name: name, UserID: 2, SteamID3: id}, Message: msg}
}

func maps(n ...string) []Option {
	var o []Option
	for _, m := range n {
		o = append(o, Option{Label: m, ModeKey: "1", Map: m})
	}
	return o
}

func TestParseVote(t *testing.T) {
	for msg, want := range map[string]int{"!1": 1, " !3 ": 3, "! 2": 2, "!12": 12, "1": 0, "!x": 0, "!0": 0, "!1 graag": 0, "hoi !1": 0} {
		got, ok := ParseVote(msg)
		if (want == 0 && ok) || (want != 0 && got != want) {
			t.Errorf("%q: %d %v", msg, got, ok)
		}
	}
}

func TestSessionCounting(t *testing.T) {
	s, err := NewSession(KindMap, maps("de_inferno", "de_mirage", "de_dust2"), DefaultSettings(), t0, func(int) int { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	s.LogStart = t0
	bot := logline.Chat{Player: logline.PlayerRef{Name: "Bot", IsBot: true}, Message: "!1"}
	if s.Chat(bot, t0) {
		t.Fatal("bot telt")
	}
	if s.Chat(chat("Oud", 9, "!1"), t0.Add(-2*time.Second)) {
		t.Fatal("stem van voor de start telt")
	}
	if !s.Chat(chat("Henk", 1, "!1"), t0) || !s.Chat(chat("Henk", 1, "!1"), t0) {
		t.Fatal("stem telt niet")
	}
	s.Chat(chat("Piet", 2, "!2"), t0)
	s.Chat(chat("Piet", 2, "!3"), t0) // last vote counts
	if s.Chat(chat("Klaas", 3, "!4"), t0) {
		t.Fatal("!4 bestaat niet")
	}
	if got := fmt.Sprint(s.Tally()); got != "[1 0 1]" {
		t.Fatalf("telling %s", got)
	}
	// Halfway standings.
	st := s.Step(t0.Add(15 * time.Second))
	if len(st.Say) == 0 || !strings.HasPrefix(st.Say[0], "Tussenstand, nog 15 s: !1 de_inferno: 1 | !2 de_mirage: 0 | !3 de_dust2: 1") {
		t.Fatalf("tussenstand %q", st.Say)
	}
	if st := s.Step(t0.Add(16 * time.Second)); len(st.Say) != 0 {
		t.Fatal("tussenstand twee keer")
	}
	s.Chat(chat("Klaas", 3, "!3"), t0.Add(20*time.Second))
	st = s.Step(t0.Add(30 * time.Second))
	if w, _ := s.Winner(); w != 2 || s.Phase() != PhaseAnnounced || !strings.Contains(st.Say[0], "!3 de_dust2 wint (2 stem(men))") {
		t.Fatalf("winnaar %d %v %q", w, s.Phase(), st.Say)
	}
	if s.Chat(chat("Laat", 7, "!1"), t0.Add(31*time.Second)) {
		t.Fatal("stem na de uitslag telt")
	}
	if st := s.Step(t0.Add(34 * time.Second)); st.Execute {
		t.Fatal("te vroeg uitgevoerd")
	}
	if st := s.Step(t0.Add(35 * time.Second)); !st.Execute || s.Phase() != PhaseExecuting {
		t.Fatal("niet uitgevoerd na 5 s")
	}
	s.Finish(nil)
	if s.Phase() != PhaseDone {
		t.Fatal(s.Phase())
	}
}

func TestTieBreak(t *testing.T) {
	// Tie with the current map: current stays, no switch.
	o := maps("de_inferno", "de_mirage", "de_dust2")
	o[1].Current = true
	s, _ := NewSession(KindMap, o, DefaultSettings(), t0, func(int) int { t.Fatal("geen loting verwacht"); return 0 })
	s.Chat(chat("A", 1, "!1"), t0)
	s.Chat(chat("B", 2, "!2"), t0)
	st := s.Step(t0.Add(time.Minute))
	if w, why := s.Winner(); w != 1 || why != "gelijkspel, de huidige blijft" || !strings.Contains(st.Say[len(st.Say)-1], "geen wissel") {
		t.Fatalf("%d %q %q", w, why, st.Say)
	}
	if st := s.Step(t0.Add(2 * time.Minute)); st.Execute || s.Phase() != PhaseDone {
		t.Fatal("huidige map mag niet opnieuw geladen worden")
	}
	// Tie without current: by lot among the tied (1 and 3).
	var gotN int
	s, _ = NewSession(KindMap, maps("de_inferno", "de_mirage", "de_dust2"), DefaultSettings(), t0, func(n int) int { gotN = n; return 1 })
	s.Chat(chat("A", 1, "!1"), t0)
	s.Chat(chat("B", 2, "!3"), t0)
	s.AddManual(1, 1)
	s.AddManual(1, -1)
	s.Step(t0.Add(time.Minute))
	if w, why := s.Winner(); w != 2 || gotN != 2 || why != "gelijkspel, het lot beslist" {
		t.Fatalf("%d %d %q", w, gotN, why)
	}
	// Manual votes count.
	s, _ = NewSession(KindMap, maps("de_inferno", "de_mirage"), DefaultSettings(), t0, func(int) int { return 0 })
	s.Chat(chat("A", 1, "!1"), t0)
	s.AddManual(1, 2)
	s.Step(t0.Add(time.Minute))
	if w, _ := s.Winner(); w != 1 {
		t.Fatalf("handmatig: %d", w)
	}
}

func TestOptionsAndPackages(t *testing.T) {
	o := MapOptions(presets.ModeComp24, "de_mirage", true, 4, Option{})
	if len(o) != 4 || o[0].Map != "de_mirage" || !o[0].Current || o[1].Map != "de_dust2" || o[2].Map != "de_inferno" {
		t.Fatalf("%+v", o)
	}
	o = MapOptions(presets.ModeComp24, "de_mirage", false, 9, Option{})
	if len(o) != 5 || o[2].Map != "de_cache" {
		t.Fatalf("%+v", o)
	}
	def := DefaultPackages()
	back, problems := ParsePackages(FormatPackages(def))
	if len(problems) != 0 || fmt.Sprint(back) != fmt.Sprint(def) {
		t.Fatalf("rondreis: %v\n%v\n%v", problems, back, def)
	}
	_, problems = ParsePackages("Fout | 9 | de_dust2\r\nGeen fun | 5 | cs_office\r\nRetakes | 7 | de_inferno | 3\r\nGoed | 7 | de_inferno | 5\r\n")
	if len(problems) != 3 {
		t.Fatalf("%v", problems)
	}
	p := filepath.Join(t.TempDir(), PackagesFileName)
	l, _, err := LoadPackages(p)
	if err != nil || len(l) != len(def) {
		t.Fatal(err)
	}
	if got := SayText(`Zolderé "team"; ok – ✓`); got != "Zoldere 'team', ok -" {
		t.Fatalf("SayText %q", got)
	}
}

// TestRunnerEndToEnd: chat lines are posted to the HTTP handler, the store
// watcher feeds the runner, the fake clock drives the timer, and the winner is
// switched via control against the fake RCON server.
func TestRunnerEndToEnd(t *testing.T) {
	srv, err := rcontest.Start("pw")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	cl := rcon.New(srv.Addr(), "pw")
	cl.MoreTimeout = 20 * time.Millisecond
	defer cl.Close()
	ctrl := control.New(cl)
	ctrl.SetTiming(control.Timing{MinWait: 10 * time.Millisecond, MaxWait: 3 * time.Second, Poll: 20 * time.Millisecond,
		Settle: 10 * time.Millisecond, Attempt: 2 * time.Second, Second: 10 * time.Millisecond})
	ctrl.SetLogURL("http://127.0.0.1:1/log/x")

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	in := ingest.New(st)
	hs := httptest.NewServer(in.HTTPHandler("x"))
	defer hs.Close()
	post := func(lines ...string) {
		t.Helper()
		resp, err := http.Post(hs.URL+"/log/x", "text/plain", strings.NewReader(strings.Join(lines, "\n")+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	line := func(sec int, who string, msg string) string {
		return fmt.Sprintf(`12/19/2026 - 21:00:%02d.000 - "%s" say "%s"`, sec, who, msg)
	}
	// Before the vote: must not count.
	post(line(1, "Henk<3><[U:1:1002]><CT>", "!1"), line(2, "Piet<5><[U:1:1004]><CT>", "!1"))

	clk := &fakeClock{t: t0}
	var mu sync.Mutex
	var said []string
	r := NewRunner(Deps{
		Clock: clk,
		Say: func(lines []string) {
			mu.Lock()
			said = append(said, lines...)
			mu.Unlock()
			for _, l := range lines {
				ctrl.Send(context.Background(), "say "+l)
			}
		},
		Switch: func(o Option) error {
			m, p, err := o.Resolve()
			if err != nil {
				return err
			}
			return ctrl.Mode(context.Background(), m, o.Map, p, nil)
		},
		Rand: func(int) int { return 0 },
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Watch(ctx, st, 0, r.Feed)

	opts := []Option{
		{Label: "4v4 comp Inferno", ModeKey: "1", Map: "de_inferno"},
		{Label: "Arms Race Baggage", ModeKey: "3", Map: "ar_baggage"},
		{Label: "Messen op Office", ModeKey: "5", Map: "cs_office", FunKey: "1"},
	}
	if err := r.Start(KindPackage, opts, DefaultSettings(), st.LastSeq(), time.Date(2026, 12, 19, 21, 0, 2, 0, time.Local)); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(KindPackage, opts, DefaultSettings(), 0, time.Time{}); err != ErrActive {
		t.Fatalf("tweede stemming: %v", err)
	}
	post(
		line(5, "Henk<3><[U:1:1002]><CT>", "!3"),
		line(6, "Piet<5><[U:1:1004]><CT>", "!2"),
		fmt.Sprintf(`12/19/2026 - 21:00:07.000 - "Klaas<4><[U:1:1003]><TERRORIST>" say_team "!2"`),
		line(8, "Bot Al<9><BOT><TERRORIST>", "!1"),
		line(9, "Bot Al<9><BOT><TERRORIST>", "!1"),
		line(10, "Henk<3><[U:1:1002]><CT>", "!2"), // Henk changes his mind
		line(11, "Martijn<2><[U:1:1001]><CT>", "!3"),
	)
	waitFor(t, "stemmen geteld", func() bool { return fmt.Sprint(r.Snapshot().Tally) == "[0 3 1]" })

	clk.Add(15 * time.Second)
	r.Tick()
	clk.Add(15 * time.Second)
	r.Tick()
	sn := r.Snapshot()
	if sn.Phase != PhaseAnnounced || sn.Winner != 1 {
		t.Fatalf("uitslag: %+v", sn)
	}
	clk.Add(5 * time.Second)
	r.Tick()
	waitFor(t, "wissel klaar", func() bool { return r.Snapshot().Phase == PhaseDone })

	got := srv.CommandsExcept("status")
	joined := strings.Join(got, "\n")
	for _, want := range []string{
		"say STEMMING: wat spelen we hierna? Typ !1 t/m !3 in de chat. Je hebt 30 s, je laatste stem telt.",
		"say !2 = Arms Race Baggage",
		"say Tussenstand, nog 15 s: !1 4v4 comp Inferno: 0 | !2 Arms Race Baggage: 3 | !3 Messen op Office: 1",
		"say Uitslag: !2 Arms Race Baggage wint (3 stem(men)). Wissel over 5 s.",
		"game_type 1; game_mode 0; changelevel ar_baggage",
		"logaddress_add_http",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("ontbreekt: %q\nin:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, `"`) && strings.Contains(joined, "say \"") {
		t.Error("say met aanhalingstekens")
	}
	// Order: the announcement before stage 1.
	ia, ib := strings.Index(joined, "say Uitslag"), strings.Index(joined, "changelevel ar_baggage")
	if ia < 0 || ib < ia {
		t.Errorf("volgorde: %d %d", ia, ib)
	}
}

func TestRunnerCancelAndDecide(t *testing.T) {
	clk := &fakeClock{t: t0}
	var said []string
	switched := make(chan Option, 1)
	r := NewRunner(Deps{Clock: clk, Say: func(l []string) { said = append(said, l...) },
		Switch: func(o Option) error { switched <- o; return nil }, Rand: func(int) int { return 0 }})
	o := maps("de_inferno", "de_mirage", "de_dust2")
	if err := r.Start(KindMap, o, DefaultSettings(), 0, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if !r.Cancel() || r.Snapshot().Phase != PhaseCancelled || said[len(said)-1] != "Stemming afgebroken door de host." {
		t.Fatalf("afbreken: %q", said)
	}
	clk.Add(time.Minute)
	r.Tick()
	if r.Snapshot().Phase != PhaseCancelled {
		t.Fatal("na afbreken toch doorgegaan")
	}
	// New vote: the host picks !3 directly (no log stream).
	if err := r.Start(KindMap, o, DefaultSettings(), 0, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if !r.Decide(2) || !strings.HasPrefix(said[len(said)-1], "De host kiest: !3 de_dust2.") {
		t.Fatalf("%q", said)
	}
	clk.Add(5 * time.Second)
	r.Tick()
	select {
	case w := <-switched:
		if w.Map != "de_dust2" {
			t.Fatal(w)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("geen wissel")
	}
	if err := r.Start(KindMap, maps("de_inferno"), DefaultSettings(), 0, time.Time{}); err == nil {
		t.Fatal("1 optie toegestaan")
	}
}

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !f() {
		if time.Now().After(deadline) {
			t.Fatalf("time-out: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRunnerSwitchFailedSays(t *testing.T) {
	clk := &fakeClock{t: t0}
	var mu sync.Mutex
	var said []string
	r := NewRunner(Deps{Clock: clk, Say: func(l []string) { mu.Lock(); said = append(said, l...); mu.Unlock() },
		Switch: func(o Option) error { return errors.New("bezet") }, Rand: func(int) int { return 0 }})
	if err := r.Start(KindMap, maps("de_inferno", "de_mirage"), DefaultSettings(), 0, time.Time{}); err != nil {
		t.Fatal(err)
	}
	r.Decide(1)
	clk.Add(5 * time.Second)
	r.Tick()
	waitFor(t, "chatmelding", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(said) > 0 && said[len(said)-1] == "Wissel mislukt, de host regelt het."
	})
	if r.Snapshot().Phase != PhaseFailed {
		t.Fatal(r.Snapshot().Phase)
	}
}
