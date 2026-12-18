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
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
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
	Key string `json:"k"`
	Seq int64  `json:"i"` // arrival order (1-based)
	// Ord orders lines within one second in source order (see All). It
	// equals Seq unless the line was inserted before an already stored line
	// of the same second (e.g. file lines from before the HTTP stream began).
	Ord       float64   `json:"o"`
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

// file is the part of *os.File the store uses (replaceable in tests).
type file interface {
	io.ReadWriteSeeker
	Sync() error
	Truncate(size int64) error
	Close() error
}

// Store is safe for concurrent use.
type Store struct {
	mu       sync.Mutex
	f        file
	end      int64 // end offset of the last completely stored record
	dirty    bool  // a failed write could not be cut off yet
	path     string
	serverID string
	keys     map[string]float64 // key -> Ord
	// Cross-source safety net (file vs HTTP, see crossMatch).
	keyIdx   map[string]int32   // key -> index in recs (file/HTTP lines only)
	byText   map[string][]int32 // normalised text -> indexes in recs (file/HTTP lines only)
	claimed  map[int32]bool     // records already paired with a line of the other source
	skipKeys map[string]bool    // keys of lines skipped as cross-source twins (this session)
	crossSk  int                // lines skipped as cross-source twins (this session)
	recs     []Record           // arrival order
	sorted   []Record           // cache of recs sorted by (second, Seq); nil = stale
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
	s := &Store{f: f, path: path, serverID: serverID, keys: map[string]float64{},
		keyIdx: map[string]int32{}, byText: map[string][]int32{}, claimed: map[int32]bool{},
		skipKeys: map[string]bool{}, changed: make(chan struct{}), now: time.Now}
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
		r := Record{Ord: math.NaN()}
		if len(bytes.TrimSpace(line)) == 0 {
			// empty line: harmless
		} else if json.Unmarshal(line, &r) != nil || r.Key == "" {
			if next == len(data) { // broken last line: cut it off
				break
			}
			s.skipped++
		} else if _, dup := s.keys[r.Key]; !dup {
			if math.IsNaN(r.Ord) { // written before Ord existed
				r.Ord = float64(r.Seq)
			}
			s.keys[r.Key] = r.Ord
			s.recs = append(s.recs, r)
			s.indexLast()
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
	s.end = good
	_, err = s.f.Seek(good, io.SeekStart)
	return err
}

// cutBack removes whatever a failed write left after s.end. If that fails
// too, the next Append tries again before writing.
func (s *Store) cutBack() error {
	if err := s.f.Truncate(s.end); err != nil {
		s.dirty = true
		return err
	}
	if _, err := s.f.Seek(s.end, io.SeekStart); err != nil {
		s.dirty = true
		return err
	}
	s.dirty = false
	return nil
}

// Append stores the lines whose key is new and returns how many were added.
// The batch is written and fsynced at once. On a write error the file is cut
// back to its state before the batch and nothing is added to memory, so a
// later Append with the same lines stores them after all.
//
// lines must be in source order: a new line that comes before an already
// stored line of the same second in this batch is ordered before it (Ord).
func (s *Store) Append(lines []RawLine) (int, error) {
	if len(lines) == 0 {
		return 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.f == nil {
		return 0, errors.New("store: gesloten")
	}
	keys := make([]string, len(lines))
	secs := make([]int64, len(lines))
	// Pass 1: lines whose key a line of the other source already has are
	// exact twins; that stored line is paired (claimed) before the fuzzy
	// pass below may use it.
	newClaims := map[int32]bool{}
	for i, l := range lines {
		keys[i] = Key(s.serverID, l.Time, l.Text, l.N)
		secs[i] = l.Time.Truncate(time.Second).Unix()
		if idx, ok := s.keyIdx[keys[i]]; ok && crossSource(l.Source, s.recs[idx].Source) {
			newClaims[idx] = true
		}
	}
	var newSkips []string
	// succ[i]: Ord of the next already stored line of the same second after i.
	succ := make([]float64, len(lines))
	cur := math.NaN()
	for i := len(lines) - 1; i >= 0; i-- {
		if i+1 < len(lines) && secs[i+1] != secs[i] {
			cur = math.NaN()
		}
		succ[i] = cur
		if o, ok := s.keys[keys[i]]; ok {
			cur = o
		}
	}
	now := s.now()
	var buf bytes.Buffer
	var add []Record
	batch := map[string]float64{}
	var bySec map[int64][]float64 // stored Ords per second, built when needed
	seq := s.seq
	prev := math.NaN() // Ord of the previous line of the same second in this batch
	for i, l := range lines {
		k := keys[i]
		if i > 0 && secs[i-1] != secs[i] {
			prev = math.NaN()
		}
		if o, dup := s.keys[k]; dup {
			prev = o
			continue
		}
		if o, dup := batch[k]; dup {
			prev = o
			continue
		}
		if s.skipKeys[k] {
			continue // skipped as a cross-source twin earlier in this session
		}
		if idx, ok := s.crossMatch(l, secs[i], newClaims); ok {
			newClaims[idx] = true
			newSkips = append(newSkips, k)
			batch[k] = s.recs[idx].Ord
			continue
		}
		seq++
		ord := float64(seq) // after everything stored so far
		if S := succ[i]; !math.IsNaN(S) {
			lo := prev
			if math.IsNaN(lo) {
				if bySec == nil {
					bySec = map[int64][]float64{}
					for _, r := range s.recs {
						sec := r.Second().Unix()
						bySec[sec] = append(bySec[sec], r.Ord)
					}
				}
				lo = S - 1
				for _, o := range bySec[secs[i]] {
					if o < S && o > lo {
						lo = o
					}
				}
			}
			if lo < S {
				ord = lo + (S-lo)/2
			}
		}
		prev = ord
		batch[k] = ord
		src := l.Source
		if src == "" {
			src = SourceManual
		}
		r := Record{Key: k, Seq: seq, Ord: ord, Time: l.Time, HasMillis: l.HasMillis, Text: l.Text,
			N: l.N, Source: src, Server: s.serverID, Received: now}
		b, err := json.Marshal(r)
		if err != nil {
			return 0, err
		}
		buf.Write(b)
		buf.WriteByte('\n')
		add = append(add, r)
	}
	commitSkips := func() {
		for idx := range newClaims {
			s.claimed[idx] = true
		}
		for _, k := range newSkips {
			s.skipKeys[k] = true
		}
		s.crossSk += len(newSkips)
	}
	if len(add) == 0 {
		commitSkips()
		return 0, nil
	}
	if s.dirty {
		if err := s.cutBack(); err != nil {
			return 0, fmt.Errorf("store: halve regel wegknippen: %w", err)
		}
	}
	if _, err := s.f.Write(buf.Bytes()); err != nil {
		s.cutBack()
		return 0, err
	}
	if err := s.f.Sync(); err != nil {
		s.cutBack()
		return 0, err
	}
	s.end += int64(buf.Len())
	commitSkips()
	for _, r := range add {
		s.keys[r.Key] = r.Ord
		s.recs = append(s.recs, r)
		s.indexLast()
	}
	s.seq = seq
	s.sorted = nil
	s.version++
	close(s.changed)
	s.changed = make(chan struct{})
	return len(add), nil
}

// CrossWindow is the safety net for file and HTTP lines of the same event
// whose keys differ (e.g. the file has another second than the stream): a
// line is skipped when the other source already has a line with the same
// (normalised) text within this many seconds that is not paired yet.
const CrossWindow = 2

// NormText is the text used to compare file and HTTP lines: trailing white
// space (also a CR of a CRLF file) is ignored.
func NormText(t string) string { return strings.TrimRight(t, " \t\r\n") }

func crossSource(a, b string) bool {
	return (a == SourceFile && b == SourceHTTP) || (a == SourceHTTP && b == SourceFile)
}

// indexLast adds the last record of s.recs to the cross-source index.
func (s *Store) indexLast() {
	idx := int32(len(s.recs) - 1)
	r := &s.recs[idx]
	if r.Source != SourceFile && r.Source != SourceHTTP {
		return
	}
	s.keyIdx[r.Key] = idx
	t := NormText(r.Text)
	s.byText[t] = append(s.byText[t], idx)
}

// crossMatch finds a stored, unpaired line of the other source with the same
// normalised text within CrossWindow seconds (the nearest; ties: the oldest).
// Pairing is one-to-one, so two real identical lines stay two.
func (s *Store) crossMatch(l RawLine, sec int64, pending map[int32]bool) (int32, bool) {
	if l.Source != SourceFile && l.Source != SourceHTTP {
		return 0, false
	}
	best, bestD := int32(-1), int64(CrossWindow+1)
	for _, idx := range s.byText[NormText(l.Text)] {
		r := &s.recs[idx]
		if !crossSource(l.Source, r.Source) || s.claimed[idx] || pending[idx] {
			continue
		}
		d := r.Second().Unix() - sec
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = idx, d
		}
	}
	return best, best >= 0
}

// CrossSkipped returns how many lines were skipped in this session because
// the other source (file/HTTP) already had them with another key.
func (s *Store) CrossSkipped() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.crossSk
}

// All returns a copy of all records sorted by second and, within a second, by
// source order (Ord, then arrival order Seq).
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
			if oa, ob := s.sorted[i].Ord, s.sorted[j].Ord; oa != ob {
				return oa < ob
			}
			return s.sorted[i].Seq < s.sorted[j].Seq
		})
	}
	return append([]Record(nil), s.sorted...)
}

// Since returns a copy of the records with Seq > seq, in arrival order
// (cheap: for live watchers such as the chat vote and the demo recorder).
func (s *Store) Since(seq int64) []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := sort.Search(len(s.recs), func(i int) bool { return s.recs[i].Seq > seq })
	return append([]Record(nil), s.recs[i:]...)
}

// LastSeq returns the Seq of the newest record (0 = empty store).
func (s *Store) LastSeq() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.recs) == 0 {
		return 0
	}
	return s.recs[len(s.recs)-1].Seq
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

// Undo reverses one earlier Next(t, text), e.g. when the line was not stored.
func (q *Sequencer) Undo(t time.Time, text string) {
	k := seqKey{t.Truncate(time.Second).Format(tsLayout), text}
	if q.counts[k] > 1 {
		q.counts[k]--
	} else {
		delete(q.counts, k)
	}
}
