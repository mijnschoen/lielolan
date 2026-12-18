// Package vote runs a chat vote on the CS2 server (PLAN.md §1 "Map-vote
// (chat)"): the tool posts the options with "say", counts "!<nr>" chat lines
// from the live HTTP log stream (one vote per Steam-ID, the last one counts,
// bots do not count), announces the result and then switches to the winner via
// control (stage 1 → wait → stage 2 → log setup).
//
// The vote logic (Session) is pure: it gets chat events and the current time
// and returns the chat lines to send. Runner adds a clock, a mutex and the
// side effects (say, switch); tests drive it with a fake clock.
package vote

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"lielolan/cs2tui/internal/control"
	"lielolan/cs2tui/internal/presets"
)

// Kind is the sort of vote.
type Kind int

const (
	// KindMap: a new map within the current mode (soort a).
	KindMap Kind = iota
	// KindPackage: mode + map from the editable package list (soort b).
	KindPackage
)

// Label is the Dutch name of the kind.
func (k Kind) Label() string {
	if k == KindPackage {
		return "modus + map (pakketten)"
	}
	return "nieuwe map (huidige modus)"
}

// Limits on the number of options.
const (
	MinOptions = 2
	MaxOptions = 5
)

// Option is one choice in a vote: a mode from presets plus a map.
type Option struct {
	Label   string // name in the chat (made ASCII when sent)
	ModeKey string // presets menu key "1".."7"
	Map     string
	FunKey  string // mode 5 (fun round): presets.Fun key
	Players int    // mode 7 (Retakes): 4..8
	Current bool   // this is the map/package being played now (tie-break, no switch)
}

// Validate checks that the option can be executed.
func (o Option) Validate() error {
	_, _, err := o.Resolve()
	return err
}

// Resolve returns the presets mode and rule parameters of the option.
func (o Option) Resolve() (presets.Mode, presets.RuleParams, error) {
	var p presets.RuleParams
	m, ok := presets.ModeByKey(o.ModeKey)
	if !ok || m.Maps == nil {
		return m, p, fmt.Errorf("onbekende modus %q (gebruik 1-7)", o.ModeKey)
	}
	if !control.ValidMap(o.Map) {
		return m, p, fmt.Errorf("ongeldige map %q", o.Map)
	}
	switch o.ModeKey {
	case presets.ModeFun.Key:
		f, ok := presets.FindOption(presets.Fun, o.FunKey)
		if !ok {
			return m, p, fmt.Errorf("fun-ronde %q bestaat niet (1-%d)", o.FunKey, len(presets.Fun))
		}
		p.FunCmd = f.Cmd
	case presets.ModeRetakes.Key:
		if o.Players < 4 || o.Players > 8 {
			return m, p, fmt.Errorf("Retakes: aantal spelers %d (moet 4-8 zijn)", o.Players)
		}
		p.Players = o.Players
	}
	return m, p, nil
}

// Extra is the extra field of the package file (fun key or player count).
func (o Option) Extra() string {
	switch o.ModeKey {
	case presets.ModeFun.Key:
		return o.FunKey
	case presets.ModeRetakes.Key:
		return strconv.Itoa(o.Players)
	}
	return ""
}

// Describe is a short Dutch description for the UI.
func (o Option) Describe() string {
	s := modeName(o.ModeKey) + " op " + o.Map
	switch o.ModeKey {
	case presets.ModeFun.Key:
		if f, ok := presets.FindOption(presets.Fun, o.FunKey); ok {
			s = "Fun (" + f.Name + ") op " + o.Map
		}
	case presets.ModeRetakes.Key:
		s = fmt.Sprintf("Retakes %d spelers op %s", o.Players, o.Map)
	}
	return s
}

func modeName(key string) string {
	switch key {
	case "1":
		return "Competitive 24"
	case "2":
		return "Competitive 16"
	case "3":
		return "Arms Race"
	case "4":
		return "Deathmatch"
	case "5":
		return "Fun-ronde"
	case "6":
		return "Wingman"
	case "7":
		return "Retakes"
	}
	return "Modus " + key
}

// MapOptions builds the options for a vote of kind a: the maps of the mode,
// recommended first. With includeCurrent and a known current map in the list,
// that map comes first and is marked Current. n is the number of options
// (clamped to 2..5). base supplies FunKey/Players for modes 5 and 7.
func MapOptions(mode presets.Mode, current string, includeCurrent bool, n int, base Option) []Option {
	n = max(MinOptions, min(MaxOptions, n))
	var out []Option
	add := func(mp string, cur bool) {
		o := base
		o.ModeKey, o.Map, o.Label, o.Current = mode.Key, mp, mp, cur
		out = append(out, o)
	}
	if includeCurrent && current != "" {
		for _, mp := range mode.Maps {
			if mp == current {
				add(mp, true)
				break
			}
		}
	}
	for _, mp := range mode.Maps {
		if len(out) >= n {
			break
		}
		if mp == current {
			continue
		}
		add(mp, false)
	}
	return out
}

// DefaultPackages is the starting list for kind b (written to the package file
// when it does not exist yet).
func DefaultPackages() []Option {
	return []Option{
		{Label: "4v4 comp Inferno", ModeKey: "1", Map: "de_inferno"},
		{Label: "4v4 comp Mirage", ModeKey: "1", Map: "de_mirage"},
		{Label: "Kort comp Dust2", ModeKey: "2", Map: "de_dust2"},
		{Label: "Arms Race Baggage", ModeKey: "3", Map: "ar_baggage"},
		{Label: "Messen op Office", ModeKey: "5", Map: "cs_office", FunKey: "1"},
		{Label: "Deathmatch Dust2", ModeKey: "4", Map: "de_dust2"},
		{Label: "Zeus-feest op Italy", ModeKey: "5", Map: "cs_italy", FunKey: "4"},
		{Label: "Maanlanding op Vertigo", ModeKey: "5", Map: "de_vertigo", FunKey: "5"},
	}
}

// PackagesFileName is the package list in the data dir.
const PackagesFileName = "stempakketten.txt"

const packagesHeader = "# LieLoLan stempakketten (soort b van de stemming)\r\n" +
	"# naam | modus | map | extra\r\n" +
	"# modus = menutoets: 1 comp 24, 2 comp 16, 3 Arms Race, 4 Deathmatch, 5 fun-ronde, 6 Wingman, 7 Retakes\r\n" +
	"# extra = bij 5 de fun-ronde (1-6), bij 7 het aantal spelers (4-8)\r\n"

// FormatPackages writes the package list as text (CRLF).
func FormatPackages(list []Option) string {
	var b strings.Builder
	b.WriteString(packagesHeader)
	for _, o := range list {
		fmt.Fprintf(&b, "%s | %s | %s", cleanField(o.Label), o.ModeKey, o.Map)
		if x := o.Extra(); x != "" {
			fmt.Fprintf(&b, " | %s", x)
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

func cleanField(s string) string {
	return strings.TrimSpace(strings.NewReplacer("|", "/", "\r", " ", "\n", " ").Replace(s))
}

// ParsePackage parses one line "naam | modus | map | extra".
func ParsePackage(line string) (Option, error) {
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	if len(parts) < 3 || len(parts) > 4 || parts[0] == "" {
		return Option{}, errors.New("verwacht: naam | modus | map | extra")
	}
	o := Option{Label: parts[0], ModeKey: parts[1], Map: parts[2]}
	if len(parts) == 4 && parts[3] != "" {
		switch o.ModeKey {
		case presets.ModeFun.Key:
			o.FunKey = parts[3]
		case presets.ModeRetakes.Key:
			n, err := strconv.Atoi(parts[3])
			if err != nil {
				return o, fmt.Errorf("aantal spelers %q", parts[3])
			}
			o.Players = n
		}
	}
	return o, o.Validate()
}

// ParsePackages reads a package list; bad lines are skipped and reported.
func ParsePackages(text string) (list []Option, problems []string) {
	sc := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	n := 0
	for sc.Scan() {
		n++
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, ";") {
			continue
		}
		o, err := ParsePackage(l)
		if err != nil {
			problems = append(problems, fmt.Sprintf("regel %d: %v", n, err))
			continue
		}
		list = append(list, o)
	}
	return list, problems
}

// LoadPackages reads the package file; a missing file gives the defaults
// (and writes them).
func LoadPackages(path string) ([]Option, []string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		def := DefaultPackages()
		return def, nil, SavePackages(path, def)
	}
	if err != nil {
		return DefaultPackages(), nil, err
	}
	list, problems := ParsePackages(string(data))
	return list, problems, nil
}

// SavePackages writes the package file.
func SavePackages(path string, list []Option) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(FormatPackages(list)), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
