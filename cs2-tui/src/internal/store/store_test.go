package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func tm(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05.000", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func line(ts, text string, n int) RawLine {
	return RawLine{Time: tm(ts), HasMillis: true, Text: text, N: n, Source: SourceHTTP}
}

func mustOpen(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestKeyIgnoresMillisAndSource(t *testing.T) {
	a := Key("x", tm("2026-12-19 20:00:01.017"), "hi", 0)
	b := Key("x", tm("2026-12-19 20:00:01.999"), "hi", 0)
	if a != b {
		t.Fatal("ms must not change the key")
	}
	for _, other := range []string{
		Key("x", tm("2026-12-19 20:00:02.000"), "hi", 0),
		Key("x", tm("2026-12-19 20:00:01.000"), "hi", 1),
		Key("y", tm("2026-12-19 20:00:01.000"), "hi", 0),
		Key("x", tm("2026-12-19 20:00:01.000"), "ho", 0),
	} {
		if other == a {
			t.Fatal("key collision")
		}
	}
	s := mustOpen(t, t.TempDir())
	l1 := line("2026-12-19 20:00:01.017", "hi", 0)
	l2 := l1
	l2.Source, l2.HasMillis, l2.Time = SourceFile, false, tm("2026-12-19 20:00:01.000")
	if n, _ := s.Append([]RawLine{l1}); n != 1 {
		t.Fatal(n)
	}
	if n, _ := s.Append([]RawLine{l2}); n != 0 {
		t.Fatal("file copy of HTTP line must be a duplicate")
	}
	r := s.All()[0]
	if !r.HasMillis || r.Time.Nanosecond() != 17e6 || r.Source != SourceHTTP {
		t.Fatalf("original time/source not kept: %+v", r)
	}
}

func TestAppendDedupAndPersist(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir)
	v0 := s.Version()
	ch := s.Changed()
	batch := []RawLine{
		line("2026-12-19 20:00:01.000", "a", 0),
		line("2026-12-19 20:00:01.000", "a", 1), // second identical line in the same second
		line("2026-12-19 20:00:01.000", "a", 0), // duplicate inside the batch
		line("2026-12-19 20:00:00.500", "b", 0),
	}
	n, err := s.Append(batch)
	if err != nil || n != 3 {
		t.Fatalf("added %d, %v", n, err)
	}
	select {
	case <-ch:
	default:
		t.Fatal("Changed not closed")
	}
	if s.Version() != v0+1 {
		t.Fatal("version not bumped")
	}
	if n, _ := s.Append(batch); n != 0 {
		t.Fatalf("re-append added %d", n)
	}
	if s.Version() != v0+1 {
		t.Fatal("version bumped without new lines")
	}
	all := s.All()
	if all[0].Text != "b" || all[1].N != 0 || all[2].N != 1 {
		t.Fatalf("order: %+v", all)
	}
	s.Close()
	s2 := mustOpen(t, dir)
	if s2.Len() != 3 {
		t.Fatalf("reloaded %d", s2.Len())
	}
	if n, _ := s2.Append(batch); n != 0 {
		t.Fatal("dedup after reload failed")
	}
	if n, _ := s2.Append([]RawLine{line("2026-12-19 20:00:02.000", "c", 0)}); n != 1 {
		t.Fatal(n)
	}
	if r := s2.All()[3]; r.Seq != 4 {
		t.Fatalf("seq continues after reload: %d", r.Seq)
	}
}

func TestRecoverBrokenLastLine(t *testing.T) {
	for name, tail := range map[string]string{
		"no newline":   `{"k":"abc","i":9,"t":"hal`,
		"invalid json": "{\"k\":\"abc\",\"i\":9,\"t\":\x00}\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			s := mustOpen(t, dir)
			s.Append([]RawLine{line("2026-12-19 20:00:01.000", "a", 0), line("2026-12-19 20:00:02.000", "b", 0)})
			s.Close()
			p := filepath.Join(dir, FileName)
			good, _ := os.ReadFile(p)
			f, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
			f.WriteString(tail)
			f.Close()

			s2 := mustOpen(t, dir)
			if s2.Len() != 2 {
				t.Fatalf("loaded %d", s2.Len())
			}
			if _, trimmed := s2.Recovered(); trimmed != int64(len(tail)) {
				t.Fatalf("trimmed %d", trimmed)
			}
			got, _ := os.ReadFile(p)
			if string(got) != string(good) {
				t.Fatal("tail not cut off")
			}
			s2.Append([]RawLine{line("2026-12-19 20:00:03.000", "c", 0)})
			s2.Close()
			s3 := mustOpen(t, dir)
			if s3.Len() != 3 {
				t.Fatalf("after append: %d", s3.Len())
			}
		})
	}
}

func TestCorruptMiddleLineSkipped(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir)
	s.Append([]RawLine{line("2026-12-19 20:00:01.000", "a", 0), line("2026-12-19 20:00:02.000", "b", 0)})
	s.Close()
	p := filepath.Join(dir, FileName)
	data, _ := os.ReadFile(p)
	lines := strings.SplitAfter(string(data), "\n")
	os.WriteFile(p, []byte(lines[0]+"rommel\n"+lines[1]), 0o644)
	s2 := mustOpen(t, dir)
	if skipped, _ := s2.Recovered(); s2.Len() != 2 || skipped != 1 {
		t.Fatalf("len %d skipped %d", s2.Len(), skipped)
	}
}

func TestConcurrentAppend(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir)
	const workers, per = 8, 40
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < per; i++ {
				// every worker also offers the shared lines: they must be stored once
				s.Append([]RawLine{
					line("2026-12-19 20:00:01.000", fmt.Sprintf("w%d-%d", w, i), 0),
					line("2026-12-19 20:00:02.000", fmt.Sprintf("shared-%d", i), 0),
				})
				_ = s.All()
			}
		}(w)
	}
	wg.Wait()
	want := workers*per + per
	if s.Len() != want {
		t.Fatalf("len %d want %d", s.Len(), want)
	}
	s.Close()
	if s2 := mustOpen(t, dir); s2.Len() != want {
		t.Fatalf("reloaded %d", s2.Len())
	}
}

func TestSequencer(t *testing.T) {
	var q Sequencer
	a := tm("2026-12-19 20:06:45.017")
	b := tm("2026-12-19 20:06:45.054")
	if q.Next(a, "x") != 0 || q.Next(b, "x") != 1 || q.Next(b, "y") != 0 {
		t.Fatal("same second")
	}
	if q.Next(tm("2026-12-19 20:06:46.000"), "x") != 0 {
		t.Fatal("new second restarts")
	}
	// many seconds: old ones are pruned, recent ones stay
	base := tm("2026-12-19 21:00:00.000")
	for i := 0; i < 10000; i++ {
		q.Next(base.Add(time.Duration(i)*time.Second), fmt.Sprint(i))
	}
	if len(q.counts) > 5000 {
		t.Fatalf("not pruned: %d", len(q.counts))
	}
}

// failFile writes only half of the next write and then fails (once), or fails
// Sync, to simulate a full disk.
type failFile struct {
	file
	failWrite, failSync bool
}

func (f *failFile) Write(p []byte) (int, error) {
	if f.failWrite {
		f.failWrite = false
		n, _ := f.file.Write(p[:len(p)/2])
		return n, fmt.Errorf("schijf vol")
	}
	return f.file.Write(p)
}

func (f *failFile) Sync() error {
	if f.failSync {
		f.failSync = false
		return fmt.Errorf("sync mislukt")
	}
	return f.file.Sync()
}

func TestWriteErrorLeavesNoPartialLine(t *testing.T) {
	for _, mode := range []string{"write", "sync"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			s := mustOpen(t, dir)
			if _, err := s.Append([]RawLine{line("2026-12-19 20:00:00.000", "eerst", 0)}); err != nil {
				t.Fatal(err)
			}
			s.f = &failFile{file: s.f, failWrite: mode == "write", failSync: mode == "sync"}
			batch := []RawLine{line("2026-12-19 20:00:01.000", "a", 0), line("2026-12-19 20:00:01.000", "b", 0)}
			if _, err := s.Append(batch); err == nil {
				t.Fatal("expected error")
			}
			if s.Len() != 1 {
				t.Fatal("failed batch must not be in memory", s.Len())
			}
			data, _ := os.ReadFile(s.Path())
			if strings.Count(string(data), "\n") != 1 || !strings.HasSuffix(string(data), "\n") {
				t.Fatalf("partial line left behind: %q", data)
			}
			// retry stores the same lines after all
			if n, err := s.Append(append(batch, line("2026-12-19 20:00:02.000", "c", 0))); n != 3 || err != nil {
				t.Fatal(n, err)
			}
			s.Close()
			s2 := mustOpen(t, dir)
			if sk, tr := s2.Recovered(); s2.Len() != 4 || sk != 0 || tr != 0 {
				t.Fatal(s2.Len(), sk, tr)
			}
		})
	}
}

func TestOrderWithinSecondFollowsSource(t *testing.T) {
	dir := t.TempDir()
	s := mustOpen(t, dir)
	ts := "2026-12-19 20:00:05.000"
	f := func(text string) RawLine {
		l := line(ts, text, 0)
		l.Source = SourceFile
		return l
	}
	// HTTP stream starts at B; later the file brings A0,A,B,X,C,D.
	if _, err := s.Append([]RawLine{line(ts, "B", 0), line(ts, "C", 0)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append([]RawLine{f("A0"), f("A"), f("B"), f("X"), f("C"), f("D")}); err != nil {
		t.Fatal(err)
	}
	want := "A0 A B X C D"
	got := func(s *Store) string {
		var out []string
		for _, r := range s.All() {
			out = append(out, r.Text)
		}
		return strings.Join(out, " ")
	}
	if g := got(s); g != want {
		t.Fatalf("got %q, want %q", g, want)
	}
	s.Close()
	if g := got(mustOpen(t, dir)); g != want {
		t.Fatalf("after reopen got %q, want %q", g, want)
	}
}
