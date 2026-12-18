package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"lielolan/cs2tui/internal/presets"
	"lielolan/cs2tui/internal/vote"
)

// voteScreen is the state of the Stemming screen while no vote runs.
type voteScreen struct {
	inited   bool
	kind     vote.Kind
	sel      int
	base     vote.Option     // kind a: mode (ModeKey, FunKey, Players)
	current  string          // kind a: current map (from the log stream or the last switch)
	checkedA map[string]bool // kind a: chosen maps
	checkedB map[int]bool    // kind b: chosen packages (index)
	durSec   int
}

func (m *Model) voteInit() {
	v := &m.vs
	if v.inited {
		if cur, _ := m.app.Current(); cur.Map != "" {
			v.current = cur.Map
		}
		return
	}
	v.inited = true
	v.durSec = 30
	cur, _ := m.app.Current()
	v.current = cur.Map
	if mo, ok := presets.ModeByKey(cur.ModeKey); ok && mo.Maps != nil {
		v.base = cur
	} else {
		v.base = vote.Option{ModeKey: presets.ModeComp24.Key}
	}
	m.voteResetA()
	v.checkedB = map[int]bool{}
	for i := range min(4, len(m.app.Packages())) {
		v.checkedB[i] = true
	}
}

func (m *Model) voteMode() presets.Mode {
	mo, ok := presets.ModeByKey(m.vs.base.ModeKey)
	if !ok || mo.Maps == nil {
		return presets.ModeComp24
	}
	return mo
}

// voteResetA chooses the default maps: the current one (if in the list) and
// the recommended ones, 4 in total.
func (m *Model) voteResetA() {
	v := &m.vs
	v.checkedA = map[string]bool{}
	for _, o := range vote.MapOptions(m.voteMode(), v.current, true, 4, v.base) {
		v.checkedA[o.Map] = true
	}
	v.sel = 0
}

// voteOptions returns the options to vote on (in chat order).
func (m *Model) voteOptions() []vote.Option {
	v := &m.vs
	var out []vote.Option
	if v.kind == vote.KindMap {
		mo := m.voteMode()
		var cur []vote.Option
		for _, mp := range mo.Maps {
			if !v.checkedA[mp] {
				continue
			}
			o := v.base
			o.ModeKey, o.Map, o.Label, o.Current = mo.Key, mp, mp, mp == v.current
			if o.Current {
				cur = append(cur, o)
			} else {
				out = append(out, o)
			}
		}
		return append(cur, out...)
	}
	pk := m.app.Packages()
	cur, _ := m.app.Current()
	for i, p := range pk {
		if v.checkedB[i] {
			p.Current = cur.Map != "" && p.Map == cur.Map && p.ModeKey == cur.ModeKey && p.FunKey == cur.FunKey && p.Players == cur.Players
			out = append(out, p)
		}
	}
	return out
}

// voteItems is the number of rows in the option list (not running).
func (m *Model) voteItems() int {
	if m.vs.kind == vote.KindMap {
		return len(m.voteMode().Maps)
	}
	return len(m.app.Packages())
}

func (m *Model) voteKey(s string) tea.Cmd {
	m.voteInit()
	sn := m.app.Vote.Snapshot()
	if sn.Active && sn.Phase.Active() {
		return m.voteRunningKey(s, sn)
	}
	v := &m.vs
	n := m.voteItems()
	switch s {
	case "up":
		if v.sel > 0 {
			v.sel--
		}
	case "down":
		if v.sel < n-1 {
			v.sel++
		}
	case "k", "K":
		if v.kind == vote.KindMap {
			v.kind = vote.KindPackage
		} else {
			v.kind = vote.KindMap
		}
		v.sel = 0
	case "space", " ":
		m.voteToggle()
	case "m", "M":
		if v.kind == vote.KindMap {
			m.votePickMode()
		}
	case "h", "H": // back to the current mode and map
		cur, _ := m.app.Current()
		v.current = cur.Map
		if mo, ok := presets.ModeByKey(cur.ModeKey); ok && mo.Maps != nil {
			v.base = cur
		}
		m.voteResetA()
	case "d", "D":
		m.input("Duur van de stemming in seconden (10-300)", strconv.Itoa(v.durSec), func(t string) tea.Cmd {
			n, err := strconv.Atoi(t)
			if err != nil || n < 10 || n > 300 {
				m.flash = "Ongeldige duur: " + t
				return nil
			}
			v.durSec = n
			return nil
		})
	case "enter", "g", "G":
		opts := m.voteOptions()
		if len(opts) < vote.MinOptions || len(opts) > vote.MaxOptions {
			m.flash = fmt.Sprintf("Kies %d tot %d opties (spatie); nu %d.", vote.MinOptions, vote.MaxOptions, len(opts))
			return nil
		}
		if err := m.app.StartVote(v.kind, opts, time.Duration(v.durSec)*time.Second); err != nil {
			m.flash = "Stemming niet gestart: " + err.Error()
			return nil
		}
		m.vs.sel = 0
		m.flash = "Stemming gestart."
	case "n", "N":
		if v.kind == vote.KindPackage {
			m.voteEditPackage(-1)
		}
	case "r", "R":
		if v.kind == vote.KindPackage && v.sel < n {
			m.voteEditPackage(v.sel)
		}
	case "x", "X", "delete":
		if v.kind == vote.KindPackage && v.sel < n {
			pk := m.app.Packages()
			i := v.sel
			m.confirm("Pakket \""+pk[i].Label+"\" verwijderen?", func() tea.Cmd {
				pk = append(pk[:i], pk[i+1:]...)
				m.saveVotePackages(pk, i, -1)
				return nil
			})
		}
	}
	return nil
}

func (m *Model) voteToggle() {
	v := &m.vs
	if v.kind == vote.KindMap {
		maps := m.voteMode().Maps
		if v.sel >= len(maps) {
			return
		}
		mp := maps[v.sel]
		if !v.checkedA[mp] && len(m.voteOptions()) >= vote.MaxOptions {
			m.flash = fmt.Sprintf("Hooguit %d opties.", vote.MaxOptions)
			return
		}
		v.checkedA[mp] = !v.checkedA[mp]
		return
	}
	if v.sel >= m.voteItems() {
		return
	}
	if !v.checkedB[v.sel] && len(m.voteOptions()) >= vote.MaxOptions {
		m.flash = fmt.Sprintf("Hooguit %d opties.", vote.MaxOptions)
		return
	}
	v.checkedB[v.sel] = !v.checkedB[v.sel]
}

func (m *Model) votePickMode() {
	keys := []string{"1", "2", "3", "4", "5", "6", "7"}
	items := make([]string, len(keys))
	for i, k := range keys {
		items[i] = menuLabel(k)
	}
	m.list("Stemming soort a: maps uit welke modus?", items, func(i int) tea.Cmd {
		k := keys[i]
		set := func(o vote.Option) tea.Cmd {
			m.vs.base = o
			m.voteResetA()
			return nil
		}
		switch k {
		case presets.ModeFun.Key:
			fi := make([]string, len(presets.Fun))
			for j, f := range presets.Fun {
				fi[j] = f.Name
			}
			m.list("Welke fun-ronde?", fi, func(j int) tea.Cmd { return set(vote.Option{ModeKey: k, FunKey: presets.Fun[j].Key}) })
		case presets.ModeRetakes.Key:
			pi := []string{"4 spelers", "5 spelers", "6 spelers", "7 spelers", "8 spelers"}
			m.list("Retakes: hoeveel spelers?", pi, func(j int) tea.Cmd { return set(vote.Option{ModeKey: k, Players: 4 + j}) })
		default:
			return set(vote.Option{ModeKey: k})
		}
		return nil
	})
}

func (m *Model) voteEditPackage(i int) {
	pk := m.app.Packages()
	initial := ""
	title := "Nieuw pakket: naam | modus (1-7) | map | extra (fun 1-6 / spelers 4-8)"
	if i >= 0 {
		p := pk[i]
		initial = p.Label + " | " + p.ModeKey + " | " + p.Map
		if x := p.Extra(); x != "" {
			initial += " | " + x
		}
		title = "Pakket bewerken: naam | modus (1-7) | map | extra"
	}
	m.input(title, initial, func(t string) tea.Cmd {
		o, err := vote.ParsePackage(t)
		if err != nil {
			m.flash = "Pakket ongeldig: " + err.Error()
			return nil
		}
		if i >= 0 {
			pk[i] = o
			m.saveVotePackages(pk, -1, -1)
		} else {
			pk = append(pk, o)
			m.saveVotePackages(pk, -1, len(pk)-1)
		}
		return nil
	})
}

// saveVotePackages saves the list; removed = deleted index (checks shift),
// added = new index (checked if room).
func (m *Model) saveVotePackages(pk []vote.Option, removed, added int) {
	v := &m.vs
	if removed >= 0 {
		nc := map[int]bool{}
		for k, on := range v.checkedB {
			switch {
			case k < removed:
				nc[k] = on
			case k > removed:
				nc[k-1] = on
			}
		}
		v.checkedB = nc
		if v.sel >= len(pk) && v.sel > 0 {
			v.sel--
		}
	}
	if err := m.app.SetPackages(pk); err != nil {
		m.flash = "Opslaan mislukt: " + err.Error()
		return
	}
	if added >= 0 && len(m.voteOptions()) < vote.MaxOptions {
		v.checkedB[added] = true
	}
	m.flash = "Opgeslagen in " + vote.PackagesFileName + "."
}

func (m *Model) voteRunningKey(s string, sn vote.Snapshot) tea.Cmd {
	v := &m.vs
	switch s {
	case "up":
		if v.sel > 0 {
			v.sel--
		}
	case "down":
		if v.sel < len(sn.Options)-1 {
			v.sel++
		}
	case "+", "=":
		if sn.Phase == vote.PhaseRunning {
			m.app.Vote.AddManual(v.sel, 1)
		}
	case "-", "_":
		if sn.Phase == vote.PhaseRunning {
			m.app.Vote.AddManual(v.sel, -1)
		}
	case "enter":
		if sn.Phase == vote.PhaseRunning && v.sel < len(sn.Options) {
			i := v.sel
			m.confirm(fmt.Sprintf("Direct kiezen: !%d %s? (wissel na 5 s)", i+1, sn.Options[i].Label), func() tea.Cmd {
				m.app.Vote.Decide(i)
				return nil
			})
		}
	case "x", "X", "a", "A":
		if sn.Phase == vote.PhaseRunning || sn.Phase == vote.PhaseAnnounced {
			m.confirm("Stemming afbreken?", func() tea.Cmd {
				m.app.Vote.Cancel()
				m.flash = "Stemming afgebroken."
				return nil
			})
		}
	}
	return nil
}

func (m *Model) voteLines() []string {
	m.voteInit()
	sn := m.app.Vote.Snapshot()
	var lines []string
	if !m.app.StreamOK() {
		lines = append(lines,
			stErr.Render("Geen live logstroom (nog nooit of > 2 min geleden een logregel): stemmen in de chat worden niet gezien."),
			stErr.Render("Controleer Instellingen/Log (L = logsetup). Je kunt wel starten en stemmen met +/- invoeren, of met Enter direct kiezen."), "")
	}
	if sn.Active && sn.Phase.Active() {
		return append(lines, m.voteRunningLines(sn)...)
	}
	if sn.Active {
		res := "Vorige stemming: " + sn.Phase.Label()
		if sn.Winner >= 0 && sn.Winner < len(sn.Options) {
			res += fmt.Sprintf(" - winnaar !%d %s (%s)", sn.Winner+1, sn.Options[sn.Winner].Label, sn.Reason)
		}
		if sn.Err != nil {
			res += ": " + sn.Err.Error()
		}
		lines = append(lines, stDim.Render(res), "")
	}
	v := &m.vs
	kindA, kindB := stTabOff.Render("a: nieuwe map (huidige modus)"), stTabOff.Render("b: modus + map (pakketten)")
	if v.kind == vote.KindMap {
		kindA = stTabOn.Render("a: nieuwe map (huidige modus)")
	} else {
		kindB = stTabOn.Render("b: modus + map (pakketten)")
	}
	lines = append(lines, "Soort: "+kindA+" "+kindB+fmt.Sprintf("   Duur: %d s", v.durSec))
	chosen := len(m.voteOptions())
	if v.kind == vote.KindMap {
		mo := m.voteMode()
		desc := menuLabel(mo.Key)
		if mo.Key == presets.ModeFun.Key || mo.Key == presets.ModeRetakes.Key {
			o := v.base
			o.Map = "..."
			desc = o.Describe()
		}
		cur := v.current
		if cur == "" {
			cur = "onbekend"
		}
		_, known := m.app.Current()
		guess := ""
		if !known {
			guess = " (aangenomen; kies met M)"
		}
		lines = append(lines, fmt.Sprintf("Modus: %s%s   Huidige map: %s", desc, guess, cur),
			stHead.Render(fmt.Sprintf("Maps (%d gekozen, %d-%d):", chosen, vote.MinOptions, vote.MaxOptions)))
		for i, mp := range mo.Maps {
			box := "[ ]"
			if v.checkedA[mp] {
				box = "[x]"
			}
			l := box + " " + mp
			if i < mo.Rec {
				l += stDim.Render("  (aanrader)")
			}
			if mp == v.current {
				l += stDim.Render("  (huidige)")
			}
			lines = append(lines, m.voteRow(i == v.sel, l))
		}
	} else {
		pk := m.app.Packages()
		lines = append(lines, "", stHead.Render(fmt.Sprintf("Pakketten (%d gekozen, %d-%d) uit %s:", chosen, vote.MinOptions, vote.MaxOptions, vote.PackagesFileName)))
		if len(pk) == 0 {
			lines = append(lines, "  (geen pakketten; N = nieuw)")
		}
		for i, p := range pk {
			box := "[ ]"
			if v.checkedB[i] {
				box = "[x]"
			}
			lines = append(lines, m.voteRow(i == v.sel, fmt.Sprintf("%s %-26s %s", box, p.Label, stDim.Render(p.Describe()))))
		}
	}
	lines = append(lines, "", stDim.Render("In de chat: Typ !1 t/m !N. Een stem per Steam-ID (de laatste telt), bots tellen niet."),
		stDim.Render("Gelijkspel: de huidige map blijft als die meedoet, anders beslist het lot. Na de uitslag 5 s, dan de wissel."))
	return lines
}

func (m *Model) voteRow(sel bool, l string) string {
	if sel {
		return stSel.Render("> ") + l
	}
	return "  " + l
}

func (m *Model) voteRunningLines(sn vote.Snapshot) []string {
	var lines []string
	head := "Stemming (" + sn.Kind.Label() + "): " + sn.Phase.Label()
	switch sn.Phase {
	case vote.PhaseRunning:
		head += fmt.Sprintf(", nog %d s", int((sn.Left+time.Second-1)/time.Second))
	case vote.PhaseAnnounced:
		head += fmt.Sprintf(", over %d s", int((sn.SwitchIn+time.Second-1)/time.Second))
	}
	lines = append(lines, stHead.Render(head), "")
	total := 0
	for _, t := range sn.Tally {
		total += t
	}
	for i, o := range sn.Options {
		bar := strings.Repeat("#", min(30, sn.Tally[i]*3))
		l := fmt.Sprintf("!%d %-26s %2d %s", i+1, o.Label, sn.Tally[i], stAccent.Render(bar))
		if o.Current {
			l += stDim.Render("  (huidige)")
		}
		if i == sn.Winner {
			l += stOK.Render("  WINNAAR")
		}
		lines = append(lines, m.voteRow(i == m.vs.sel, l))
	}
	lines = append(lines, "", fmt.Sprintf("Stemmen: %d", total))
	if sn.Winner >= 0 {
		lines = append(lines, "Uitslag: "+sn.Options[sn.Winner].Label+" ("+sn.Reason+")")
	}
	if len(sn.Voters) > 0 {
		names := make([]string, 0, len(sn.Voters))
		for n := range sn.Voters {
			names = append(names, n)
		}
		sort.Strings(names)
		parts := make([]string, len(names))
		for i, n := range names {
			parts[i] = fmt.Sprintf("%s !%d", n, sn.Voters[n]+1)
		}
		lines = append(lines, stDim.Render("Chat: "+strings.Join(parts, ", ")))
	}
	return lines
}

func (m *Model) voteHelp() string {
	sn := m.app.Vote.Snapshot()
	if sn.Active && sn.Phase.Active() {
		return "op/neer   +/- = stem erbij/eraf (handmatig)   Enter = deze direct kiezen   X = afbreken   Tab/F1-F7 = scherm"
	}
	if m.vs.kind == vote.KindMap {
		return "K = soort   op/neer + spatie = kiezen   M = modus   H = huidige map   D = duur   G/Enter = start   Tab/F1-F7 = scherm"
	}
	return "K = soort   op/neer + spatie = kiezen   N = nieuw   R = bewerken   X = weg   D = duur   G/Enter = start   Tab/F1-F7"
}
