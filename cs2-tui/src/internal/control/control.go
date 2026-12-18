// Package control bevat de menu-acties van lielolan/LieLoLan-CS2.bat als
// functies: modus/map wisselen in twee stappen (stap 1: reset + modus + map,
// wachten tot de server weer antwoordt, stap 2: regels), de logsetup, de
// losse commando's (W, P/U, R, S, B, O, A) en eigen commando's met
// "lielo_wait N".
//
// Alle methoden nemen een context.Context; langlopende acties melden hun
// voortgang via een Progress-callback. Niets blokkeert zonder timeout.
package control

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"lielolan/cs2tui/internal/presets"
)

// Executor stuurt één RCON-commando; *rcon.Client voldoet hieraan.
type Executor interface {
	Exec(ctx context.Context, command string) (string, error)
}

// Losse commando's uit het menu van de .bat.
const (
	CmdEndWarmup = "mp_warmup_pausetimer 0; mp_warmup_end" // [W]
	CmdPause     = "mp_pause_match"                        // [P]
	CmdUnpause   = "mp_unpause_match"                      // [U]
	CmdRestart   = "mp_restartgame 3"                      // [R]
	CmdSwapTeams = "mp_swapteams"                          // [S]
	CmdKickBots  = "bot_kick; bot_quota 0"                 // [B]
)

// LogSetupCommand is de logsetup die na elke modus- of mapwissel wordt
// gestuurd (los van de presets, zie PLAN.md).
func LogSetupCommand(url string) string {
	return `log on; sv_logfile 1; mp_logdetail 3; logaddress_delall_http; logaddress_add_http "` + url + `"`
}

// Phase is de fase van een wissel, voor de voortgangsmelding.
type Phase int

const (
	PhaseLoad     Phase = iota // stap 1 versturen (reset + modus + map)
	PhaseWait                  // wachten tot de server de map geladen heeft
	PhaseRules                 // stap 2 versturen (regels)
	PhaseLogSetup              // logsetup versturen
	PhaseDone                  // klaar
	PhaseWarning               // iets ging mis, maar de wissel loopt door
)

// Progress ontvangt voortgangsmeldingen (Nederlandse tekst). Mag nil zijn.
// Wordt aangeroepen vanuit de goroutine van de actie.
type Progress func(phase Phase, msg string)

// Fouten.
var (
	ErrBusy     = errors.New("er loopt al een wissel; even wachten")
	ErrNoRules  = errors.New("nog geen regels verstuurd in deze sessie")
	ErrNotReady = errors.New("server reageert (nog) niet")
)

// Timing bepaalt het wachten tussen stap 1 en stap 2 (zoals Wait-Server in de .bat).
type Timing struct {
	MinWait time.Duration // eerst zo lang wachten (map laden)
	MaxWait time.Duration // daarna hooguit zo lang "status" proberen
	Poll    time.Duration // tijd tussen twee pogingen
	Settle  time.Duration // na het eerste antwoord nog even wachten
	Attempt time.Duration // timeout per poging
	Second  time.Duration // eenheid voor "lielo_wait N" (standaard 1 s)
}

// DefaultTiming zijn de waarden van de .bat.
func DefaultTiming() Timing {
	return Timing{MinWait: 15 * time.Second, MaxWait: 120 * time.Second, Poll: 3 * time.Second,
		Settle: 3 * time.Second, Attempt: 10 * time.Second, Second: time.Second}
}

// Controller voert de acties uit. Veilig voor gelijktijdig gebruik; er
// loopt hooguit één wissel tegelijk (anders ErrBusy).
type Controller struct {
	rcon   Executor
	timing Timing

	mu          sync.Mutex
	team1       string
	team2       string
	logURL      string
	stage1Extra string
	lastRules   string
	extra       string

	switching sync.Mutex
}

// New maakt een controller met de standaardtiming en teamnamen.
func New(ex Executor) *Controller {
	return &Controller{rcon: ex, timing: DefaultTiming(), team1: "Team A", team2: "Team B"}
}

// SetTiming past de wachttijden aan (vooral voor tests).
func (c *Controller) SetTiming(t Timing) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.timing = t
}

// SetTeams zet de teamnamen (team 1 begint als CT). " en ; worden verwijderd.
func (c *Controller) SetTeams(team1, team2 string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.team1, c.team2 = clean(team1), clean(team2)
}

// SetLogURL zet de URL voor logaddress_add_http; leeg = geen logsetup.
func (c *Controller) SetLogURL(url string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logURL = url
}

// SetStage1Extra zet extra commando's die in stap 1 vóór de mapwissel
// meegaan (bijv. "tv_enable 1; tv_delay 0" voor de demo). Leeg = niets.
func (c *Controller) SetStage1Extra(cmds string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stage1Extra = strings.TrimSpace(cmds)
}

// LastRules geeft de laatst verstuurde regels (voor [A]) en de extra
// commando's van [O].
func (c *Controller) LastRules() (rules, extra string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastRules, c.extra
}

// Params geeft RuleParams met de huidige teamnamen.
func (c *Controller) Params() presets.RuleParams {
	c.mu.Lock()
	defer c.mu.Unlock()
	return presets.RuleParams{Team1: c.team1, Team2: c.team2}
}

// Send stuurt een commando en geeft de uitvoer terug.
func (c *Controller) Send(ctx context.Context, command string) (string, error) {
	return c.rcon.Exec(ctx, command)
}

// EndWarmup [W], Pause [P], Unpause [U], Restart [R], SwapTeams [S], KickBots [B].
func (c *Controller) EndWarmup(ctx context.Context) (string, error) { return c.Send(ctx, CmdEndWarmup) }
func (c *Controller) Pause(ctx context.Context) (string, error)     { return c.Send(ctx, CmdPause) }
func (c *Controller) Unpause(ctx context.Context) (string, error)   { return c.Send(ctx, CmdUnpause) }
func (c *Controller) Restart(ctx context.Context) (string, error)   { return c.Send(ctx, CmdRestart) }
func (c *Controller) SwapTeams(ctx context.Context) (string, error) { return c.Send(ctx, CmdSwapTeams) }
func (c *Controller) KickBots(ctx context.Context) (string, error)  { return c.Send(ctx, CmdKickBots) }

// Uneven [O]: stuurt een optie uit presets.Uneven. Behalve bij "0" (uit)
// gaat de optie bij [A] opnieuw mee; een wissel zet hem uit.
func (c *Controller) Uneven(ctx context.Context, key string) (string, error) {
	o, ok := presets.FindOption(presets.Uneven, key)
	if !ok {
		return "", fmt.Errorf("onbekende keuze %q", key)
	}
	c.mu.Lock()
	if key == "0" {
		c.extra = ""
	} else {
		c.extra = o.Cmd
	}
	c.mu.Unlock()
	return c.Send(ctx, o.Cmd)
}

// ReapplyRules [A]: stuurt de laatste regels opnieuw, plus de [O]-keuze.
func (c *Controller) ReapplyRules(ctx context.Context) (string, error) {
	rules, extra := c.LastRules()
	if rules == "" {
		return "", ErrNoRules
	}
	if extra != "" {
		rules += "; " + extra
	}
	return c.Send(ctx, rules)
}

// ApplyRules stuurt regels zonder wissel en onthoudt ze voor [A] (zoals
// Start-Server in de .bat na het opstarten doet).
func (c *Controller) ApplyRules(ctx context.Context, rules string) (string, error) {
	c.mu.Lock()
	c.lastRules = rules
	c.mu.Unlock()
	return c.Send(ctx, rules)
}

// SendLogSetup stuurt de logsetup als er een log-URL is (anders niets).
func (c *Controller) SendLogSetup(ctx context.Context) error {
	c.mu.Lock()
	url := c.logURL
	c.mu.Unlock()
	if url == "" {
		return nil
	}
	_, err := c.Send(ctx, LogSetupCommand(url))
	return err
}

// MapCommand geeft changelevel, of host_workshop_map voor een Workshop-ID.
func MapCommand(m string) string {
	if isDigits(m) {
		return "host_workshop_map " + m
	}
	return "changelevel " + m
}

// ValidMap: geen lege naam, geen spaties, ; of aanhalingstekens.
func ValidMap(m string) bool {
	return m != "" && !strings.ContainsAny(m, " \t\r\n;\"'")
}

// Mode wisselt naar een modus uit presets (menu 1–7 of Workshop-soort).
// Lege teamnamen in p worden aangevuld met die van de controller.
func (c *Controller) Mode(ctx context.Context, m presets.Mode, mapName string, p presets.RuleParams, progress Progress) error {
	def := c.Params()
	if p.Team1 == "" {
		p.Team1 = def.Team1
	}
	if p.Team2 == "" {
		p.Team2 = def.Team2
	}
	return c.SwitchMode(ctx, m.GameType, m.GameMode, mapName, m.Rules(p), progress)
}

// Competitive [1]/[2]: 24 of 16 rondes.
func (c *Controller) Competitive(ctx context.Context, rounds int, mapName string, progress Progress) error {
	m := presets.ModeComp24
	if rounds == 16 {
		m = presets.ModeComp16
	} else if rounds != 24 {
		return fmt.Errorf("kies 24 of 16 rondes")
	}
	return c.Mode(ctx, m, mapName, presets.RuleParams{}, progress)
}

// ArmsRace [3], Deathmatch [4], Wingman [6].
func (c *Controller) ArmsRace(ctx context.Context, mapName string, progress Progress) error {
	return c.Mode(ctx, presets.ModeArmsRace, mapName, presets.RuleParams{}, progress)
}
func (c *Controller) Deathmatch(ctx context.Context, mapName string, progress Progress) error {
	return c.Mode(ctx, presets.ModeDeathmatch, mapName, presets.RuleParams{}, progress)
}
func (c *Controller) Wingman(ctx context.Context, mapName string, progress Progress) error {
	return c.Mode(ctx, presets.ModeWingman, mapName, presets.RuleParams{}, progress)
}

// Fun [5]: fun-ronde met toets funKey uit presets.Fun.
func (c *Controller) Fun(ctx context.Context, funKey, mapName string, progress Progress) error {
	f, ok := presets.FindOption(presets.Fun, funKey)
	if !ok {
		return fmt.Errorf("onbekende fun-ronde %q", funKey)
	}
	return c.Mode(ctx, presets.ModeFun, mapName, presets.RuleParams{FunCmd: f.Cmd}, progress)
}

// Retakes [7] met 4 tot en met 8 spelers.
func (c *Controller) Retakes(ctx context.Context, players int, mapName string, progress Progress) error {
	if players < 4 || players > 8 {
		return errors.New("kies 4 tot en met 8 spelers")
	}
	return c.Mode(ctx, presets.ModeRetakes, mapName, presets.RuleParams{Players: players}, progress)
}

// Workshop [8]: een Workshop-aanrader.
func (c *Controller) Workshop(ctx context.Context, w presets.WorkshopMap, progress Progress) error {
	return c.Mode(ctx, presets.WorkshopMode(w.Kind), w.ID, presets.RuleParams{Extra: w.Cmd}, progress)
}

// SwitchMode is Switch-Mode uit de .bat: stap 1 (reset + game_type +
// game_mode + map), wachten tot de server weer antwoordt, stap 2 (regels),
// en daarna de logsetup als er een log-URL is.
func (c *Controller) SwitchMode(ctx context.Context, gameType, gameMode int, mapName, rules string, progress Progress) error {
	if !ValidMap(mapName) {
		return fmt.Errorf("ongeldige mapnaam %q", mapName)
	}
	if !c.switching.TryLock() {
		return ErrBusy
	}
	defer c.switching.Unlock()
	report := reporter(progress)

	c.mu.Lock()
	c.lastRules = rules
	c.extra = ""
	extra := c.stage1Extra
	c.mu.Unlock()

	stage1 := presets.Reset + "; game_type " + strconv.Itoa(gameType) + "; game_mode " + strconv.Itoa(gameMode) + "; "
	if extra != "" {
		stage1 += extra + "; "
	}
	stage1 += MapCommand(mapName)
	report(PhaseLoad, "Modus en map laden: "+mapName+" …")
	return c.twoStep(ctx, stage1, rules, c.timingNow().MinWait, report)
}

// Custom [C]: een eigen commando of een geplakte regel van de webpagina.
// Bevat de regel "; lielo_wait N", dan gaat het deel ervoor als stap 1,
// wacht de tool minstens N seconden op de server en gaat het deel erna als
// stap 2 (die ook de nieuwe regels voor [A] worden), gevolgd door de logsetup.
// Zonder lielo_wait: het commando gewoon versturen; de uitvoer komt terug.
func (c *Controller) Custom(ctx context.Context, line string, progress Progress) (string, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", nil
	}
	stage1, wait, stage2, ok := SplitLieloWait(line)
	if !ok {
		return c.Send(ctx, line)
	}
	if !c.switching.TryLock() {
		return "", ErrBusy
	}
	defer c.switching.Unlock()
	if stage2 != "" {
		c.mu.Lock()
		c.lastRules = stage2
		c.mu.Unlock()
	}
	report := reporter(progress)
	report(PhaseLoad, "Stap 1 versturen …")
	return "", c.twoStep(ctx, stage1, stage2, time.Duration(wait)*c.timingNow().Second, report)
}

var reLieloWait = regexp.MustCompile(`;\s*lielo_wait\s+(\d+)\s*;?`)

// SplitLieloWait splitst een regel zoals [regex]::Split in de .bat:
// stap 1, N seconden, stap 2 (tot een eventuele volgende lielo_wait).
func SplitLieloWait(line string) (stage1 string, seconds int, stage2 string, ok bool) {
	locs := reLieloWait.FindAllStringSubmatchIndex(line, 2)
	if len(locs) == 0 {
		return "", 0, "", false
	}
	l := locs[0]
	n, err := strconv.Atoi(line[l[2]:l[3]])
	if err != nil {
		return "", 0, "", false
	}
	end := len(line)
	if len(locs) > 1 {
		end = locs[1][0]
	}
	return strings.TrimSpace(line[:l[0]]), n, strings.TrimSpace(line[l[1]:end]), true
}

func (c *Controller) twoStep(ctx context.Context, stage1, stage2 string, minWait time.Duration, report Progress) error {
	if _, err := c.Send(ctx, stage1); err != nil {
		return fmt.Errorf("stap 1 mislukt: %w", err)
	}
	report(PhaseWait, "Map laden, wachten op de server …")
	if err := c.WaitReady(ctx, minWait); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Zoals de .bat: toch proberen de regels te sturen.
		report(PhaseWarning, "Server reageert (nog) niet; regels toch proberen.")
	}
	if stage2 != "" {
		report(PhaseRules, "Regels toepassen …")
		if _, err := c.Send(ctx, stage2); err != nil {
			return fmt.Errorf("regels versturen mislukt (kies [A] om het opnieuw te proberen): %w", err)
		}
	}
	c.mu.Lock()
	url := c.logURL
	c.mu.Unlock()
	if url != "" {
		report(PhaseLogSetup, "Logsetup versturen …")
		if err := c.SendLogSetup(ctx); err != nil {
			return fmt.Errorf("logsetup mislukt: %w", err)
		}
	}
	report(PhaseDone, "Klaar. Klopt iets niet (bots, rondes)? Kies [A] om de regels opnieuw te sturen.")
	return nil
}

// WaitReady is Wait-Server uit de .bat: eerst minWait wachten, dan "status"
// proberen tot er een niet-lege uitvoer komt (hooguit MaxWait), dan nog
// Settle wachten. Geeft ErrNotReady als de server niet op tijd antwoordt.
func (c *Controller) WaitReady(ctx context.Context, minWait time.Duration) error {
	t := c.timingNow()
	if err := sleep(ctx, minWait); err != nil {
		return err
	}
	deadline := time.Now().Add(t.MaxWait)
	for {
		actx, cancel := context.WithTimeout(ctx, t.Attempt)
		out, err := c.rcon.Exec(actx, "status")
		cancel()
		if err == nil && strings.TrimSpace(out) != "" {
			return sleep(ctx, t.Settle)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().Add(t.Poll).After(deadline) {
			return ErrNotReady
		}
		if err := sleep(ctx, t.Poll); err != nil {
			return err
		}
	}
}

func (c *Controller) timingNow() Timing {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.timing
	if t.Attempt <= 0 {
		t.Attempt = 10 * time.Second
	}
	if t.Second <= 0 {
		t.Second = time.Second
	}
	return t
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	tm := time.NewTimer(d)
	defer tm.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-tm.C:
		return nil
	}
}

func reporter(p Progress) Progress {
	if p == nil {
		return func(Phase, string) {}
	}
	return p
}

func clean(s string) string {
	return strings.TrimSpace(strings.NewReplacer(`"`, "", ";", "").Replace(s))
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
