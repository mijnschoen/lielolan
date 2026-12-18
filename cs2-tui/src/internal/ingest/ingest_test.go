package ingest

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"lielolan/cs2tui/internal/store"
)

const (
	fixtureLog  = "../logline/testdata/match1.log"
	fixtureHTTP = "../logline/testdata/match1.http.txt"
	fixtureN    = 222 // lines in match1.log (all with a valid prefix)
)

func newIngester(t *testing.T) (*Ingester, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st), st
}

func posts(t *testing.T) [][]byte {
	t.Helper()
	data, err := os.ReadFile(fixtureHTTP)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for _, p := range strings.Split(string(data), "--- POST ---\n") {
		out = append(out, []byte(p))
	}
	if len(out) != 3 {
		t.Fatalf("expected 3 POST bodies, got %d", len(out))
	}
	return out
}

// post sends body through the real handler.
func post(t *testing.T, h http.Handler, path string, body []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func postAll(t *testing.T, in *Ingester, bodies [][]byte) {
	h := in.HTTPHandler("geheim")
	for _, b := range bodies {
		post(t, h, "/log/geheim", b)
	}
}

func TestFileOnly(t *testing.T) {
	in, st := newIngester(t)
	var notified atomic.Int64
	in.OnNew = func(n int) { notified.Add(int64(n)) }
	n, err := in.ImportFile(fixtureLog)
	if err != nil || n != fixtureN || st.Len() != fixtureN || notified.Load() != fixtureN {
		t.Fatalf("added %d len %d notified %d err %v", n, st.Len(), notified.Load(), err)
	}
	if s := in.Status(); s.FileAdded != fixtureN || s.LastLineAt.IsZero() {
		t.Fatalf("status %+v", s)
	}
}

func TestHTTPOnlyEqualsFile(t *testing.T) {
	in, st := newIngester(t)
	postAll(t, in, posts(t))
	if st.Len() != fixtureN {
		t.Fatalf("len %d", st.Len())
	}
	s := in.Status()
	if s.HTTPPosts != 3 || s.HTTPLines != fixtureN || s.HTTPAdded != fixtureN || s.HTTPLastAt.IsZero() {
		t.Fatalf("status %+v", s)
	}
}

func TestHTTPThenFile(t *testing.T) {
	in, st := newIngester(t)
	postAll(t, in, posts(t))
	n, err := in.ImportFile(fixtureLog)
	if err != nil || n != 0 || st.Len() != fixtureN {
		t.Fatalf("file after http added %d, len %d, %v", n, st.Len(), err)
	}
	for _, r := range st.All() {
		if r.Source != store.SourceHTTP || !r.HasMillis {
			t.Fatalf("expected the HTTP originals: %+v", r)
		}
	}
}

func TestFileThenHTTP(t *testing.T) {
	in, st := newIngester(t)
	in.ImportFile(fixtureLog)
	postAll(t, in, posts(t))
	if st.Len() != fixtureN {
		t.Fatalf("len %d", st.Len())
	}
	if s := in.Status(); s.HTTPAdded != 0 || s.HTTPLines != fixtureN {
		t.Fatalf("status %+v", s)
	}
}

func TestSamePostTwice(t *testing.T) {
	in, st := newIngester(t)
	p := posts(t)
	postAll(t, in, [][]byte{p[0], p[0], p[1], p[2], p[1]})
	if st.Len() != fixtureN {
		t.Fatalf("len %d", st.Len())
	}
	if s := in.Status(); s.HTTPLines != fixtureN {
		t.Fatalf("stream dedup did not drop the resends: %+v", s)
	}
	in.ImportFile(fixtureLog)
	if st.Len() != fixtureN {
		t.Fatalf("after file: %d", st.Len())
	}
}

func TestReimportTwice(t *testing.T) {
	in, st := newIngester(t)
	for i := 0; i < 3; i++ {
		n, _ := in.ImportFile(fixtureLog)
		if (i == 0) != (n == fixtureN) || (i > 0 && n != 0) {
			t.Fatalf("round %d added %d", i, n)
		}
	}
	if st.Len() != fixtureN {
		t.Fatal(st.Len())
	}
	// and after a restart (reopen the store)
	dir := filepath.Dir(st.Path())
	st.Close()
	st2, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	if n, _ := New(st2).ImportFile(fixtureLog); n != 0 || st2.Len() != fixtureN {
		t.Fatalf("after reopen added %d len %d", n, st2.Len())
	}
}

func countText(st *store.Store, sub string) int {
	c := 0
	for _, r := range st.All() {
		if strings.Contains(r.Text, sub) {
			c++
		}
	}
	return c
}

const piet = `"Piet<5><[U:1:1004]><CT>" say "!1"`

func TestIdenticalLinesSameSecondStayTwo(t *testing.T) {
	in, st := newIngester(t)
	in.ImportFile(fixtureLog)
	if c := countText(st, piet); c != 2 {
		t.Fatalf("file: %d", c)
	}
	in2, st2 := newIngester(t)
	postAll(t, in2, posts(t))
	if c := countText(st2, piet); c != 2 {
		t.Fatalf("http: %d", c)
	}
}

// A second split over two POSTs must give the same n as the file.
func TestSecondSplitOverPosts(t *testing.T) {
	in, st := newIngester(t)
	data, _ := os.ReadFile(fixtureHTTP)
	all := strings.ReplaceAll(string(data), "--- POST ---\n", "")
	i := strings.Index(all, "20:06:45.054")
	i = strings.LastIndex(all[:i], "\n") + 1
	postAll(t, in, [][]byte{[]byte(all[:i]), []byte(all[i:])})
	if n, _ := in.ImportFile(fixtureLog); n != 0 || st.Len() != fixtureN {
		t.Fatalf("added %d len %d", n, st.Len())
	}
}

// Same (time-with-ms, text) inside one new batch counts as two lines;
// a resend of that batch adds nothing.
func TestSameMillisInOneBatch(t *testing.T) {
	in, st := newIngester(t)
	b := []byte("12/19/2026 - 21:00:00.100 - World triggered \"Round_End\"\n" +
		"12/19/2026 - 21:00:00.100 - World triggered \"Round_End\"\n")
	postAll(t, in, [][]byte{b, b})
	if st.Len() != 2 {
		t.Fatal(st.Len())
	}
}

func TestWrongPathStoresNothing(t *testing.T) {
	in, st := newIngester(t)
	h := in.HTTPHandler("geheim")
	body := posts(t)[0]
	for _, p := range []string{"/log", "/log/fout", "/", "/log/geheimx"} {
		post(t, h, p, body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/log/geheim", nil))
	if rec.Code != 200 || st.Len() != 0 {
		t.Fatalf("code %d len %d", rec.Code, st.Len())
	}
	if s := in.Status(); s.HTTPRejected != 5 || s.HTTPPosts != 0 {
		t.Fatalf("status %+v", s)
	}
	post(t, h, "/log/geheim/", body) // trailing slash is fine
	if st.Len() == 0 {
		t.Fatal("valid path stored nothing")
	}
}

func TestGrowingFile(t *testing.T) {
	in, st := newIngester(t)
	full, _ := os.ReadFile(fixtureLog)
	p := filepath.Join(t.TempDir(), "2026_12_19_200000.log")
	// write in uneven chunks, cutting lines in half; import after every chunk
	for cut := 0; cut < len(full); {
		next := min(cut+997, len(full))
		f, _ := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		f.Write(full[cut:next])
		f.Close()
		cut = next
		if _, err := in.ImportFile(p); err != nil {
			t.Fatal(err)
		}
	}
	if st.Len() != fixtureN {
		t.Fatalf("len %d", st.Len())
	}
	for _, r := range st.All() {
		if strings.HasSuffix(r.Text, "\r") || r.Text == "" {
			t.Fatalf("bad text %q", r.Text)
		}
	}
	// unterminated last line is skipped until it is complete
	f, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("L 12/19/2026 - 21:00:00: Log file clo")
	f.Close()
	if n, _ := in.ImportFile(p); n != 0 {
		t.Fatalf("half line imported: %d", n)
	}
}

func TestImportDirSortedWithNoise(t *testing.T) {
	in, st := newIngester(t)
	full, _ := os.ReadFile(fixtureLog)
	lines := strings.SplitAfter(string(full), "\n")
	dir := t.TempDir()
	// split the match over two files (CRLF in the second), plus console noise and a non-log file
	os.WriteFile(filepath.Join(dir, "2026_12_19_200000.log"), []byte("console rommel\n"+strings.Join(lines[:100], "")), 0o644)
	os.WriteFile(filepath.Join(dir, "2026_12_19_200500.log"), []byte(strings.ReplaceAll(strings.Join(lines[100:], ""), "\n", "\r\n")), 0o644)
	os.WriteFile(filepath.Join(dir, "notities.txt"), full, 0o644)
	n, err := in.ImportDir(dir)
	if err != nil || n != fixtureN {
		t.Fatalf("added %d, %v", n, err)
	}
	// order: the first stored line is the first line of the match
	if r := st.All()[0]; !strings.HasPrefix(r.Text, "Loading map") || r.Seq != 1 {
		t.Fatalf("first %+v", r)
	}
	if n, _ := in.ImportDir(dir); n != 0 {
		t.Fatalf("re-import added %d", n)
	}
	in.ImportFile(fixtureLog)
	postAll(t, in, posts(t))
	if st.Len() != fixtureN {
		t.Fatal(st.Len())
	}
}

func TestChangedChannelForTUI(t *testing.T) {
	in, st := newIngester(t)
	ch := st.Changed()
	v := st.Version()
	postAll(t, in, posts(t)[:1])
	select {
	case <-ch:
	default:
		t.Fatal("no notification")
	}
	if st.Version() == v {
		t.Fatal("version unchanged")
	}
}

func TestConcurrentPosts(t *testing.T) {
	in, st := newIngester(t)
	h := in.HTTPHandler("geheim")
	p := posts(t)
	done := make(chan struct{})
	for w := 0; w < 4; w++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for _, b := range p {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/log/geheim", bytes.NewReader(b)))
			}
		}()
	}
	for w := 0; w < 4; w++ {
		<-done
	}
	if st.Len() != fixtureN {
		t.Fatalf("len %d", st.Len())
	}
}

func TestStoreErrorThenResendIsStored(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	in := New(st)
	ps := posts(t)
	postAll(t, in, ps[:1])
	n1 := st.Len()
	st.Close() // every Append now fails
	if _, err := in.IngestHTTPBody(ps[1]); err == nil {
		t.Fatal("expected store error")
	}
	if s := in.Status(); s.HTTPErrors != 1 || s.HTTPAdded != int64(n1) {
		t.Fatalf("%+v", s)
	}
	st2, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st2.Close() })
	in.st = st2
	postAll(t, in, ps[1:]) // CS2 resends the failed POST, then continues
	if st2.Len() != fixtureN {
		t.Fatalf("after resend %d, want %d", st2.Len(), fixtureN)
	}
	if n, _ := in.ImportFile(fixtureLog); n != 0 {
		t.Fatalf("file adds %d", n)
	}
}

func TestOversizedBodyKeepsOnlyCompleteLines(t *testing.T) {
	in, st := newIngester(t)
	ln := "12/19/2026 - 21:00:00.100 - World triggered \"Round_End\"\n"
	body := []byte(strings.Repeat(ln, maxBody/len(ln)+2))
	want := bytes.Count(body[:maxBody], []byte("\n"))
	if maxBody%len(ln) == 0 {
		t.Fatal("test needs a line across the limit")
	}
	post(t, in.HTTPHandler("geheim"), "/log/geheim", body)
	if st.Len() != want {
		t.Fatalf("stored %d, want %d complete lines", st.Len(), want)
	}
	for _, r := range st.All() {
		if r.Text != `World triggered "Round_End"` {
			t.Fatalf("truncated line stored: %q", r.Text)
		}
	}
}

func texts(st *store.Store) string {
	var out []string
	for _, r := range st.All() {
		out = append(out, r.Text)
	}
	return strings.Join(out, "\n")
}

// The HTTP stream starts in the middle of a second; the file brings the
// earlier lines later. All() must still give the file order.
func TestOrderWhenStreamStartsMidSecond(t *testing.T) {
	ref, rst := newIngester(t)
	if _, err := ref.ImportFile(fixtureLog); err != nil {
		t.Fatal(err)
	}
	want := texts(rst)
	var lines []string
	for _, p := range posts(t) {
		for _, l := range strings.Split(string(p), "\n") {
			if l != "" {
				lines = append(lines, l+"\n")
			}
		}
	}
	for _, start := range []int{1, 3, 50, 100, 166, 167, 168, 200} {
		in, st := newIngester(t)
		body := strings.Join(lines[start:], "")
		if _, err := in.IngestHTTPBody([]byte(body)); err != nil {
			t.Fatal(err)
		}
		if _, err := in.ImportFile(fixtureLog); err != nil {
			t.Fatal(err)
		}
		if got := texts(st); got != want {
			g := strings.Split(got, "\n")
			w := strings.Split(want, "\n")
			for i := range w {
				if i >= len(g) || g[i] != w[i] {
					t.Fatalf("start %d: len %d/%d, at %d got %q want %q", start, len(g), len(w), i, g[min(i, len(g)-1)], w[i])
				}
			}
		}
	}
}
