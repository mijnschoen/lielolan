package ingest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"lielolan/cs2tui/internal/store"
)

// R1 (stap 9): the file and the HTTP stream do not always agree on the second
// (or on trailing white space). The cross-source safety net in the store must
// then still store every event once.

var fileTS = regexp.MustCompile(`^L (\d\d/\d\d/\d{4} - \d\d:\d\d:\d\d): `)

// shiftedLog writes the fixture log with all times moved by d (and suffix
// appended to every text, e.g. trailing spaces) and returns its path.
func shiftedLog(t *testing.T, d time.Duration, suffix, eol string) string {
	t.Helper()
	data, err := os.ReadFile(fixtureLog)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		m := fileTS.FindStringSubmatch(l)
		if m == nil {
			out.WriteString(l + eol)
			continue
		}
		ts, err := time.ParseInLocation("01/02/2006 - 15:04:05", m[1], time.Local)
		if err != nil {
			t.Fatal(err)
		}
		out.WriteString("L " + ts.Add(d).Format("01/02/2006 - 15:04:05") + ": " + l[len(m[0]):] + suffix + eol)
	}
	p := filepath.Join(t.TempDir(), "shifted.log")
	if err := os.WriteFile(p, []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCrossSourceShiftedFileAfterHTTP(t *testing.T) {
	for _, d := range []time.Duration{time.Second, -time.Second, 2 * time.Second} {
		in, st := newIngester(t)
		postAll(t, in, posts(t))
		p := shiftedLog(t, d, "", "\n")
		for i := 0; i < 2; i++ { // twice in one session: still nothing new
			if n, err := in.ImportFile(p); err != nil || n != 0 || st.Len() != fixtureN {
				t.Fatalf("shift %v import %d: added %d len %d err %v", d, i, n, st.Len(), err)
			}
		}
		if st.CrossSkipped() == 0 {
			t.Fatalf("shift %v: expected cross-source skips", d)
		}
	}
}

func TestCrossSourceHTTPAfterShiftedFile(t *testing.T) {
	in, st := newIngester(t)
	if n, _ := in.ImportFile(shiftedLog(t, time.Second, "", "\n")); n != fixtureN {
		t.Fatalf("file: %d", n)
	}
	postAll(t, in, posts(t))
	if st.Len() != fixtureN {
		t.Fatalf("len %d", st.Len())
	}
	for _, r := range st.All() {
		if r.Source != store.SourceFile {
			t.Fatalf("HTTP twin stored: %+v", r)
		}
	}
}

func TestCrossSourceTrailingSpaceAndCRLF(t *testing.T) {
	in, st := newIngester(t)
	postAll(t, in, posts(t))
	if n, _ := in.ImportFile(shiftedLog(t, time.Second, "  ", "\r\n")); n != 0 || st.Len() != fixtureN {
		t.Fatalf("added %d len %d", n, st.Len())
	}
	// Exact time but trailing spaces: different key, same normalised text.
	in, st = newIngester(t)
	postAll(t, in, posts(t))
	if n, _ := in.ImportFile(shiftedLog(t, 0, " ", "\r\n")); n != 0 || st.Len() != fixtureN {
		t.Fatalf("exact time + space: added %d len %d", n, st.Len())
	}
}

// Restart of the tool: the pairing is not saved, but derived again on import.
func TestCrossSourceAfterRestart(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	in := New(st)
	postAll(t, in, posts(t))
	p := shiftedLog(t, time.Second, "", "\n")
	in.ImportFile(p)
	st.Close()
	st, err = store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if n, _ := New(st).ImportFile(p); n != 0 || st.Len() != fixtureN {
		t.Fatalf("after restart: added %d len %d", n, st.Len())
	}
}

// Mixed order: stream and (growing) shifted file alternate.
func TestCrossSourceMixedOrder(t *testing.T) {
	in, st := newIngester(t)
	full, _ := os.ReadFile(shiftedLog(t, time.Second, "", "\n"))
	lines := strings.SplitAfter(string(full), "\n")
	grow := filepath.Join(t.TempDir(), "grow.log")
	h := in.HTTPHandler("geheim")
	ps := posts(t)
	cut := []int{60, 150, len(lines)}
	for i, b := range ps {
		post(t, h, "/log/geheim", b)
		os.WriteFile(grow, []byte(strings.Join(lines[:cut[i]], "")), 0o644)
		in.ImportFile(grow)
	}
	if st.Len() != fixtureN {
		t.Fatalf("len %d", st.Len())
	}
	// And file first, stream after (the stream lags behind the file).
	in2, st2 := newIngester(t)
	for i, b := range ps {
		os.WriteFile(grow, []byte(strings.Join(lines[:cut[i]], "")), 0o644)
		in2.ImportFile(grow)
		post(t, in2.HTTPHandler("geheim"), "/log/geheim", b)
	}
	if st2.Len() != fixtureN {
		t.Fatalf("file first: len %d", st2.Len())
	}
}

// Two real identical lines stay two; pairing is one-to-one.
func TestCrossSourceIdenticalLinesStayTwo(t *testing.T) {
	const txt = `World triggered "Round_End"`
	cases := []struct {
		name       string
		http, file []string // times (seconds after 20:00:00)
		want       int
	}{
		{"both shifted +1", []string{"10", "11"}, []string{"11", "12"}, 2},
		{"stream missed the first", []string{"11"}, []string{"10", "11"}, 2},
		{"file shifted, stream missed one", []string{"12"}, []string{"10", "11"}, 2},
		{"three vs two", []string{"10", "10", "11"}, []string{"11", "12"}, 3},
	}
	for _, c := range cases {
		in, st := newIngester(t)
		var hb, fb strings.Builder
		for i, s := range c.http {
			hb.WriteString("12/19/2026 - 20:00:" + s + ".00" + string(rune('0'+i)) + " - " + txt + "\n")
		}
		for _, s := range c.file {
			fb.WriteString("L 12/19/2026 - 20:00:" + s + ": " + txt + "\n")
		}
		in.IngestHTTPBody([]byte(hb.String()))
		p := filepath.Join(t.TempDir(), "x.log")
		os.WriteFile(p, []byte(fb.String()), 0o644)
		in.ImportFile(p)
		in.ImportFile(p)
		if st.Len() != c.want {
			t.Fatalf("%s: len %d, want %d", c.name, st.Len(), c.want)
		}
	}
}
