package stats

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// PlayersFileName is the file in lielolan-data next to the exe.
const PlayersFileName = "spelers.ini"

// DirEntry is one player in spelers.ini.
type DirEntry struct {
	Name string
	Team TeamID // A, B or "" (no fixed team)
}

// PlayerDirectory is the content of spelers.ini: Steam-ID → name and fixed team,
// plus optional team names.
//
// Format (UTF-8, a BOM is accepted; CRLF or LF; ';' and '#' start a comment):
//
//	[teams]
//	A = Woonkamer
//	B = Zolder
//
//	[U:1:1001]
//	naam = Martijn
//	team = A
//
// A section name may also be a bare SteamID3 ("1001"), "U:1:1001", a
// SteamID64 ("76561197960266729") or "STEAM_1:1:500". Team values: A, B or empty.
type PlayerDirectory struct {
	Players   map[uint32]DirEntry
	TeamNames map[TeamID]string
}

// ParseSteamID accepts the usual notations and returns the SteamID3 account number.
func ParseSteamID(s string) (uint32, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	switch {
	case strings.HasPrefix(strings.ToUpper(s), "U:1:"):
		s = s[4:]
	case strings.HasPrefix(strings.ToUpper(s), "STEAM_"):
		p := strings.Split(s[6:], ":")
		if len(p) != 3 {
			return 0, false
		}
		y, err1 := strconv.ParseUint(p[1], 10, 32)
		z, err2 := strconv.ParseUint(p[2], 10, 32)
		if err1 != nil || err2 != nil || y > 1 || z > (1<<31-1) {
			return 0, false
		}
		return uint32(z*2 + y), true
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n == 0 {
		return 0, false
	}
	const base64 = 76561197960265728
	if n > base64 {
		n -= base64
	}
	if n > 1<<32-1 {
		return 0, false
	}
	return uint32(n), true
}

func parseTeam(s string) (TeamID, bool) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "A", "1":
		return TeamA, true
	case "B", "2":
		return TeamB, true
	case "", "-":
		return "", true
	}
	return "", false
}

// ReadPlayersINI parses spelers.ini. Unknown keys are ignored; malformed lines
// produce an error that names the line, but all valid entries are returned.
func ReadPlayersINI(r io.Reader) (PlayerDirectory, error) {
	d := PlayerDirectory{Players: map[uint32]DirEntry{}, TeamNames: map[TeamID]string{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	var errs []error
	section := ""
	var cur uint32
	ln := 0
	for sc.Scan() {
		ln++
		line := sc.Text()
		if ln == 1 {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		line = strings.TrimSpace(line)
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		if line[0] == '[' && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
		} else {
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				errs = append(errs, fmt.Errorf("regel %d: '=' ontbreekt", ln))
				continue
			}
			k = strings.ToLower(strings.TrimSpace(k))
			v = strings.TrimSpace(v)
			if strings.EqualFold(section, "teams") {
				if t, ok := parseTeam(k); ok && t != "" {
					d.TeamNames[t] = v
				}
				continue
			}
			if cur == 0 {
				errs = append(errs, fmt.Errorf("regel %d: geen geldige Steam-ID in sectie [%s]", ln, section))
				continue
			}
			e := d.Players[cur]
			switch k {
			case "naam", "name":
				e.Name = v
			case "team":
				t, ok := parseTeam(v)
				if !ok {
					errs = append(errs, fmt.Errorf("regel %d: team %q (gebruik A, B of leeg)", ln, v))
				}
				e.Team = t
			}
			d.Players[cur] = e
			continue
		}
		cur = 0
		if !strings.EqualFold(section, "teams") {
			id, ok := ParseSteamID(section)
			if !ok {
				errs = append(errs, fmt.Errorf("regel %d: ongeldige Steam-ID %q", ln, section))
				continue
			}
			cur = id
			if _, ok := d.Players[id]; !ok {
				d.Players[id] = DirEntry{}
			}
		}
	}
	if err := sc.Err(); err != nil {
		errs = append(errs, err)
	}
	return d, errors.Join(errs...)
}

// WriteINI writes the directory in spelers.ini format (UTF-8, CRLF, sorted by Steam-ID).
func (d PlayerDirectory) WriteINI(w io.Writer) error {
	var b bytes.Buffer
	nl := "\r\n"
	b.WriteString("; LieLoLan spelers: Steam-ID -> naam en vast team (A/B, of leeg)." + nl)
	b.WriteString("; Steam-ID mag ook als 7656119... (SteamID64) of STEAM_1:x:y." + nl + nl)
	b.WriteString("[teams]" + nl)
	for _, t := range []TeamID{TeamA, TeamB} {
		b.WriteString(string(t) + " = " + oneLine(d.TeamNames[t]) + nl)
	}
	ids := make([]uint32, 0, len(d.Players))
	for id := range d.Players {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		e := d.Players[id]
		fmt.Fprintf(&b, "%s[U:1:%d]%snaam = %s%steam = %s%s", nl, id, nl, oneLine(e.Name), nl, e.Team, nl)
	}
	_, err := w.Write(b.Bytes())
	return err
}

func oneLine(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(s))
}

// LoadPlayersINI reads path; a missing file gives an empty directory without error.
func LoadPlayersINI(path string) (PlayerDirectory, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return PlayerDirectory{Players: map[uint32]DirEntry{}, TeamNames: map[TeamID]string{}}, nil
	}
	if err != nil {
		return PlayerDirectory{}, err
	}
	defer f.Close()
	return ReadPlayersINI(f)
}

// SavePlayersINI writes path atomically (temp file + rename).
func SavePlayersINI(path string, d PlayerDirectory) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".spelers-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := d.WriteINI(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
