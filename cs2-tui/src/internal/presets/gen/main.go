// Command gen maakt presets_gen.go uit lielolan/LieLoLan-CS2.bat.
// Gebruik (vanuit internal/presets): go generate
//
// De generator kent precies de PowerShell-vormen die de .bat gebruikt en
// stopt met een fout bij iets onbekends, zodat een wijziging in de .bat
// niet stilletjes verkeerd wordt overgenomen.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"os"
	"regexp"
	"strconv"
	"strings"
)

func main() {
	bat := flag.String("bat", "../../../../lielolan/LieLoLan-CS2.bat", "pad naar LieLoLan-CS2.bat")
	out := flag.String("out", "presets_gen.go", "uitvoerbestand")
	flag.Parse()
	src, err := os.ReadFile(*bat)
	if err != nil {
		fail(err)
	}
	code, err := Generate(src)
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(*out, code, 0o644); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen:", err)
	os.Exit(1)
}

var (
	reSingle   = `'((?:[^']|'')*)'`
	reStrVar   = regexp.MustCompile(`^\$(\w+)\s*=\s*` + reSingle + `\s*$`)
	reIntVar   = regexp.MustCompile(`^\$(\w+)\s*=\s*(\d+)\s*$`)
	reList     = regexp.MustCompile(`^\$(Maps\w+)\s*=\s*@\((.*)\)\s*$`)
	reOption   = regexp.MustCompile(`^\s*'(\w+)'\s*=\s*@\{\s*Name\s*=\s*` + reSingle + `;\s*Cmd\s*=\s*` + reSingle + `\s*\}\s*$`)
	reWorkshop = regexp.MustCompile(`^\s*@\{\s*Name\s*=\s*` + reSingle + `;\s*Id\s*=\s*` + reSingle + `;\s*Kind\s*=\s*` + reSingle + `;\s*Cmd\s*=\s*` + reSingle + `\s*\}\s*$`)
	reFunc     = regexp.MustCompile(`^function (Get-\w+Rules)(?:\(\[int\]\$(\w+)\))? \{\s*$`)
	reCase     = regexp.MustCompile(`^\s*'(\w+)'\s*\{`)
	reDefault  = regexp.MustCompile(`^\s*default\s*\{`)
	reSelect   = regexp.MustCompile(`Select-Map \$(Maps\w+) '[^']*' (\$?\w+)`)
	reSwitch   = regexp.MustCompile(`Switch-Mode (\d+) (\d+) \$(?:m|w\.Id) (.*)$`)
	reMenu     = regexp.MustCompile(`^\s*Write-Host '(\s*\[[0-9A-Z]\].*)'\s*$`)
	reMenuItem = regexp.MustCompile(`\[([0-9A-Z])\]\s*`)
	reSingleIn = regexp.MustCompile(reSingle)
	reUsesX    = regexp.MustCompile(`(?:^| \+ )x(?: \+ |$)`)
)

const workshopX = `$x = if ($w.Cmd) { "; $($w.Cmd)" } else { '' }`
const retakeT = `$t = [math]::Floor($N / 2)`

var menuNames = map[string]string{"1": "Comp24", "2": "Comp16", "3": "ArmsRace", "4": "Deathmatch", "5": "Fun", "6": "Wingman", "7": "Retakes"}
var workshopNames = map[string]string{"comp": "WorkshopComp", "ar": "WorkshopAR", "casual": "WorkshopCasual"}

func unq(s string) string { return strings.ReplaceAll(s, "''", "'") }

type option struct{ key, name, cmd string }
type mode struct {
	key, name, maps, rec string
	typ, mod             string
	rules                string // Go-expressie
	usesX                bool
}

// Generate zet de .bat om naar Go-broncode (gofmt'd).
func Generate(bat []byte) ([]byte, error) {
	text := strings.ReplaceAll(string(bat), "\r\n", "\n")
	lines := strings.Split(text, "\n")

	strs := map[string]string{}
	ints := map[string]string{}
	var listOrder []string
	lists := map[string][]string{}
	var uneven, fun []option
	var workshop [][4]string
	funcs := map[string]string{}
	var modes []mode
	var menu [][2]string
	hasX, hasT := false, false

	block := "" // "Uneven", "Fun", "Workshop" of ""
	caseKey, caseMaps, caseRec := "", "", ""
	inWorkshopSwitch := false

	for i := 0; i < len(lines); i++ {
		l := lines[i]
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "#") {
			continue
		}
		switch {
		case strings.HasPrefix(l, "$Uneven = [ordered]@{"):
			block = "Uneven"
			continue
		case strings.HasPrefix(l, "$Fun = [ordered]@{"):
			block = "Fun"
			continue
		case strings.HasPrefix(l, "$Workshop = @("):
			block = "Workshop"
			continue
		}
		if block != "" {
			if t == "}" || t == ")" {
				block = ""
				continue
			}
			if block == "Workshop" {
				m := reWorkshop.FindStringSubmatch(l)
				if m == nil {
					return nil, fmt.Errorf("regel %d: onbekende Workshop-regel: %s", i+1, t)
				}
				workshop = append(workshop, [4]string{unq(m[1]), unq(m[2]), unq(m[3]), unq(m[4])})
				continue
			}
			m := reOption.FindStringSubmatch(l)
			if m == nil {
				return nil, fmt.Errorf("regel %d: onbekende %s-regel: %s", i+1, block, t)
			}
			o := option{m[1], unq(m[2]), unq(m[3])}
			if block == "Fun" {
				fun = append(fun, o)
			} else {
				uneven = append(uneven, o)
			}
			continue
		}
		if m := reList.FindStringSubmatch(l); m != nil {
			var items []string
			for _, q := range reSingleIn.FindAllStringSubmatch(m[2], -1) {
				items = append(items, unq(q[1]))
			}
			listOrder = append(listOrder, m[1])
			lists[m[1]] = items
			continue
		}
		if m := reStrVar.FindStringSubmatch(l); m != nil {
			strs[m[1]] = unq(m[2])
			continue
		}
		if m := reIntVar.FindStringSubmatch(l); m != nil {
			ints[m[1]] = m[2]
			continue
		}
		if m := reFunc.FindStringSubmatch(l); m != nil {
			name, param := m[1], m[2]
			var body []string
			for i++; i < len(lines) && strings.TrimSpace(lines[i]) != "}"; i++ {
				body = append(body, strings.TrimSpace(lines[i]))
			}
			g, err := convertFunc(name, param, body)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			funcs[name] = g
			hasT = hasT || name == "Get-RetakeRules"
			continue
		}
		if t == workshopX {
			hasX = true
			continue
		}
		if t == retakeT {
			hasT = true
		}
		if strings.HasPrefix(t, "switch ($w.Kind)") {
			inWorkshopSwitch = true
			continue
		}
		if m := reMenu.FindStringSubmatch(l); m != nil {
			parts := reMenuItem.FindAllStringSubmatchIndex(m[1], -1)
			for j, p := range parts {
				end := len(m[1])
				if j+1 < len(parts) {
					end = parts[j+1][0]
				}
				menu = append(menu, [2]string{m[1][p[2]:p[3]], strings.TrimSpace(m[1][p[1]:end])})
			}
			continue
		}
		// Hoofdmenu en Workshop-switch: Switch-Mode-aanroepen per case.
		if m := reCase.FindStringSubmatch(l); m != nil {
			caseKey, caseMaps, caseRec = m[1], "", ""
		} else if reDefault.MatchString(l) && inWorkshopSwitch {
			caseKey, caseMaps, caseRec = "casual", "", ""
		}
		if m := reSelect.FindStringSubmatch(l); m != nil {
			caseMaps, caseRec = m[1], m[2]
		}
		if m := reSwitch.FindStringSubmatch(l); m != nil && caseKey != "" {
			md := mode{key: caseKey, typ: m[1], mod: m[2]}
			if inWorkshopSwitch {
				md.name = workshopNames[caseKey]
			} else {
				md.name = menuNames[caseKey]
				md.maps, md.rec = caseMaps, caseRec
			}
			if md.name == "" {
				return nil, fmt.Errorf("regel %d: onbekende modus %q", i+1, caseKey)
			}
			expr, rest, err := convertExpr(m[3], menuVars)
			if err != nil {
				return nil, fmt.Errorf("regel %d (%s): %w", i+1, md.name, err)
			}
			if r := strings.TrimSpace(rest); !strings.HasPrefix(r, "}") {
				return nil, fmt.Errorf("regel %d: onverwachte tekst na de regels: %q", i+1, r)
			}
			md.rules = expr
			md.usesX = reUsesX.MatchString(expr)
			modes = append(modes, md)
			if inWorkshopSwitch && caseKey == "casual" {
				inWorkshopSwitch = false
			}
		}
	}

	// Controles: alles wat de TUI nodig heeft moet gevonden zijn.
	for _, k := range []string{"Reset", "Base", "AntiGhost"} {
		if _, ok := strs[k]; !ok {
			return nil, fmt.Errorf("$%s niet gevonden", k)
		}
	}
	for _, k := range []string{"MapsComp", "MapsAR", "MapsWing", "MapsRetake"} {
		if len(lists[k]) == 0 {
			return nil, fmt.Errorf("$%s niet gevonden", k)
		}
	}
	for _, k := range []string{"Get-CompRules", "Get-WingRules", "Get-RetakeRules"} {
		if funcs[k] == "" {
			return nil, fmt.Errorf("%s niet gevonden", k)
		}
	}
	if !hasX || !hasT {
		return nil, fmt.Errorf("vaste regel voor $x of $t niet gevonden (is de .bat gewijzigd?)")
	}
	if ints["RecComp"] == "" {
		return nil, fmt.Errorf("$RecComp niet gevonden")
	}
	if len(uneven) == 0 || len(fun) == 0 || len(workshop) == 0 {
		return nil, fmt.Errorf("$Uneven, $Fun of $Workshop leeg")
	}
	if len(modes) != len(menuNames)+len(workshopNames) {
		return nil, fmt.Errorf("%d modi gevonden, verwacht %d", len(modes), len(menuNames)+len(workshopNames))
	}

	var b bytes.Buffer
	p := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	p("// Code gegenereerd door internal/presets/gen uit lielolan/LieLoLan-CS2.bat. NIET BEWERKEN.\n\n")
	p("package presets\n\nimport \"strconv\"\n\nvar _ = strconv.Itoa\n\n")
	p("// Reset: stap 1, fun-instellingen terug naar standaard ($Reset).\nconst Reset = %s\n\n", strconv.Quote(strs["Reset"]))
	p("// Base: altijd na het laden van de map ($Base).\nconst Base = %s\n\n", strconv.Quote(strs["Base"]))
	p("// AntiGhost: doden praten niet met levenden ($AntiGhost).\nconst AntiGhost = %s\n\n", strconv.Quote(strs["AntiGhost"]))
	for _, k := range listOrder {
		p("// %s is $%s uit de .bat.\nvar %s = []string{", k, k, k)
		for _, s := range lists[k] {
			p("%s, ", strconv.Quote(s))
		}
		p("}\n\n")
	}
	p("// Aantal aanraders bovenaan de maplijsten.\nconst (\n")
	p("RecComp = %s\n", ints["RecComp"])
	recs := map[string]string{}
	for _, md := range modes {
		if md.maps != "" && md.maps != "MapsComp" {
			if _, err := strconv.Atoi(md.rec); err != nil {
				return nil, fmt.Errorf("aanraders voor $%s: %q", md.maps, md.rec)
			}
			recs["Rec"+strings.TrimPrefix(md.maps, "Maps")] = md.rec
		}
	}
	for _, k := range []string{"RecAR", "RecWing", "RecRetake"} {
		if recs[k] == "" {
			return nil, fmt.Errorf("%s niet gevonden", k)
		}
		p("%s = %s\n", k, recs[k])
	}
	p(")\n\n")
	writeOpts := func(name, doc string, opts []option) {
		p("// %s\nvar %s = []Option{\n", doc, name)
		for _, o := range opts {
			p("{Key: %s, Name: %s, Cmd: %s},\n", strconv.Quote(o.key), strconv.Quote(o.name), strconv.Quote(o.cmd))
		}
		p("}\n\n")
	}
	writeOpts("Uneven", "Uneven: oneven teams ($Uneven). Toets \"0\" zet het uit.", uneven)
	writeOpts("Fun", "Fun: fun-rondes ($Fun).", fun)
	p("// Workshop: Workshop-aanraders ($Workshop).\nvar Workshop = []WorkshopMap{\n")
	for _, w := range workshop {
		p("{Name: %s, ID: %s, Kind: %s, Cmd: %s},\n", strconv.Quote(w[0]), strconv.Quote(w[1]), strconv.Quote(w[2]), strconv.Quote(w[3]))
	}
	p("}\n\n")
	p("// CompRules is Get-CompRules: regels voor 4v4 competitive.\nfunc CompRules(rounds int, team1, team2 string) string {\n%s}\n\n", funcs["Get-CompRules"])
	p("// WingRules is Get-WingRules: regels voor Wingman.\nfunc WingRules(team1, team2 string) string {\n%s}\n\n", funcs["Get-WingRules"])
	p("// RetakeRules is Get-RetakeRules: regels voor Retakes met n spelers.\nfunc RetakeRules(n int) string {\n%s}\n\n", funcs["Get-RetakeRules"])
	for _, md := range modes {
		maps, rec := "nil", "0"
		if md.maps != "" {
			maps = md.maps
			rec = md.rec
			if strings.HasPrefix(rec, "$") {
				rec = strings.TrimPrefix(rec, "$")
			} else if md.maps != "MapsComp" {
				rec = "Rec" + strings.TrimPrefix(md.maps, "Maps")
			}
		}
		p("// Mode%s: menu/soort %q in de .bat.\nvar Mode%s = Mode{Key: %q, Name: %q, GameType: %s, GameMode: %s, Maps: %s, Rec: %s, Rules: rules%s}\n\n",
			md.name, md.key, md.name, md.key, md.name, md.typ, md.mod, maps, rec, md.name)
		p("func rules%s(p RuleParams) string {\n", md.name)
		if md.usesX {
			p("x := \"\"\nif p.Extra != \"\" {\nx = \"; \" + p.Extra\n}\n")
		}
		p("return %s\n}\n\n", md.rules)
	}
	p("// Menu: de regels van het menu van de .bat (toets + omschrijving).\nvar Menu = []MenuItem{\n")
	for _, m := range menu {
		p("{Key: %q, Label: %s},\n", m[0], strconv.Quote(m[1]))
	}
	p("}\n")
	return format.Source(b.Bytes())
}

// Variabelen in de functies Get-*Rules en in de menu-aanroepen.
var funcVars = map[string]string{
	"Base": "Base", "AntiGhost": "AntiGhost", "Rounds": "strconv.Itoa(rounds)", "t": "strconv.Itoa(t)",
	"$Cfg.Team1": "team1", "$Cfg.Team2": "team2", "$N - $t": "strconv.Itoa(n - t)",
}
var menuVars = map[string]string{
	"Base": "Base", "AntiGhost": "AntiGhost", "x": "x",
	"$Cfg.Team1": "p.Team1", "$Cfg.Team2": "p.Team2", "$f.Cmd": "p.FunCmd",
	"(Get-CompRules 24)":          "CompRules(24, p.Team1, p.Team2)",
	"(Get-CompRules 16)":          "CompRules(16, p.Team1, p.Team2)",
	"(Get-WingRules)":             "WingRules(p.Team1, p.Team2)",
	"(Get-RetakeRules ([int]$n))": "RetakeRules(p.Players)",
}

func convertFunc(name, param string, body []string) (string, error) {
	var b strings.Builder
	switch name {
	case "Get-RetakeRules":
		if len(body) != 2 || body[0] != retakeT || param != "N" {
			return "", fmt.Errorf("onverwachte vorm")
		}
		b.WriteString("t := n / 2\n")
		body = body[1:]
	case "Get-CompRules":
		if param != "Rounds" || len(body) != 1 {
			return "", fmt.Errorf("onverwachte vorm")
		}
	case "Get-WingRules":
		if param != "" || len(body) != 1 {
			return "", fmt.Errorf("onverwachte vorm")
		}
	default:
		return "", fmt.Errorf("onbekende functie")
	}
	expr, rest, err := convertExpr(body[0], funcVars)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(rest) != "" {
		return "", fmt.Errorf("onverwachte tekst: %q", rest)
	}
	b.WriteString("return " + expr + "\n")
	return b.String(), nil
}

// convertExpr zet een PowerShell-expressie aan het begin van s om naar Go.
// Ondersteund: "dubbel-gequote string met $var en $(...)", (Get-...) uit de
// variabelentabel, en ((Get-...) + $x).
func convertExpr(s string, vars map[string]string) (string, string, error) {
	s = strings.TrimLeft(s, " ")
	switch {
	case strings.HasPrefix(s, `"`):
		return convertString(s, vars)
	case strings.HasPrefix(s, "("):
		end := matchParen(s)
		if end < 0 {
			return "", "", fmt.Errorf("haakjes kloppen niet: %q", s)
		}
		inner, rest := s[:end+1], s[end+1:]
		if g, ok := vars[inner]; ok {
			return g, rest, nil
		}
		// (A + $x)
		body := inner[1 : len(inner)-1]
		left, r, err := convertExpr(body, vars)
		if err != nil {
			return "", "", err
		}
		r = strings.TrimSpace(r)
		if !strings.HasPrefix(r, "+ $") {
			return "", "", fmt.Errorf("onbekende expressie: %q", inner)
		}
		v, ok := vars[strings.TrimPrefix(r, "+ $")]
		if !ok {
			return "", "", fmt.Errorf("onbekende variabele in %q", inner)
		}
		return left + " + " + v, rest, nil
	}
	return "", "", fmt.Errorf("onbekende expressie: %q", s)
}

func matchParen(s string) int {
	depth := 0
	inQ := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\'':
			inQ = !inQ
		case inQ:
		case c == '(':
			depth++
		case c == ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func convertString(s string, vars map[string]string) (string, string, error) {
	var parts []string
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			parts = append(parts, strconv.Quote(lit.String()))
			lit.Reset()
		}
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '`':
			if i+1 >= len(s) {
				return "", "", fmt.Errorf("backtick aan het eind")
			}
			i++
			switch s[i] {
			case '"', '$', '`':
				lit.WriteByte(s[i])
			default:
				return "", "", fmt.Errorf("onbekende escape `%c", s[i])
			}
		case c == '"':
			flush()
			if len(parts) == 0 {
				parts = []string{`""`}
			}
			return strings.Join(parts, " + "), s[i+1:], nil
		case c == '$' && i+1 < len(s) && s[i+1] == '(':
			end := matchParen(s[i+1:])
			if end < 0 {
				return "", "", fmt.Errorf("$( zonder )")
			}
			inner := s[i+2 : i+1+end]
			g, ok := vars[inner]
			if !ok {
				return "", "", fmt.Errorf("onbekende subexpressie $(%s)", inner)
			}
			flush()
			parts = append(parts, g)
			i += 1 + end
		case c == '$':
			j := i + 1
			for j < len(s) && (s[j] == '_' || s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] >= '0' && s[j] <= '9') {
				j++
			}
			name := s[i+1 : j]
			g, ok := vars[name]
			if name == "" || !ok {
				return "", "", fmt.Errorf("onbekende variabele $%s", name)
			}
			flush()
			parts = append(parts, g)
			i = j - 1
		default:
			lit.WriteByte(c)
		}
	}
	return "", "", fmt.Errorf("string zonder einde")
}
