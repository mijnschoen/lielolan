package server

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"lielolan/cs2tui/internal/config"
	"lielolan/cs2tui/internal/control"
	"lielolan/cs2tui/internal/presets"
)

// Vaste waarden uit Start-Server in de .bat.
const (
	MaxPlayers = 12
	Hostname   = "LieLoLan"
	// StartMinWait: zoals "Wait-Server 20" na het starten.
	StartMinWait = 20 * time.Second
)

// ErrUnsupported: deze actie kan alleen op Windows.
var ErrUnsupported = errors.New("dit kan alleen op Windows")

// ErrBadPassword: het RCON-wachtwoord bevat " of ; (of een regeleinde); dat
// breekt de startregel (zelfde regel als het instellingenscherm).
var ErrBadPassword = errors.New(`ongeldig RCON-wachtwoord (geen " of ;)`)

// ErrBadMap: ongeldige mapnaam (spatie, ; of aanhalingstekens).
var ErrBadMap = errors.New("ongeldige mapnaam")

// LogArgs zijn de startparameters voor logbestanden (sinds stap 8 ook in de .bat).
var LogArgs = []string{"+log", "on", "+sv_logfile", "1", "+mp_logdetail", "3"}

// StartArgs geeft de argumenten voor cs2.exe: dezelfde als [H] in de .bat
//
//	-dedicated -console -usercon -port <Port> -maxplayers 12 +sv_lan 1
//	+game_type 0 +game_mode 1 +map <map> +rcon_password <Password> +hostname LieLoLan
//	+log on +sv_logfile 1 +mp_logdetail 3
//
// De server start dus in
// competitive; de regels volgen via RCON (AfterStart).
func StartArgs(cfg *config.Config, mapName string) []string {
	port := cfg.Port
	if port == 0 {
		port = config.DefaultPort
	}
	args := []string{
		"-dedicated", "-console", "-usercon",
		"-port", strconv.Itoa(port),
		"-maxplayers", strconv.Itoa(MaxPlayers),
		"+sv_lan", "1",
		"+game_type", "0", "+game_mode", "1",
		"+map", mapName,
		"+rcon_password", cfg.Password,
		"+hostname", Hostname,
	}
	return append(args, LogArgs...)
}

// CommandLine toont de argumenten als één regel (voor de Log-weergave).
// Argumenten met een spatie komen tussen aanhalingstekens.
func CommandLine(exe string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	for _, a := range append([]string{exe}, args...) {
		if a == "" || strings.ContainsAny(a, " \t\"") {
			a = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

// StartServer start de dedicated server voor deze installatie met de
// opgegeven startmap, in een eigen consolevenster (zoals Start-Process in de
// .bat). Daarna moet de caller cfg.Server op 127.0.0.1 zetten en opslaan
// (zoals de .bat) en AfterStart aanroepen.
func StartServer(in Install, cfg *config.Config, mapName string) (pid int, err error) {
	if !control.ValidMap(mapName) {
		return 0, fmt.Errorf("%w: %q", ErrBadMap, mapName)
	}
	if strings.TrimSpace(cfg.Password) == "" {
		return 0, errors.New("geen RCON-wachtwoord ingesteld")
	}
	if strings.ContainsAny(cfg.Password, "\";\r\n") {
		return 0, ErrBadPassword
	}
	return Start(in.Exe, StartArgs(cfg, mapName))
}

// AfterStart doet wat de .bat na het starten doet: 20 s wachten, dan tot de
// server via RCON antwoordt, dan de competitive-regels (24 rondes, met de
// teamnamen van de controller) en, als er een log-URL is, de logsetup.
// Geeft control.ErrNotReady als de server niet op tijd antwoordt; dan zijn
// er geen regels verstuurd (zoals de .bat).
func AfterStart(ctx context.Context, ctrl *control.Controller) error {
	return afterStart(ctx, ctrl, StartMinWait)
}

func afterStart(ctx context.Context, ctrl *control.Controller, minWait time.Duration) error {
	if err := ctrl.WaitReady(ctx, minWait); err != nil {
		return err
	}
	p := ctrl.Params()
	if _, err := ctrl.ApplyRules(ctx, presets.CompRules(24, p.Team1, p.Team2)); err != nil {
		return err
	}
	return ctrl.SendLogSetup(ctx)
}

// Hints voor na het starten (UI-tekst, zoals de .bat).
const (
	HintKeepWindow = "Server draait. Sluit het zwarte servervenster NIET: dan stopt de server."
	HintPlayLocal  = "Zelf meespelen: start CS2 gewoon via Steam en typ in de console:  connect localhost:"
)
