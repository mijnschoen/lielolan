package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"lielolan/cs2tui/internal/config"
	"lielolan/cs2tui/internal/export"
	"lielolan/cs2tui/internal/presets"
	"lielolan/cs2tui/internal/stats"
)

// Huisstijl van het handboek.
var (
	colBlue   = lipgloss.Color("#2340d8")
	colAccent = lipgloss.Color("#ff5a36")
	colWhite  = lipgloss.Color("#ffffff")
	colGrey   = lipgloss.Color("#8a8f9c")
	colGreen  = lipgloss.Color("#2ea043")

	stTitle   = lipgloss.NewStyle().Bold(true).Foreground(colWhite).Background(colBlue).Padding(0, 1)
	stTabOn   = lipgloss.NewStyle().Bold(true).Foreground(colWhite).Background(colAccent).Padding(0, 1)
	stTabOff  = lipgloss.NewStyle().Foreground(colGrey).Padding(0, 1)
	stHead    = lipgloss.NewStyle().Bold(true).Foreground(colBlue)
	stAccent  = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	stDim     = lipgloss.NewStyle().Foreground(colGrey)
	stErr     = lipgloss.NewStyle().Foreground(colAccent)
	stOK      = lipgloss.NewStyle().Foreground(colGreen)
	stSel     = lipgloss.NewStyle().Foreground(colWhite).Background(colBlue)
	stStatus  = lipgloss.NewStyle().Foreground(colWhite).Background(colBlue)
	stBox     = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(colAccent).Padding(0, 1)
	stKeyHint = lipgloss.NewStyle().Foreground(colGrey)
)

// TabShort are the short tab labels for a narrow window (same order as TabNames).
var TabShort = []string{"Bedien", "Live", "Stats", "Spelers", "Instel", "Log", "Stem"}

// tabBar renders the title and the tabs in the widest form that fits in
// m.width (full labels ~104 columns; short labels for the other tabs, <= 84;
// the same without the title, <= 77; only the active tab with its name).
func (m *Model) tabBar() string {
	build := func(title string, names []string, onlyActive bool) string {
		var b strings.Builder
		if title != "" {
			b.WriteString(stTitle.Render(title))
		}
		for i := range TabNames {
			t := fmt.Sprintf("F%d", i+1)
			switch {
			case i == m.tab:
				t += " " + TabNames[i] // the active tab always has its full name
			case !onlyActive:
				t += " " + names[i]
			}
			if i == m.tab {
				b.WriteString(stTabOn.Render(t))
			} else {
				b.WriteString(stTabOff.Render(t))
			}
		}
		return b.String()
	}
	cands := []string{
		build("LieLoLan CS2", TabNames, false),
		build("LieLoLan CS2", TabShort, false),
		build("", TabShort, false),
		build("", TabNames, true),
	}
	if m.width <= 0 {
		return cands[0]
	}
	for _, c := range cands {
		if lipgloss.Width(c) <= m.width {
			return c
		}
	}
	return cands[len(cands)-1]
}

// View renders the screen.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "LieLoLan CS2"
	return v
}

func (m *Model) render() string {
	header := m.tabBar()

	bodyH := max(5, m.height-5)
	var body []string
	if m.dlg != nil {
		body = m.dialogLines()
	} else {
		switch m.tab {
		case TabControl:
			body = m.controlLines(bodyH)
		case TabLive:
			body = m.liveLines()
		case TabStats:
			body = m.statsLines()
		case TabPlayers:
			body = m.playersLines(bodyH)
		case TabSettings:
			body = m.settingsLines()
		case TabLog:
			body = m.logLines(bodyH)
		case TabVote:
			body = m.voteLines()
		}
	}
	if len(body) > bodyH {
		body = body[:bodyH]
	}
	for len(body) < bodyH {
		body = append(body, "")
	}
	flash := ""
	if m.flash != "" {
		flash = stAccent.Render(m.flash)
	}
	return header + "\n\n" + strings.Join(body, "\n") + "\n" + flash + "\n" + stKeyHint.Render(m.helpLine()) + "\n" + m.statusBar()
}

func (m *Model) helpLine() string {
	if m.dlg != nil {
		switch m.dlg.kind {
		case dlgConfirm:
			return "J/Enter = ja   N/Esc = nee"
		case dlgList:
			return "pijltjes = kiezen   Enter = ok   Esc = terug"
		default:
			return "typ of plak   Enter = ok   Esc = annuleren   Ctrl+U = leegmaken"
		}
	}
	common := "Tab/F1-F7 = scherm   E = export   Q = afsluiten"
	switch m.tab {
	case TabControl:
		return "letter/cijfer = actie   " + common
	case TabStats:
		return "links/rechts = soort   op/neer = welke   T = spelers/teams   S = sorteren   O = volgorde   M = handmatige uitslag   X = intrekken   C = kopiëren   " + common
	case TabPlayers:
		return "op/neer   A/B/X = team   N = naam   + = toevoegen   D = weg   1/2 = teamnaam   " + common
	case TabSettings:
		return "op/neer   Enter = wijzigen   L = logsetup opnieuw   Tab/F1-F7 = scherm   Q = afsluiten"
	case TabLog:
		return "I = logbestanden opnieuw inlezen   L = logsetup opnieuw   " + common
	case TabVote:
		return m.voteHelp()
	}
	return common
}

func (m *Model) statusBar() string {
	a := m.app
	ok, rc := a.RCONStatus()
	rcText := "RCON: " + rc
	if ok {
		rcText = "RCON: ok"
	}
	st := a.In.Status()
	logText := "Logstroom: nog niets ontvangen"
	if !st.HTTPLastAt.IsZero() {
		logText = "Logstroom: laatste regel " + ago(time.Since(st.HTTPLastAt)) + " geleden"
	}
	cfg := a.Config()
	if cfg.Role != config.RoleStats {
		logText = "Logstroom: uit (rol bediening)"
	} else if on, e := a.ListenStatus(); on == "" && e != "" {
		logText = "Logontvanger: FOUT (zie Log)"
	}
	parts := []string{rcText, logText, fmt.Sprintf("Opgeslagen: %d regels", a.Store.Len())}
	if m.sm != nil && len(m.sm.DupSuspects()) > 0 {
		parts = append(parts, "LET OP: mogelijke verdubbeling (zie Log/LEESMIJ)")
	}
	if b := a.Busy(); b > 0 {
		parts = append(parts, fmt.Sprintf("Bezig: %d", b))
	}
	s := " " + strings.Join(parts, "  |  ")
	if v := s + "  |  versie " + Version; m.width <= 0 || lipgloss.Width(v) <= m.width {
		s = v // only when it fits
	}
	w := max(m.width, lipgloss.Width(s))
	return stStatus.Width(w).Render(s)
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	default:
		return fmt.Sprintf("%d uur", int(d.Hours()))
	}
}

func (m *Model) dialogLines() []string {
	d := m.dlg
	var lines []string
	switch d.kind {
	case dlgConfirm:
		lines = []string{stHead.Render(d.title), "", "Doorgaan? (J/N)"}
	case dlgInput:
		lines = []string{stHead.Render(d.title), "", "> " + d.input + "_"}
	case dlgList:
		lines = []string{stHead.Render(d.title), ""}
		start := 0
		if maxRows := max(5, m.height-12); d.sel >= maxRows {
			start = d.sel - maxRows + 1
		}
		for i := start; i < len(d.items) && i < start+max(5, m.height-12); i++ {
			line := fmt.Sprintf(" %2d. %s ", i+1, d.items[i])
			if i == d.sel {
				line = stSel.Render(line)
			}
			lines = append(lines, line)
		}
	}
	return strings.Split(stBox.Render(strings.Join(lines, "\n")), "\n")
}

func (m *Model) controlLines(h int) []string {
	item := func(k, label string) string { return fmt.Sprintf(" %s  %s", stAccent.Render(k), label) }
	var col1, col2 []string
	for _, it := range presets.Menu {
		switch it.Key {
		case "Q":
		case "H", "F", "I", "V", "1", "2", "3", "4", "5", "6", "7", "8":
			col1 = append(col1, item(it.Key, it.Label))
		default:
			col2 = append(col2, item(it.Key, it.Label))
		}
	}
	col2 = append(col2, item("L", "Logsetup opnieuw sturen"), item("E", "Statistieken exporteren"))
	left := []string{stHead.Render("Menu (zoals de .bat)")}
	if m.width >= 100 {
		block1 := lipgloss.NewStyle().Width(54).Render(strings.Join(col1, "\n"))
		left = append(left, strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, block1, strings.Join(col2, "\n")), "\n")...)
	} else {
		left = append(append(left, col1...), col2...)
	}
	cfg := m.app.Config()
	left = append(left, "", stDim.Render(fmt.Sprintf(" Server %s:%d   teams: A %s / B %s   rol: %s", cfg.Server, cfg.Port, cfg.Team1, cfg.Team2, cfg.Role)))
	if r, x := m.app.Ctrl.LastRules(); r != "" {
		extra := ""
		if x != "" {
			extra = " + extra (O)"
		}
		left = append(left, stDim.Render(" Regels voor [A] bekend"+extra+"."))
	}
	left = append(left, "", stHead.Render("Laatste meldingen"))
	n := max(3, h-len(left))
	for _, e := range m.app.Log.Last(n) {
		left = append(left, logEntryLine(e))
	}
	return left
}

func logEntryLine(e LogEntry) string {
	t := stDim.Render(e.Time.Format("15:04:05"))
	switch e.Kind {
	case KindError:
		return t + " " + stErr.Render(e.Text)
	case KindProgress:
		return t + " " + stHead.Render(e.Text)
	case KindRCON:
		return t + " " + stDim.Render("| ") + e.Text
	}
	return t + " " + e.Text
}

func (m *Model) liveLines() []string {
	if m.sm == nil {
		return []string{"Statistieken worden geladen ..."}
	}
	lines := BoardLines(m.sm)
	var hint []string
	if m.sm.Live() == nil {
		hint = m.noStatsHint()
	}
	var out []string
	for _, h := range hint {
		out = append(out, stErr.Render(h))
	}
	if len(hint) > 0 {
		out = append(out, "")
	}
	base := len(out)
	out = append(out, make([]string, len(lines))...)
	for i, l := range lines {
		switch {
		case i == 0 || strings.HasPrefix(l, "Team "):
			out[base+i] = stHead.Render(l)
		case i == 1:
			out[base+i] = stAccent.Render(l)
		case l == boardHeader:
			out[base+i] = stDim.Render(l)
		default:
			out[base+i] = l
		}
	}
	return out
}

func (m *Model) statsLines() []string {
	if m.sm == nil {
		return []string{"Statistieken worden geladen ..."}
	}
	var kinds []string
	for i, k := range scopeKinds {
		if i == m.stKind {
			kinds = append(kinds, stTabOn.Render(string(k)))
		} else {
			kinds = append(kinds, stTabOff.Render(string(k)))
		}
	}
	what := "spelers"
	if m.stTeams {
		what = "teams"
	}
	lines := []string{strings.Join(kinds, " ") + "   " + stDim.Render("("+what+")")}
	if mode := m.noStatsMode(); mode != "" {
		lines = append(lines, stErr.Render(mode+": hier komen geen statistieken van (alleen rondes met een winnaar tellen)."))
	}
	sc, ok := m.currentScope()
	if !ok {
		return append(lines, "", "Nog niets in deze soort.", "", m.exportLine(), stDim.Render(noStatsNote))
	}
	n := len(m.scopes())
	lines = append(lines, stHead.Render(fmt.Sprintf("%s  (%d/%d)", m.sm.Label(sc), m.stIdx+1, n)), "")
	key := playerCols[m.stSort].Key
	for i, l := range StatsLines(m.sm, sc, m.stTeams, key, !m.stAsc) {
		if i == 0 {
			l = stDim.Render(l)
		}
		lines = append(lines, l)
	}
	lines = append(lines, "", m.exportLine(), stDim.Render(noStatsNote), stDim.Render("K = kills min teamkills, RW = rondes gewonnen, WW = wedstrijden gewonnen, Util = utility-schade, Flits = geflitste vijanden"))
	return lines
}

const noStatsNote = "Geen statistieken bij Deathmatch, Arms Race en Workshop-aim; comp telt pas na W (warmup stoppen) / Match_Start."

// noStatsMode is "Deathmatch" or "Arms Race" when the current mode gives no
// match stats (from the log, else from the tool's own last switch).
func (m *Model) noStatsMode() string {
	if m.sm != nil && m.sm.NoStatsMode != "" {
		return m.sm.NoStatsMode
	}
	if o, known := m.app.Current(); known {
		switch o.ModeKey {
		case presets.ModeDeathmatch.Key:
			return stats.ModeDeathmatch
		case presets.ModeArmsRace.Key:
			return stats.ModeArmsRace
		}
	}
	return ""
}

// noStatsHint explains on Live why there is no running match.
func (m *Model) noStatsHint() []string {
	if mode := m.noStatsMode(); mode != "" {
		return []string{mode + ": geen wedstrijdstatistiek (geen rondes met een winnaar).",
			"Alleen comp, wingman, retakes, fun-rondes en casual tellen."}
	}
	return []string{"Geen lopende wedstrijd. Rondes tellen pas na Match_Start: bij comp eerst W (warmup stoppen)."}
}

// exportLine shows the export and copy keys on the Statistieken screen.
func (m *Model) exportLine() string {
	return stHead.Render("E = exporteren") + " (CSV + samenvatting.txt naar " + filepath.Join(m.app.DataDir, export.DirName) + ")   " +
		stHead.Render("C = samenvatting kopiëren") + " (klembord)"
}

func (m *Model) playersLines(h int) []string {
	d := m.app.Players()
	tn := func(t stats.TeamID) string {
		if n := d.TeamNames[t]; n != "" {
			return n
		}
		return "Team " + string(t)
	}
	lines := []string{
		stHead.Render("Spelers") + stDim.Render("   (opgeslagen in "+m.app.PlayersPath()+")"),
		fmt.Sprintf("Team A = %s   Team B = %s", stAccent.Render(tn(stats.TeamA)), stAccent.Render(tn(stats.TeamB))),
		"",
		stDim.Render(pad("Steam-ID", 16) + pad("Naam", 22) + pad("Team", 6) + "spelers.ini   (A) = laatst gezien in team A, niet vast"),
	}
	rows := m.playerRows()
	if len(rows) == 0 {
		return append(lines, "Nog geen spelers. Ze verschijnen zodra ze in de logs staan, of voeg ze toe met +.")
	}
	if m.plSel >= len(rows) {
		m.plSel = len(rows) - 1
	}
	start := 0
	maxRows := max(3, h-len(lines))
	if m.plSel >= maxRows {
		start = m.plSel - maxRows + 1
	}
	for i := start; i < len(rows) && i < start+maxRows; i++ {
		r := rows[i]
		team := string(r.team)
		if team == "" {
			team = "-"
			if r.seen != "" {
				team = "(" + string(r.seen) + ")"
			}
		}
		ini := "nee"
		if r.inINI {
			ini = "ja"
		}
		l := pad(fmt.Sprintf("[U:1:%d]", r.id), 16) + pad(r.name, 22) + pad(team, 6) + ini
		if i == m.plSel {
			l = stSel.Render(l)
		}
		lines = append(lines, l)
	}
	return lines
}

func (m *Model) settingsLines() []string {
	cfg := m.app.Config()
	lines := []string{stHead.Render("Instellingen") + stDim.Render("   (wordt direct opgeslagen in "+m.app.CfgPath+")"), ""}
	for i, f := range settingFields {
		v := fieldValue(cfg, f.key)
		if v == "" {
			v = "(leeg)"
		}
		l := pad(f.label, 22) + pad(v, 28)
		if i == m.setSel {
			l = stSel.Render(l) + " " + stDim.Render(f.help)
		}
		lines = append(lines, l)
	}
	on, lerr := m.app.ListenStatus()
	listen := "uit"
	switch {
	case on != "":
		listen = stOK.Render("luistert op " + on)
	case lerr != "":
		listen = stErr.Render("fout: " + lerr)
	}
	url := m.app.LogURL()
	if url == "" {
		url = "(geen)"
	}
	roleLine := stDim.Render("Rol: alleen de pc waar de server draait (of de ene statistiek-pc) gebruikt stats; elke andere pc: bediening.")
	if cfg.Role == config.RoleStats && !config.IsLocalServer(cfg.Server) {
		roleLine = stErr.Render("Let op: rol stats met een server op een andere pc. Deze pc neemt dan de logstroom over (de host krijgt niets meer). Alleen zo laten als dit de enige statistiek-pc is.")
	}
	lines = append(lines, "", roleLine, "",
		"Logontvanger:  "+listen,
		"Log-URL:       "+url,
		"Datamap:       "+m.app.DataDir,
	)
	return lines
}

func (m *Model) logLines(h int) []string {
	tail := m.app.Tail()
	nTail := min(len(tail), max(3, h/3))
	nLog := max(3, h-nTail-4)
	lines := []string{stHead.Render("Meldingen en RCON-uitvoer")}
	for _, e := range m.app.Log.Last(nLog) {
		lines = append(lines, logEntryLine(e))
	}
	lines = append(lines, "", stHead.Render("Laatste logregels van de server"))
	if nTail == 0 {
		lines = append(lines, stDim.Render("(nog geen)"))
	}
	for _, r := range tail[len(tail)-nTail:] {
		lines = append(lines, stDim.Render(r.Time.Format("15:04:05"))+" "+shorten(r.Text, max(20, m.width-10)))
	}
	return lines
}
