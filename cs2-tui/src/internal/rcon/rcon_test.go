package rcon_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"lielolan/cs2tui/internal/rcon"
	"lielolan/cs2tui/internal/rcon/rcontest"
)

func start(t *testing.T) *rcontest.Server {
	t.Helper()
	s, err := rcontest.Start("geheim")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func fast(c *rcon.Client) *rcon.Client {
	c.FirstTimeout = 300 * time.Millisecond
	c.MoreTimeout = 50 * time.Millisecond
	c.AuthTimeout = time.Second
	return c
}

func TestAuthOK(t *testing.T) {
	s := start(t)
	c := fast(rcon.New(s.Addr(), "geheim"))
	defer c.Close()
	out, err := c.Exec(context.Background(), "status")
	if err != nil {
		t.Fatal(err)
	}
	if out != rcontest.StatusText {
		t.Fatalf("uitvoer %q", out)
	}
	if ok, bad := s.Auths(); ok != 1 || bad != 0 {
		t.Fatalf("auths %d/%d", ok, bad)
	}
	// Tweede commando over dezelfde verbinding.
	if _, err := c.Exec(context.Background(), "mp_restartgame 3"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Auths(); ok != 1 {
		t.Fatalf("opnieuw aangemeld: %d", ok)
	}
	got := s.Commands()
	if len(got) != 2 || got[1] != "mp_restartgame 3" {
		t.Fatalf("commando's %q", got)
	}
}

func TestAuthWrong(t *testing.T) {
	s := start(t)
	c := fast(rcon.New(s.Addr(), "fout"))
	_, err := c.Exec(context.Background(), "status")
	if !errors.Is(err, rcon.ErrAuth) {
		t.Fatalf("verwacht ErrAuth, kreeg %v", err)
	}
	if len(s.Commands()) != 0 {
		t.Fatal("commando verstuurd zonder auth")
	}
}

func TestMultiPacket(t *testing.T) {
	s := start(t)
	s.On("cvarlist", rcontest.Multi("deel 1, ", "deel 2, ", "deel 3"))
	c := fast(rcon.New(s.Addr(), "geheim"))
	defer c.Close()
	out, err := c.Exec(context.Background(), "cvarlist")
	if err != nil || out != "deel 1, deel 2, deel 3" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestNoReplyThenLateReplyIgnored(t *testing.T) {
	s := start(t)
	s.On("traag", rcontest.Reply{Packets: []string{"laat"}, Delay: 500 * time.Millisecond})
	c := fast(rcon.New(s.Addr(), "geheim"))
	defer c.Close()
	out, err := c.Exec(context.Background(), "traag")
	if err != nil || out != "" {
		t.Fatalf("verwacht lege uitvoer zonder fout: %q %v", out, err)
	}
	// Het late antwoord mag niet als antwoord op het volgende commando gelden.
	out, err = c.Exec(context.Background(), "echo nieuw")
	if err != nil || out != "nieuw" {
		t.Fatalf("%q %v", out, err)
	}
}

func TestReconnectAfterDrop(t *testing.T) {
	s := start(t)
	c := fast(rcon.New(s.Addr(), "geheim"))
	defer c.Close()
	if _, err := c.Exec(context.Background(), "status"); err != nil {
		t.Fatal(err)
	}
	s.DropAll()
	time.Sleep(50 * time.Millisecond)
	out, err := c.Exec(context.Background(), "echo weer")
	if err != nil || out != "weer" {
		t.Fatalf("herverbinden: %q %v", out, err)
	}
	if ok, _ := s.Auths(); ok != 2 {
		t.Fatalf("auths %d", ok)
	}
}

func TestDropDuringCommand(t *testing.T) {
	s := start(t)
	s.On("changelevel de_nuke", rcontest.Drop, rcontest.Drop)
	c := fast(rcon.New(s.Addr(), "geheim"))
	defer c.Close()
	// Zoals de .bat: een gesloten verbinding na het versturen is geen fout.
	if out, err := c.Exec(context.Background(), "changelevel de_nuke"); err != nil || out != "" {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := c.Exec(context.Background(), "status"); err != nil {
		t.Fatalf("na een drop moet de client opnieuw verbinden: %v", err)
	}
	// Het commando mag maar één keer zijn verstuurd.
	if n := len(s.CommandsExcept("status")); n != 1 {
		t.Fatalf("changelevel %d keer verstuurd", n)
	}
}

func TestNoServer(t *testing.T) {
	c := fast(rcon.New("127.0.0.1:1", "x"))
	if _, err := c.Exec(context.Background(), "status"); err == nil {
		t.Fatal("verwacht een fout")
	}
}

func TestContextCancel(t *testing.T) {
	s := start(t)
	s.On("hang", rcontest.Silent)
	c := rcon.New(s.Addr(), "geheim")
	c.FirstTimeout = 10 * time.Second
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	_, err := c.Exec(ctx, "hang")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("verwacht DeadlineExceeded, kreeg %v", err)
	}
	if time.Since(t0) > 2*time.Second {
		t.Fatal("context werd niet gerespecteerd")
	}
}

// Vangnet: een server die een ander id terugstuurt (hier 0) levert toch uitvoer.
func TestMismatchedReplyID(t *testing.T) {
	s := start(t)
	s.SetReplyID(0)
	s.On("delen", rcontest.Multi("a", "b"))
	c := fast(rcon.New(s.Addr(), "geheim"))
	defer c.Close()
	out, err := c.Exec(context.Background(), "status")
	if err != nil || out != rcontest.StatusText {
		t.Fatalf("%q %v", out, err)
	}
	if out, err = c.Exec(context.Background(), "delen"); err != nil || out != "ab" {
		t.Fatalf("%q %v", out, err)
	}
	if out, err = c.Exec(context.Background(), "echo twee"); err != nil || out != "twee" {
		t.Fatalf("%q %v", out, err)
	}
}

// Vangnet: een laat antwoord op een eerder commando komt nooit bij het
// volgende commando terecht, en daarna werkt het vangnet weer.
func TestMismatchedReplyIDLateReplyNotMixed(t *testing.T) {
	s := start(t)
	s.SetReplyID(0)
	s.On("traag", rcontest.Reply{Packets: []string{"laat"}, Delay: 500 * time.Millisecond})
	c := fast(rcon.New(s.Addr(), "geheim"))
	defer c.Close()
	if out, err := c.Exec(context.Background(), "traag"); err != nil || out != "" {
		t.Fatalf("verwacht lege uitvoer: %q %v", out, err)
	}
	out, err := c.Exec(context.Background(), "echo nieuw")
	if err != nil || strings.Contains(out, "laat") {
		t.Fatalf("laat antwoord bij volgend commando: %q %v", out, err)
	}
	if out, err = c.Exec(context.Background(), "echo derde"); err != nil || out != "derde" {
		t.Fatalf("vangnet herstelt niet: %q %v", out, err)
	}
}

// Connected blokkeert niet tijdens een Exec; Close breekt een Exec direct af.
func TestCloseDuringExec(t *testing.T) {
	s := start(t)
	s.On("stil", rcontest.Silent)
	c := fast(rcon.New(s.Addr(), "geheim"))
	c.FirstTimeout = 10 * time.Second
	if _, err := c.Exec(context.Background(), "status"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := c.Exec(context.Background(), "stil")
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	t0 := time.Now()
	if !c.Connected() {
		t.Fatal("Connected() = false tijdens Exec")
	}
	if d := time.Since(t0); d > 50*time.Millisecond {
		t.Fatalf("Connected() blokkeerde %v", d)
	}
	t0 = time.Now()
	c.Close()
	if d := time.Since(t0); d > 50*time.Millisecond {
		t.Fatalf("Close() blokkeerde %v", d)
	}
	select {
	case err := <-done:
		if !errors.Is(err, rcon.ErrClientClosed) {
			t.Fatalf("fout %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Exec kwam niet terug na Close")
	}
	if c.Connected() {
		t.Fatal("Connected() = true na Close")
	}
	// Daarna verbindt een Exec gewoon opnieuw.
	if out, err := c.Exec(context.Background(), "echo weer"); err != nil || out != "weer" {
		t.Fatalf("%q %v", out, err)
	}
}
