// Package ingest feeds log lines into the store: from log files (afterwards)
// and from the CS2 HTTP log stream (logaddress_add_http, live).
// See cs2-tui/PLAN.md §1 "Gegevensstroom en ontdubbeling".
package ingest

import (
	"bufio"
	"bytes"
	"crypto/subtle"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"lielolan/cs2tui/internal/logline"
	"lielolan/cs2tui/internal/store"
)

// maxBody limits one HTTP POST.
const maxBody = 16 << 20

// dedupKeep is how long the HTTP stream remembers (time-with-ms, text).
const dedupKeep = 10 * time.Minute

// Status is shown in the status bar.
type Status struct {
	HTTPLastAt    time.Time // when the last valid HTTP POST arrived (zero = never)
	HTTPPosts     int64     // valid POSTs
	HTTPLines     int64     // log lines received via HTTP (after stream dedup)
	HTTPAdded     int64     // of which new in the store
	HTTPRejected  int64     // POSTs on a wrong path (ignored)
	HTTPErrors    int64     // store errors while saving HTTP lines
	FileLastAt    time.Time // last file import
	FileAdded     int64     // lines added by file imports
	LastLineAt    time.Time // log time of the newest line received (either source)
	LastError     string
	LastErrorTime time.Time
}

// Ingester imports into one store. Safe for concurrent use.
type Ingester struct {
	st *store.Store

	// OnNew, if set, is called after lines were added (outside locks).
	OnNew func(added int)

	httpMu sync.Mutex // serialises HTTP batches (order of the stream)
	seq    store.Sequencer
	seen   map[seenKey]int // (time-with-ms, text) -> max occurrences in one batch
	newest time.Time

	stMu   sync.Mutex
	status Status
	now    func() time.Time
}

type seenKey struct {
	t    int64 // unix ms
	text string
}

// New returns an Ingester for st.
func New(st *store.Store) *Ingester {
	return &Ingester{st: st, seen: map[seenKey]int{}, now: time.Now}
}

// Status returns a snapshot of the counters.
func (in *Ingester) Status() Status {
	in.stMu.Lock()
	defer in.stMu.Unlock()
	return in.status
}

func (in *Ingester) setErr(err error) {
	in.status.LastError = err.Error()
	in.status.LastErrorTime = in.now()
}

func (in *Ingester) notify(added int) {
	if added > 0 && in.OnNew != nil {
		in.OnNew(added)
	}
}

// HTTPHandler accepts CS2 log POSTs on /log/<secret> (or /log if secret is
// empty). It always answers 200; on another path nothing is stored.
func (in *Ingester) HTTPHandler(secret string) http.Handler {
	want := "/log"
	if secret != "" {
		want += "/" + secret
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer w.WriteHeader(http.StatusOK)
		path := strings.TrimSuffix(r.URL.Path, "/")
		if r.Method != http.MethodPost || subtle.ConstantTimeCompare([]byte(path), []byte(want)) != 1 {
			io.Copy(io.Discard, io.LimitReader(r.Body, maxBody))
			in.stMu.Lock()
			in.status.HTTPRejected++
			in.stMu.Unlock()
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if err != nil {
			in.stMu.Lock()
			in.setErr(err)
			in.stMu.Unlock()
			return
		}
		if len(body) > maxBody {
			// Too long: keep only complete lines, drop the rest.
			io.Copy(io.Discard, r.Body)
			body = body[:maxBody]
			if i := bytes.LastIndexByte(body, '\n'); i >= 0 {
				body = body[:i+1]
			} else {
				body = nil
			}
		}
		in.IngestHTTPBody(body)
	})
}

// IngestHTTPBody processes one POST body (the stream state is kept between
// calls). Exported for tests and for simulated chat lines. The stream state
// only changes when the store accepted the lines, so a resend after a store
// error is stored after all.
func (in *Ingester) IngestHTTPBody(body []byte) (added int, err error) {
	in.httpMu.Lock()
	parsed := splitParse(body, false)
	// Stream dedup on (time-with-ms, text): occurrence i of a key in this
	// batch is a resend if earlier batches already had more than i of them.
	occ := map[seenKey]int{}
	var raws []store.RawLine
	var newest time.Time
	var nexts []logline.Line // lines for which in.seq.Next was called
	for _, l := range parsed {
		k := seenKey{l.Time.UnixMilli(), l.Text}
		i := occ[k]
		occ[k] = i + 1
		if l.Time.After(newest) {
			newest = l.Time
		}
		if i < in.seen[k] {
			continue
		}
		raws = append(raws, store.RawLine{Time: l.Time, HasMillis: l.HasMillis, Text: l.Text,
			N: in.seq.Next(l.Time, l.Text), Source: store.SourceHTTP})
		nexts = append(nexts, l)
	}
	added, err = in.st.Append(raws)
	if err != nil {
		for i := len(nexts) - 1; i >= 0; i-- {
			in.seq.Undo(nexts[i].Time, nexts[i].Text)
		}
	} else {
		for k, c := range occ {
			if c > in.seen[k] {
				in.seen[k] = c
			}
		}
		if newest.After(in.newest) {
			in.newest = newest
			in.pruneSeen()
		}
	}
	in.httpMu.Unlock()

	in.stMu.Lock()
	now := in.now()
	in.status.HTTPLastAt = now
	in.status.HTTPPosts++
	in.status.HTTPLines += int64(len(raws))
	in.status.HTTPAdded += int64(added)
	if newest.After(in.status.LastLineAt) {
		in.status.LastLineAt = newest
	}
	if err != nil {
		in.status.HTTPErrors++
		in.setErr(err)
	}
	in.stMu.Unlock()
	in.notify(added)
	return added, err
}

func (in *Ingester) pruneSeen() {
	if len(in.seen) < 4096 {
		return
	}
	limit := in.newest.Add(-dedupKeep).UnixMilli()
	for k := range in.seen {
		if k.t < limit {
			delete(in.seen, k)
		}
	}
}

// ImportFile reads a whole log file (again) and stores the new lines. An
// unterminated last line is skipped (the file may still be growing); it is
// picked up by the next import.
func (in *Ingester) ImportFile(path string) (int, error) {
	var q store.Sequencer
	return in.importFiles([]string{path}, &q)
}

// ImportDir imports all *.log files in dir, sorted by name, as one stream.
func (in *Ingester) ImportDir(dir string) (int, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.log"))
	if err != nil {
		return 0, err
	}
	sort.Strings(paths)
	var q store.Sequencer
	return in.importFiles(paths, &q)
}

func (in *Ingester) importFiles(paths []string, q *store.Sequencer) (int, error) {
	total := 0
	var firstErr error
	for _, p := range paths {
		n, err := in.importOne(p, q)
		total += n
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	in.stMu.Lock()
	in.status.FileLastAt = in.now()
	in.status.FileAdded += int64(total)
	if firstErr != nil {
		in.setErr(firstErr)
	}
	in.stMu.Unlock()
	in.notify(total)
	return total, firstErr
}

func (in *Ingester) importOne(path string, q *store.Sequencer) (int, error) {
	data, err := os.ReadFile(path) // CS2 may keep the file open; reading is allowed
	if err != nil {
		return 0, err
	}
	parsed := splitParse(data, true)
	raws := make([]store.RawLine, 0, len(parsed))
	var newest time.Time
	for _, l := range parsed {
		raws = append(raws, store.RawLine{Time: l.Time, HasMillis: l.HasMillis, Text: l.Text,
			N: q.Next(l.Time, l.Text), Source: store.SourceFile})
		if l.Time.After(newest) {
			newest = l.Time
		}
	}
	added, err := in.st.Append(raws)
	in.stMu.Lock()
	if newest.After(in.status.LastLineAt) {
		in.status.LastLineAt = newest
	}
	in.stMu.Unlock()
	return added, err
}

// splitParse splits data into lines and parses them; lines without a valid
// prefix are dropped. If dropTail, an unterminated last line is ignored.
func splitParse(data []byte, dropTail bool) []logline.Line {
	if dropTail {
		if i := bytes.LastIndexByte(data, '\n'); i >= 0 {
			data = data[:i+1]
		} else {
			data = nil
		}
	}
	var out []logline.Line
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), maxBody)
	for sc.Scan() {
		if l, ok := logline.ParseLine(sc.Text()); ok {
			out = append(out, l)
		}
	}
	return out
}
