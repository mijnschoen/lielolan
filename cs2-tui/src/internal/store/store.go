// Package store keeps all log lines append-only in events.jsonl, deduplicated
// by key = sha1(serverID | second | text | n). See cs2-tui/PLAN.md §1.
package store

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

// FileName is the name of the event file inside the data directory.
const FileName = "events.jsonl"

// DefaultServerID is used when no server ID is configured.
const DefaultServerID = "lielolan"

// Sources of a line.
const (
	SourceFile   = "file"
	SourceHTTP   = "http"
	SourceManual = "manual"
)

// tsLayout formats the second-truncated wall-clock time used in the key. It is
// independent of the time zone offset, so file and HTTP always agree.
const tsLayout = "2006-01-02 15:04:05"

// RawLine is one normalised log line offered to Append.
type RawLine struct {
	Time      time.Time // original time (with ms if HasMillis)
	HasMillis bool
	Text      string // without prefix
	N         int    // sequence number of (second, Text) within that second, in source order
	Source    string // SourceFile, SourceHTTP, SourceManual
}

// Record is one stored line.
type Record struct {
	Key       string    `json:"k"`
	Seq       int64     `json:"i"` // arrival order (1-based)
	Time      time.Time `json:"time"`
	HasMillis bool      `json:"ms,omitempty"`
	Text      string    `json:"t"`
	N         int       `json:"n,omitempty"`
	Source    string    `json:"src"`
	Server    string    `json:"srv"`
	Received  time.Time `json:"rcv"`
}

// Second returns the time truncated to whole seconds.
func (r Record) Second() time.Time { return r.Time.Truncate(time.Second) }

// Key computes the deduplication key.
func Key(serverID string, t time.Time, text string, n int) string {
	h := sha1.New()
	io.WriteString(h, serverID)
	h.Write([]byte{'|'})
	io.WriteString(h, t.Truncate(time.Second).Format(tsLayout))
	h.Write([]byte{'|'})
	io.WriteString(h, text)
	h.Write([]byte{'|'})
	io.WriteString(h, strconv.Itoa(n))
	return hex.EncodeToString(h.Sum(nil))
}

// Store is safe for concurrent use.
type Store struct {
	mu       sync.Mutex
	f        *os.File
	path     string
	serverID string
	keys     map[string]struct{}
	recs     []Record // arrival order
	sorted   []Record // cache of recs sorted by (second, Seq); nil = stale
	seq      int64
	version  uint64
	changed  chan struct{}
	skipped  int // corrupt lines skipped while loading
	trimmed  int64
	now      func() time.Time
}

// Open opens (or creates) dir/events.jsonl with the default server ID.
func Open(dir string) (*Store, error) { return OpenServer(dir, DefaultServerID) }

// OpenServer opens dir/events.jsonl; serverID is part of every new key.
func OpenServer(dir, serverID string) (*Store, error) {
	if serverID == "" {
		serverID = DefaultServerID
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, FileName)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	s := &Store{f: f, path: path, serverID: serverID, keys: map[string]struct{}{},
		changed: make(chan struct{}), now: time.Now}
	if err := s.load(); err != nil {
		f.Close()
		return nil, err
	}
	return s, nil
}

// load reads all records. A broken last line (no newline or invalid JSON) is
// cut off; broken lines in the middle are skipped and counted.
func (s *Store) load() error {
	data, err := io.ReadAll(s.f)
	if err != nil {
		return err
	}
	var good int64 // end offset of the last valid, newline-terminated line
	off := 0
	for off < len(data) {
		nl := bytes.IndexByte(data[off:], '\n')
		if nl < 0 { // unterminated tail
			break
		}
		line := data[off : off+nl]
		next := off + nl + 1
		var r Record
		if len(bytes.TrimSpace(line)) == 0 {
			// empty line: harmless
		} else if json.Unmarshal(line, &r) != nil || r.Key == "" {
			if next == len(data) { // broken last line: cut it off
				break
			}
			s.skipped++
		} else if _, dup := s.keys[r.Key]; !dup {
			s.keys[r.Key] = struct{}{}
			s.recs = append(s.recs, r)
			if r.Seq > s.seq {
				s.seq = r.Seq
			}
		}
		off = next
		good = int64(next)
	}
	if good < int64(len(data)) {
		s.trimmed = int64(len(data)) - good
		if err := s.f.Truncate(good); err != nil {
			return fmt.Errorf("store: afgebroken regel wegknippen: %w", err)
		}
		if err := s.f.Sync(); err != nil {
			return err
		}
	}
	_, err = s.f.Seek(good, io.SeekStart)
	return err
}

// Append stores the lines whose key is new and returns how many were added.
// The batch is written and fsynced at once; on a write error nothing is added
// to memory (the file may hold a partial tail, which the next Open cuts off).
func (s *Store) Append(lines []RawLine) (int, error) {
	if len(lines) == 0 {
		return 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f == nil {
		return 0, errors.New("store: gesloten")
	}
	now := s.now()
	var buf bytes.Buffer
	var add []Record
	batch := map[string]struct{}{}
	seq := s.seq
	for _, l := range lines {
		k := Key(s.serverID, l.Time, l.Text, l.N)
		if _, dup := s.keys[k]; dup {
			continue
		}
		if _, dup := batch[k]; dup {
			continue
		}
		batch[k] = struct{}{}
		seq++
		src := l.Source
		if src == "" {
			src = SourceManual
		}
		r := Record{Key: k, Seq: seq, Time: l.Time, HasMillis: l.HasMillis, Text: l.Text,
			N: l.N, Source: src, Server: s.serverID, Received: now}
		b, err := json.Marshal(r)
		if err != nil {
			return 0, err
		}
		buf.Write(b)
		buf.WriteByte('\n')
		add = append(add, r)
	}
	if len(add) == 0 {
		return 0, nil
	}
	if _, err := s.f.Write(buf.Bytes()); err != nil {
		return 0, err
	}
	if err := s.f.Sync(); err != nil {
		return 0, err
	}
	for _, r := range add {
		s.keys[r.Key] = struct{}{}
	}
	s.recs = append(s.recs, add...)
	s.seq = seq
	s.sorted = nil
	s.version++
	close(s.changed)
	s.changed = make(chan struct{})
	return len(add), nil
}

// All returns a copy of all records sorted by (second, arrival order).
func (s *Store) All() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sorted == nil {
		s.sorted = append([]Record(nil), s.recs...)
		sort.SliceStable(s.sorted, func(i, j int) bool {
			a, b := s.sorted[i].Second(), s.sorted[j].Second()
			if !a.Equal(b) {
				return a.Before(b)
			}
			return s.sorted[i].Seq < s.sorted[j].Seq
		})
	}
	return append([]Record(nil), s.sorted...)
}

// Len returns the number of stored records.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.recs)
}

// Version increases by one for every Append that added lines.
func (s *Store) Version() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version
}

// Changed returns a channel that is closed at the next Append that adds lines.
// Call it again after it fired.
func (s *Store) Changed() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed
}

// ServerID returns the server ID used in new keys.
func (s *Store) ServerID() string { return s.serverID }

// Path returns the path of events.jsonl.
func (s *Store) Path() string { return s.path }

// Recovered reports what Open repaired: corrupt lines skipped and bytes cut off.
func (s *Store) Recovered() (skippedLines int, trimmedBytes int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.skipped, s.trimmed
}

// Close closes the file. Further Appends fail.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f == nil {
		return nil
	}
	err := s.f.Close()
	s.f = nil
	return err
}

// Sequencer assigns n (the sequence number of identical (second, text) within
// that second) for one ordered stream of lines. Old seconds are forgotten.
type Sequencer struct {
	counts map[seqKey]int
	latest time.Time
}

type seqKey struct {
	sec  string
	text string
}

// seqKeep is how long counts for a second are kept after the newest line.
const seqKeep = 10 * time.Minute

// Next returns n for the next line with this time and text.
func (q *Sequencer) Next(t time.Time, text string) int {
	if q.counts == nil {
		q.counts = map[seqKey]int{}
	}
	sec := t.Truncate(time.Second)
	if sec.After(q.latest) {
		q.latest = sec
		if len(q.counts) > 4096 {
			q.prune()
		}
	}
	k := seqKey{sec.Format(tsLayout), text}
	n := q.counts[k]
	q.counts[k] = n + 1
	return n
}

func (q *Sequencer) prune() {
	limit := q.latest.Add(-seqKeep).Format(tsLayout)
	for k := range q.counts {
		if k.sec < limit {
			delete(q.counts, k)
		}
	}
}
