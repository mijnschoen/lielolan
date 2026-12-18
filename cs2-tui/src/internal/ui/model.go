package ui

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"lielolan/cs2tui/internal/config"
	"lielolan/cs2tui/internal/control"
	"lielolan/cs2tui/internal/presets"
	"lielolan/cs2tui/internal/server"
	"lielolan/cs2tui/internal/stats"
	"lielolan/cs2tui/internal/vote"
)

// Screens (tabs).
const (
	TabControl = iota
	TabLive
	TabStats
	TabPlayers
	TabSettings
	TabLog
	TabVote
)

// TabNames are the tab titles (F1..F7).
var TabNames = []string{"Bediening", "Live", "Statistieken", "Spelers", "Instellingen", "Log", "Stemming"}

type tickMsg time.Time

type statsMsg struct {
	m       *stats.Model
	changed bool
}

type actionMsg struct {
	label string
	out   string
	err   error
}

// Dialog kinds.
const (
	dlgConfirm = iota
	dlgList
	dlgInput
)

type dialog struct {
	kind     int
	title    string
	items    []string
	sel      int
	input    string
	onYes    func() tea.Cmd
	onPick   func(i int) tea.Cmd
	onSubmit func(s string) tea.Cmd
}

// Model is the Bubble Tea model.
type Model struct {
	app      *App
	tab      int
	width    int
	height   int
	sm       *stats.Model
	building bool
	dlg      *dialog
	flash    string
	quitting bool
	tick     time.Duration

	// Statistieken
	stKind  int
	stIdx   int
	stTeams bool
	stSort  int
	stAsc   bool

	plSel  int
	setSel int

	vs voteScreen // Stemming
}

var scopeKinds = []stats.ScopeKind{stats.ScopeMatch, stats.ScopeRound, stats.ScopeSeries, stats.ScopeDay, stats.ScopeWeekend}

// NewModel creates the TUI model for a started App.
func NewModel(a *App) *Model {
	return &Model{app: a, tab: TabControl, width: 100, height: 30, tick: 500 * time.Millisecond, stSort: sortKeyIndex(stats.SortKills)}
}

// Tab returns the active tab (for tests).
func (m *Model) Tab() int { return m.tab }

func (m *Model) tickCmd() tea.Cmd {
	return tea.Tick(m.tick, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) rebuildCmd(force bool) tea.Cmd {
	m.building = true
	a := m.app
	return func() tea.Msg {
		sm, ch := a.Rebuild(force)
		return statsMsg{sm, ch}
	}
}

// Init starts the tick and the first stats build.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.tickCmd(), m.rebuildCmd(false))
}

// Update handles a message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		if m.quitting {
			return m, nil
		}
		cmds := []tea.Cmd{m.tickCmd()}
		if !m.building {
			cmds = append(cmds, m.rebuildCmd(false))
		}
		return m, tea.Batch(cmds...)
	case statsMsg:
		m.building = false
		if msg.m != nil {
			m.sm = msg.m
		}
	case actionMsg:
		m.app.busy.Add(-1)
		m.finishAction(msg)
	case tea.PasteMsg:
		if m.dlg != nil && m.dlg.kind == dlgInput {
			m.dlg.input += strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(msg.Content)
		}
	case tea.KeyPressMsg:
		return m, m.key(msg)
	}
	return m, nil
}

func (m *Model) finishAction(msg actionMsg) {
	if out := strings.TrimSpace(msg.out); out != "" {
		lines := strings.Split(out, "\n")
		if len(lines) > 40 {
			lines = append(lines[:40], fmt.Sprintf("... (%d regels meer)", len(lines)-40))
		}
		m.app.Log.Add(KindRCON, "%s", strings.Join(lines, "\n"))
	}
	if msg.err != nil {
		m.app.Log.Add(KindError, "%s mislukt: %v", msg.label, msg.err)
		m.flash = msg.label + " mislukt: " + shorten(msg.err.Error(), 60)
		return
	}
	m.app.Log.Add(KindInfo, "%s: klaar.", msg.label)
	m.flash = msg.label + ": klaar."
}

// run starts a long action in a tea.Cmd (never blocking the UI).
func (m *Model) run(label string, f func(ctx context.Context) (string, error)) tea.Cmd {
	a := m.app
	a.busy.Add(1)
	a.Log.Add(KindInfo, "%s ...", label)
	m.flash = label + " ..."
	return func() tea.Msg {
		out, err := f(a.Context())
		return actionMsg{label: label, out: out, err: err}
	}
}

func (m *Model) progress() control.Progress {
	log := m.app.Log
	return func(ph control.Phase, msg string) {
		k := KindProgress
		if ph == control.PhaseWarning {
			k = KindError
		}
		log.Add(k, "%s", msg)
	}
}

func (m *Model) key(k tea.KeyPressMsg) tea.Cmd {
	s := k.String()
	if s == "ctrl+c" {
		m.quitting = true
		return tea.Quit
	}
	if m.dlg != nil {
		return m.dialogKey(k)
	}
	switch s {
	case "tab":
		m.tab = (m.tab + 1) % len(TabNames)
		return nil
	case "shift+tab":
		m.tab = (m.tab + len(TabNames) - 1) % len(TabNames)
		return nil
	case "f1", "f2", "f3", "f4", "f5", "f6", "f7":
		m.tab = int(s[1] - '1')
		return nil
	case "q", "Q":
		m.quitting = true
		return tea.Quit
	case "e", "E":
		if m.tab != TabSettings {
			return m.run("Exporteren", func(context.Context) (string, error) { return m.app.Export() })
		}
	}
	switch m.tab {
	case TabControl:
		return m.controlKey(strings.ToLower(s))
	case TabStats:
		return m.statsKey(s)
	case TabPlayers:
		return m.playersKey(s)
	case TabSettings:
		return m.settingsKey(s)
	case TabLog:
		return m.logKey(strings.ToLower(s))
	case TabVote:
		return m.voteKey(s)
	}
	return nil
}

func (m *Model) dialogKey(k tea.KeyPressMsg) tea.Cmd {
	d := m.dlg
	s := k.String()
	if s == "esc" {
		m.dlg = nil
		m.flash = "Geannuleerd."
		return nil
	}
	switch d.kind {
	case dlgConfirm:
		switch strings.ToLower(s) {
		case "j", "y", "enter":
			m.dlg = nil
			return d.onYes()
		case "n":
			m.dlg = nil
			m.flash = "Geannuleerd."
		}
	case dlgList:
		switch s {
		case "up", "k":
			if d.sel > 0 {
				d.sel--
			}
		case "down", "j":
			if d.sel < len(d.items)-1 {
				d.sel++
			}
		case "home":
			d.sel = 0
		case "end":
			d.sel = len(d.items) - 1
		case "pgup":
			d.sel = max(0, d.sel-10)
		case "pgdown":
			d.sel = min(len(d.items)-1, d.sel+10)
		case "enter":
			m.dlg = nil
			return d.onPick(d.sel)
		}
	case dlgInput:
		switch s {
		case "enter":
			m.dlg = nil
			return d.onSubmit(strings.TrimSpace(d.input))
		case "backspace":
			if r := []rune(d.input); len(r) > 0 {
				d.input = string(r[:len(r)-1])
			}
		case "ctrl+u":
			d.input = ""
		default:
			if k.Text != "" {
				d.input += k.Text
			} else if s == "space" {
				d.input += " "
			}
		}
	}
	return nil
}

func (m *Model) confirm(title string, yes func() tea.Cmd) {
	m.dlg = &dialog{kind: dlgConfirm, title: title, onYes: yes}
}

func (m *Model) list(title string, items []string, pick func(int) tea.Cmd) {
	m.dlg = &dialog{kind: dlgList, title: title, items: items, onPick: pick}
}

func (m *Model) input(title, initial string, submit func(string) tea.Cmd) {
	m.dlg = &dialog{kind: dlgInput, title: title, input: initial, onSubmit: submit}
}

// pickMap shows the map list of a mode (recommended first) plus "andere map".
func (m *Model) pickMap(title string, maps []string, rec int, then func(mapName string) tea.Cmd) {
	items := make([]string, 0, len(maps)+1)
	for i, x := range maps {
		if i < rec {
			x += "  (aanrader)"
		}
		items = append(items, x)
	}
	items = append(items, "Andere map typen ...")
	m.list(title, items, func(i int) tea.Cmd {
		if i < len(maps) {
			return then(maps[i])
		}
		m.input("Mapnaam of Workshop-ID", "", func(s string) tea.Cmd {
			if !control.ValidMap(s) {
				m.flash = "Ongeldige mapnaam: " + s
				return nil
			}
			return then(s)
		})
		return nil
	})
}

func (m *Model) controlKey(s string) tea.Cmd {
	a, c := m.app, m.app.Ctrl
	simple := func(label string, f func(ctx context.Context) (string, error)) tea.Cmd { return m.run(label, f) }
	// track remembers mode and map after a successful switch (for the vote).
	track := func(o vote.Option, err error) (string, error) {
		if err == nil {
			a.SetCurrent(o)
		}
		return "", err
	}
	switch s {
	case "h":
		m.confirm("Server starten op DEZE pc? (CS2 moet hier geïnstalleerd zijn)", func() tea.Cmd {
			m.pickMap("Startmap voor de server", presets.MapsComp, presets.RecComp, func(mp string) tea.Cmd {
				return m.run("Server starten ("+mp+")", func(ctx context.Context) (string, error) { return a.StartServer(ctx, mp) })
			})
			return nil
		})
	case "f":
		return m.run("Firewall", func(ctx context.Context) (string, error) { return a.Firewall(ctx) })
	case "i":
		a.Log.Add(KindInfo, "%s", strings.Join(a.InfoLines(), "\n"))
		m.flash = "Info staat hieronder en in het Log."
	case "v":
		m.tab = TabSettings
	case "1", "2", "3", "4", "6":
		mode, _ := presets.ModeByKey(s)
		label := menuLabel(s)
		m.pickMap(label, mode.Maps, mode.Rec, func(mp string) tea.Cmd {
			return m.run(label+" op "+mp, func(ctx context.Context) (string, error) {
				p := m.progress()
				switch s {
				case "1":
					return track(vote.Option{ModeKey: "1", Map: mp}, c.Competitive(ctx, 24, mp, p))
				case "2":
					return track(vote.Option{ModeKey: "2", Map: mp}, c.Competitive(ctx, 16, mp, p))
				case "3":
					return track(vote.Option{ModeKey: "3", Map: mp}, c.ArmsRace(ctx, mp, p))
				case "4":
					return track(vote.Option{ModeKey: "4", Map: mp}, c.Deathmatch(ctx, mp, p))
				default:
					return track(vote.Option{ModeKey: "6", Map: mp}, c.Wingman(ctx, mp, p))
				}
			})
		})
	case "5":
		items := make([]string, len(presets.Fun))
		for i, o := range presets.Fun {
			items[i] = o.Name
		}
		m.list("Welke fun-ronde?", items, func(i int) tea.Cmd {
			o := presets.Fun[i]
			m.pickMap("Map voor "+o.Name, presets.ModeFun.Maps, presets.ModeFun.Rec, func(mp string) tea.Cmd {
				return m.run("Fun-ronde "+o.Name+" op "+mp, func(ctx context.Context) (string, error) {
					return track(vote.Option{ModeKey: "5", Map: mp, FunKey: o.Key}, c.Fun(ctx, o.Key, mp, m.progress()))
				})
			})
			return nil
		})
	case "7":
		items := []string{"4 spelers", "5 spelers", "6 spelers", "7 spelers", "8 spelers"}
		m.list("Retakes: hoeveel spelers?", items, func(i int) tea.Cmd {
			n := 4 + i
			m.pickMap(fmt.Sprintf("Retakes (%d spelers): map", n), presets.MapsRetake, presets.RecRetake, func(mp string) tea.Cmd {
				return m.run(fmt.Sprintf("Retakes %d op %s", n, mp), func(ctx context.Context) (string, error) {
					return track(vote.Option{ModeKey: "7", Map: mp, Players: n}, c.Retakes(ctx, n, mp, m.progress()))
				})
			})
			return nil
		})
	case "8":
		items := make([]string, len(presets.Workshop))
		for i, w := range presets.Workshop {
			items[i] = fmt.Sprintf("%s (%s, %s)", w.Name, w.Kind, w.ID)
		}
		m.list("Workshop-map", items, func(i int) tea.Cmd {
			w := presets.Workshop[i]
			return m.run("Workshop "+w.Name, func(ctx context.Context) (string, error) {
				return "", c.Workshop(ctx, w, m.progress())
			})
		})
	case "o":
		items := make([]string, len(presets.Uneven))
		for i, o := range presets.Uneven {
			items[i] = o.Name
		}
		m.list("Oneven teams", items, func(i int) tea.Cmd {
			o := presets.Uneven[i]
			return m.run("Oneven: "+o.Name, func(ctx context.Context) (string, error) { return c.Uneven(ctx, o.Key) })
		})
	case "w":
		return simple("Warmup stoppen", c.EndWarmup)
	case "p":
		return simple("Pauze", c.Pause)
	case "u":
		return simple("Verder", c.Unpause)
	case "r":
		m.confirm("Wedstrijd herstarten? De score gaat terug naar 0-0.", func() tea.Cmd {
			return simple("Herstart wedstrijd", c.Restart)
		})
	case "s":
		return simple("Teams wisselen", c.SwapTeams)
	case "b":
		return simple("Bots eruit", c.KickBots)
	case "a":
		return simple("Regels opnieuw", c.ReapplyRules)
	case "c":
		m.input("Eigen commando (mag met ; lielo_wait N)", "", func(line string) tea.Cmd {
			if line == "" {
				return nil
			}
			return m.run("Commando", func(ctx context.Context) (string, error) { return c.Custom(ctx, line, m.progress()) })
		})
	case "l":
		return m.run("Logsetup", func(ctx context.Context) (string, error) { a.SendLogSetup(ctx); return "", nil })
	}
	return nil
}

func menuLabel(key string) string {
	for _, it := range presets.Menu {
		if it.Key == key {
			return it.Label
		}
	}
	return key
}

// scopes lists the selectable scopes for the current kind.
func (m *Model) scopes() []stats.Scope {
	if m.sm == nil {
		return nil
	}
	k := scopeKinds[m.stKind]
	if k != stats.ScopeRound {
		return m.sm.Scopes(k)
	}
	var out []stats.Scope
	for _, x := range m.sm.Matches {
		if x.Status != stats.StatusManual {
			out = append(out, m.sm.RoundScopes(x.ID)...)
		}
	}
	return out
}

func (m *Model) statsKey(s string) tea.Cmd {
	switch s {
	case "c", "C":
		return m.run("Kopiëren", func(context.Context) (string, error) { return m.app.CopySummary() })
	case "left":
		m.stKind = (m.stKind + len(scopeKinds) - 1) % len(scopeKinds)
		m.stIdx = len(m.scopes()) - 1
	case "right":
		m.stKind = (m.stKind + 1) % len(scopeKinds)
		m.stIdx = len(m.scopes()) - 1
	case "up":
		if m.stIdx > 0 {
			m.stIdx--
		}
	case "down":
		if m.stIdx < len(m.scopes())-1 {
			m.stIdx++
		}
	case "t":
		m.stTeams = !m.stTeams
	case "s":
		m.stSort = (m.stSort + 1) % len(playerCols)
	case "S":
		m.stSort = (m.stSort + len(playerCols) - 1) % len(playerCols)
	case "o":
		m.stAsc = !m.stAsc
	case "m", "M":
		m.manualResultDialog()
	case "x", "X":
		m.cancelManualDialog()
	}
	return nil
}

// manualResultDialog asks for a manual match result (LIELO_MANUAL line).
func (m *Model) manualResultDialog() {
	m.input("Handmatige uitslag: map scoreA scoreB [uu:mm], bijv. de_dust2 13 9 of de_dust2 13 9 21:30", "", func(t string) tea.Cmd {
		if t == "" {
			return nil
		}
		mp, sa, sb, at, err := ParseManualInput(t, time.Now())
		if err == nil {
			err = m.app.AddManualResult(mp, sa, sb, at)
		}
		if err != nil {
			m.flash = "Niet opgeslagen: " + err.Error()
			return nil
		}
		m.flash = fmt.Sprintf("Handmatige uitslag %s %d-%d opgeslagen (telt alleen als er geen logdata van die wedstrijd is).", mp, sa, sb)
		return m.rebuildCmd(true)
	})
}

// cancelManualDialog withdraws the selected manual result (match scope).
func (m *Model) cancelManualDialog() {
	sc, ok := m.currentScope()
	if !ok || m.sm == nil || sc.MatchID == "" {
		m.flash = "Kies eerst een handmatige uitslag (soort wedstrijd)."
		return
	}
	for _, x := range m.sm.Matches {
		if x.ID == sc.MatchID && x.Status == stats.StatusManual {
			id := x.ID
			m.confirm("Handmatige uitslag "+id+" intrekken?", func() tea.Cmd {
				if err := m.app.CancelManualResult(id, time.Now()); err != nil {
					m.flash = "Intrekken mislukt: " + err.Error()
					return nil
				}
				m.flash = "Ingetrokken."
				return m.rebuildCmd(true)
			})
			return
		}
	}
	m.flash = "Deze wedstrijd is geen handmatige uitslag."
}

// currentScope returns the selected scope (the newest when out of range).
func (m *Model) currentScope() (stats.Scope, bool) {
	sc := m.scopes()
	if len(sc) == 0 {
		return stats.Scope{}, false
	}
	if m.stIdx < 0 || m.stIdx >= len(sc) {
		m.stIdx = len(sc) - 1
	}
	return sc[m.stIdx], true
}

// playerRow is one line of the Spelers screen.
type playerRow struct {
	id    uint32
	name  string
	team  stats.TeamID // fixed team (spelers.ini)
	seen  stats.TeamID // team in the newest match he played (if not fixed)
	inINI bool
}

func (m *Model) playerRows() []playerRow {
	d := m.app.Players()
	seen := map[uint32]bool{}
	var out []playerRow
	for id, e := range d.Players {
		seen[id] = true
		out = append(out, playerRow{id: id, name: e.Name, team: e.Team, inINI: true})
	}
	if m.sm != nil {
		for _, p := range m.sm.Players {
			if p.IsBot || p.SteamID3 == 0 || seen[p.SteamID3] {
				continue
			}
			seen[p.SteamID3] = true
			out = append(out, playerRow{id: p.SteamID3, name: p.Name})
		}
		for i := range out {
			if out[i].team != "" {
				continue
			}
			pid := stats.HumanID(out[i].id)
			for j := len(m.sm.Matches) - 1; j >= 0; j-- {
				if t := m.sm.Matches[j].Teams[pid]; t != "" {
					out[i].seen = t
					break
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].inINI != out[j].inINI {
			return out[i].inINI
		}
		return strings.ToLower(out[i].name) < strings.ToLower(out[j].name)
	})
	return out
}

func (m *Model) savePlayers(f func(d *stats.PlayerDirectory)) {
	if err := m.app.UpdatePlayers(f); err != nil {
		m.flash = "spelers.ini opslaan mislukt: " + err.Error()
		m.app.Log.Add(KindError, "%s", m.flash)
		return
	}
	m.flash = "Opgeslagen in spelers.ini."
}

func (m *Model) playersKey(s string) tea.Cmd {
	rows := m.playerRows()
	if m.plSel >= len(rows) {
		m.plSel = max(0, len(rows)-1)
	}
	var cur *playerRow
	if len(rows) > 0 {
		cur = &rows[m.plSel]
	}
	setTeam := func(t stats.TeamID) {
		if cur == nil {
			return
		}
		r := *cur
		m.savePlayers(func(d *stats.PlayerDirectory) {
			e := d.Players[r.id]
			if e.Name == "" {
				e.Name = r.name
			}
			e.Team = t
			d.Players[r.id] = e
		})
	}
	switch s {
	case "up":
		if m.plSel > 0 {
			m.plSel--
		}
	case "down":
		if m.plSel < len(rows)-1 {
			m.plSel++
		}
	case "a", "A":
		setTeam(stats.TeamA)
	case "b", "B":
		setTeam(stats.TeamB)
	case "x", "X":
		setTeam("")
	case "n", "enter":
		if cur == nil {
			return nil
		}
		r := *cur
		m.input(fmt.Sprintf("Naam voor [U:1:%d]", r.id), r.name, func(v string) tea.Cmd {
			if v == "" {
				return nil
			}
			m.savePlayers(func(d *stats.PlayerDirectory) {
				e := d.Players[r.id]
				e.Name = v
				if !r.inINI {
					e.Team = r.team
				}
				d.Players[r.id] = e
			})
			return nil
		})
	case "+":
		m.input("Steam-ID toevoegen ([U:1:123], STEAM_1:0:61, 7656119... of 123)", "", func(v string) tea.Cmd {
			id, ok := stats.ParseSteamID(v)
			if !ok || id == 0 {
				m.flash = "Onbekend Steam-ID: " + v
				return nil
			}
			m.savePlayers(func(d *stats.PlayerDirectory) {
				if _, ok := d.Players[id]; !ok {
					d.Players[id] = stats.DirEntry{Name: fmt.Sprintf("Speler %d", id)}
				}
			})
			return nil
		})
	case "delete", "d", "D":
		if cur == nil || !cur.inINI {
			return nil
		}
		r := *cur
		m.confirm(fmt.Sprintf("%s uit spelers.ini halen?", r.name), func() tea.Cmd {
			m.savePlayers(func(d *stats.PlayerDirectory) { delete(d.Players, r.id) })
			return nil
		})
	case "1", "2":
		t := stats.TeamA
		if s == "2" {
			t = stats.TeamB
		}
		cur := m.app.Players().TeamNames[t]
		key := map[stats.TeamID]string{stats.TeamA: "Team1", stats.TeamB: "Team2"}[t]
		m.input("Naam van team "+string(t)+" (= "+key+" in "+config.FileName+"; leeg = \"Team "+string(t)+"\")", cur, func(v string) tea.Cmd {
			if err := m.app.SetTeamName(t, v); err != nil {
				m.flash = "Niet opgeslagen: " + err.Error()
			} else {
				m.flash = "Teamnaam opgeslagen in " + config.FileName + "."
			}
			return nil
		})
	}
	return nil
}

// settingField is one line on the Instellingen screen.
type settingField struct {
	key, label, help string
}

var settingFields = []settingField{
	{"Server", "Server (IP)", "IP-adres of naam van de CS2-server; 127.0.0.1 = deze pc"},
	{"Port", "Poort", "RCON-/gamepoort, standaard 27015"},
	{"Password", "RCON-wachtwoord", "zelfde als bij de server (+rcon_password)"},
	{"Team1", "Team 1 / A (begint CT)", "naam in de wedstrijdregels, op Live en in de statistieken"},
	{"Team2", "Team 2 / B (begint T)", "naam in de wedstrijdregels, op Live en in de statistieken"},
	{"Role", "Rol", "stats = statistiek-pc (luistert naar de logs), bediening = alleen RCON"},
	{"ListenPort", "Luisterpoort", "poort van de logontvanger, standaard 27080"},
	{"ListenHost", "Adres in log-URL", "leeg = automatisch"},
	{"Secret", "Geheim", "geheim pad in de log-URL (letters en cijfers)"},
	{"Demo", "Demo opnemen", "aan: tv_enable 1 bij de volgende wissel, tv_record bij Match_Start, tv_stoprecord bij Game Over (test thuis)"},
	{"DataDir", "Datamap", "geldt na herstart van de tool"},
	{"StartImport", "Logbestanden bij start", "aan: bij de start de serverlogs inlezen (gaten vullen; vangnet tegen dubbel tellen). Uit alleen als de thuistest verdubbeling liet zien"},
}

func fieldValue(c *config.Config, key string) string {
	switch key {
	case "Server":
		return c.Server
	case "Port":
		return strconv.Itoa(c.Port)
	case "Password":
		return c.Password
	case "Team1":
		return c.Team1
	case "Team2":
		return c.Team2
	case "Role":
		return c.Role
	case "ListenPort":
		return strconv.Itoa(c.ListenPort)
	case "ListenHost":
		return c.ListenHost
	case "Secret":
		return c.Secret
	case "Demo":
		if c.Demo {
			return "aan"
		}
		return "uit"
	case "DataDir":
		return c.DataDir
	case "StartImport":
		if c.StartImport {
			return "aan"
		}
		return "uit"
	}
	return ""
}

var secretRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// setField validates and sets one setting.
func setField(c *config.Config, key, v string) error {
	port := func() (int, error) {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			return 0, errors.New("poort moet een getal van 1 tot 65535 zijn")
		}
		return n, nil
	}
	var err error
	switch key {
	case "Server":
		if v == "" || strings.ContainsAny(v, " \";") {
			return errors.New("ongeldig serveradres")
		}
		c.Server = v
	case "Port":
		c.Port, err = port()
	case "Password":
		if v == "" || strings.ContainsAny(v, "\";\n") {
			return errors.New("wachtwoord mag niet leeg zijn en geen \" of ; bevatten")
		}
		c.Password = v
	case "Team1", "Team2":
		v = config.CleanTeamName(v)
		if v == "" {
			return errors.New("teamnaam mag niet leeg zijn")
		}
		if key == "Team1" {
			c.Team1 = v
		} else {
			c.Team2 = v
		}
	case "ListenPort":
		c.ListenPort, err = port()
	case "ListenHost":
		if strings.ContainsAny(v, " /\";") {
			return errors.New("ongeldig adres")
		}
		c.ListenHost = v
	case "Secret":
		if !secretRe.MatchString(v) {
			return errors.New("geheim: alleen letters, cijfers, - en _")
		}
		c.Secret = v
	case "DataDir":
		if v == "" {
			v = config.DefaultDataDir
		}
		c.DataDir = v
	}
	return err
}

func (m *Model) settingsKey(s string) tea.Cmd {
	switch s {
	case "up":
		if m.setSel > 0 {
			m.setSel--
		}
	case "down":
		if m.setSel < len(settingFields)-1 {
			m.setSel++
		}
	case "enter", " ", "space":
		f := settingFields[m.setSel]
		switch f.key {
		case "Role":
			m.applySetting(func(c *config.Config) error {
				if c.Role == config.RoleStats {
					c.Role = config.RoleControl
				} else {
					c.Role = config.RoleStats
				}
				return nil
			})
		case "Demo":
			m.applySetting(func(c *config.Config) error { c.Demo = !c.Demo; return nil })
		case "StartImport":
			m.applySetting(func(c *config.Config) error { c.StartImport = !c.StartImport; return nil })
		default:
			m.input(f.label+" ("+f.help+")", fieldValue(m.app.Config(), f.key), func(v string) tea.Cmd {
				flipped := false
				m.applySetting(func(c *config.Config) error {
					flipped = false
					wasLocal := config.IsLocalServer(c.Server)
					if err := setField(c, f.key, v); err != nil {
						return err
					}
					// R3: a pc that points at another pc's server is a
					// control pc unless the user chooses otherwise.
					if f.key == "Server" && wasLocal && !config.IsLocalServer(c.Server) && c.Role == config.RoleStats {
						c.Role, flipped = config.RoleControl, true
					}
					return nil
				})
				if flipped {
					m.flash = "Opgeslagen. Rol op bediening gezet: de server draait niet op deze pc (alleen de statistiek-pc gebruikt rol stats)."
					m.app.Log.Add(KindInfo, "%s", m.flash)
				}
				return nil
			})
		}
	case "l", "L":
		a := m.app
		return m.run("Logsetup", func(ctx context.Context) (string, error) { a.SendLogSetup(ctx); return "", nil })
	}
	return nil
}

func (m *Model) applySetting(f func(c *config.Config) error) {
	if err := m.app.UpdateConfig(f); err != nil {
		m.flash = "Niet opgeslagen: " + err.Error()
		return
	}
	m.flash = "Opgeslagen in " + config.FileName + "."
}

func (m *Model) logKey(s string) tea.Cmd {
	a := m.app
	switch s {
	case "i":
		return m.run("Logbestanden inlezen", func(context.Context) (string, error) { a.ImportServerLogs(); return "", nil })
	case "l":
		return m.run("Logsetup", func(ctx context.Context) (string, error) { a.SendLogSetup(ctx); return "", nil })
	}
	return nil
}

// InfoLines is [I]: IP addresses and how to join.
func (a *App) InfoLines() []string {
	cfg := a.Config()
	addrs, _ := server.LANAddrs()
	out := server.InfoLines(cfg, server.LANIPs(addrs))
	if u := a.LogURL(); u != "" {
		out = append(out, "Log-URL voor de server: "+u)
	}
	out = append(out, "Versie van lielolan-cs2: "+Version)
	return out
}

// StartServer is [H]: start CS2 on this pc, then rules and log setup.
func (a *App) StartServer(ctx context.Context, mapName string) (string, error) {
	in, err := server.Find()
	if err != nil {
		return "", err
	}
	cfg := a.Config()
	pid, err := server.StartServer(in, cfg, mapName)
	if err != nil {
		return "", err
	}
	a.Log.Add(KindInfo, "Server gestart (pid %d). %s", pid, server.HintKeepWindow)
	if err := a.UpdateConfig(func(c *config.Config) error { c.Server = "127.0.0.1"; return nil }); err != nil {
		a.Log.Add(KindError, "Instellingen opslaan: %v", err)
	}
	a.Log.Add(KindProgress, "Wachten tot de server klaar is ...")
	if err := server.AfterStart(ctx, a.Ctrl); err != nil {
		return "", err
	}
	lines := a.InfoLines()
	lines = append(lines, server.HintPlayLocal+strconv.Itoa(cfg.Port))
	return strings.Join(lines, "\n"), nil
}

// Firewall is [F]: firewall rules (elevated PowerShell).
func (a *App) Firewall(ctx context.Context) (string, error) {
	cfg := a.Config()
	o := server.FirewallOptions{SetPrivate: true}
	if in, err := server.Find(); err == nil {
		o.CS2Exe = in.Exe
	}
	if cfg.Role == config.RoleStats {
		o.ListenPort = cfg.ListenPort
	}
	if err := server.RunFirewall(ctx, o); err != nil {
		return "", err
	}
	return server.MsgFirewallDone, nil
}
