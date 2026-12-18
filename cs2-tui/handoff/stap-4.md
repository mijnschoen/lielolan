# Stap 4 – rcon + presets + control + config  (18-12-2026, bouwagent)

## Gebouwd
- `internal/rcon` (`rcon.go`): Source-RCON-client, gedrag als `Invoke-Rcon` in de .bat.
  - `New(addr, password string) *Client`; velden `DialTimeout` (3 s), `AuthTimeout` (5 s), `FirstTimeout` (2,5 s), `MoreTimeout` (400 ms).
  - `(*Client).Exec(ctx, command) (string, error)`, `Close()`, `Connected() bool`. `ErrAuth` (auth-id -1), `ErrClosed`.
  - Auth type 3, leest tot 4 pakketten en slaat het lege type-0-pakket over; exec type 2; multi-packet: lezen tot `MoreTimeout` stilte; antwoorden met een ander id (late antwoorden) worden genegeerd.
  - Eén blijvende verbinding. Vóór elk commando een korte levenscheck (5 ms lezen); is de verbinding dicht, dan eerst opnieuw verbinden. Een commando gaat dus nooit twee keer.
  - Zoals de .bat: géén fout als er geen antwoord komt of als de server de verbinding ná het versturen sluit (mapwissel); de uitvoer is dan leeg. Fouten alleen bij verbinden, auth en schrijven, en bij een afgelopen context.
  - Hulpfuncties: `Packet{ID, Type, Body}.Encode()`, `ReadPacket(io.Reader)`.
- `internal/rcon/rcontest`: nep-server. `Start(password) (*Server, error)`, `Addr()`, `Close()`, `DropAll()`, `On(cmd, replies ...Reply)` (gescripte antwoorden per exact commando, op volgorde), `Commands()`, `CommandsExcept(skip...)`, `Auths() (ok, failed)`. `Reply{Packets, Drop, Silent, Delay}`, `Text(s)`, `Multi(...)`, `Drop`, `Silent`. Standaard: `status` → `StatusText`, `echo X` → `X`, de rest één leeg pakket. Stuurt bij de auth eerst een leeg type-0-pakket.
- `internal/presets`: `presets.go` (handgeschreven types) + `presets_gen.go` (gegenereerd, `//go:generate go run ./gen -bat ../../../../lielolan/LieLoLan-CS2.bat -out presets_gen.go`).
  - Constanten `Reset`, `Base`, `AntiGhost`; `MapsComp`, `MapsAR`, `MapsWing`, `MapsRetake`; `RecComp`, `RecAR`, `RecWing`, `RecRetake` (aantal aanraders, uit `$RecComp` en de `Select-Map`-aanroepen).
  - `Uneven`, `Fun []Option{Key, Name, Cmd}`; `Workshop []WorkshopMap{Name, ID, Kind, Cmd}`.
  - `CompRules(rounds int, team1, team2 string) string`, `WingRules(team1, team2 string) string`, `RetakeRules(n int) string`.
  - Menu-modi als `Mode{Key, Name, GameType, GameMode, Maps, Rec, Rules func(RuleParams) string}`: `ModeComp24`, `ModeComp16`, `ModeArmsRace`, `ModeDeathmatch`, `ModeFun`, `ModeWingman`, `ModeRetakes`, `ModeWorkshopComp/AR/Casual`. Ook de inline regels uit het menu (AR, DM, fun, Workshop) komen uit de .bat. `RuleParams{Team1, Team2, Players, FunCmd, Extra}`.
  - `Modes()`, `ModeByKey(key)`, `WorkshopMode(kind)`, `FindOption(opts, key)`, `Menu []MenuItem{Key, Label}` (alle menuregels van de .bat, voor de TUI).
- `internal/presets/gen` (`main.go`): `Generate(bat []byte) ([]byte, error)`. Kent alleen de PowerShell-vormen die in de .bat staan (`"$Var"`, `$($Cfg.Team1)`, `` `" ``, `(Get-CompRules 24)`, `((Get-CompRules 16) + $x)`, de vaste `$t`- en `$x`-regels) en geeft bij iets onbekends een fout.
- `internal/control` (`control.go`):
  - `New(ex Executor) *Controller` (`Executor` = `Exec(ctx, cmd) (string, error)`, wat `*rcon.Client` is). `SetTiming(Timing)`, `DefaultTiming()` (15 s min, 120 s max, poll 3 s, settle 3 s, 10 s per poging), `SetTeams(t1, t2)` (haalt `"` en `;` weg), `SetLogURL(url)`, `SetStage1Extra(cmds)` (bijv. demo: `tv_enable 1; tv_delay 0` vóór de mapwissel), `LastRules() (rules, extra)`, `Params()`.
  - Wissels (stap 1 → `WaitReady` → stap 2 → logsetup): `SwitchMode(ctx, gameType, gameMode, mapName, rules, progress) error`, `Mode(ctx, presets.Mode, mapName, RuleParams, progress)`, `Competitive(ctx, 24|16, map, p)`, `ArmsRace`, `Deathmatch`, `Fun(ctx, funKey, map, p)`, `Wingman`, `Retakes(ctx, 4..8, map, p)`, `Workshop(ctx, presets.WorkshopMap, p)`. Hooguit één wissel tegelijk (`ErrBusy`).
  - `Progress func(Phase, msg string)` met `PhaseLoad`, `PhaseWait`, `PhaseRules`, `PhaseLogSetup`, `PhaseDone`, `PhaseWarning` (NL-teksten).
  - Losse acties: `EndWarmup`, `Pause`, `Unpause`, `Restart`, `SwapTeams`, `KickBots`, `Uneven(ctx, key)`, `ReapplyRules(ctx)` (`ErrNoRules`; plakt de [O]-keuze erachter), `ApplyRules(ctx, rules)` (voor Start-Server), `Send(ctx, cmd)`, `SendLogSetup(ctx)`, `Custom(ctx, line, p) (string, error)` met `lielo_wait N`.
  - `LogSetupCommand(url)`, `MapCommand(map)` (cijfers → `host_workshop_map`), `ValidMap`, `SplitLieloWait(line)`, `WaitReady(ctx, minWait)` (`ErrNotReady`).
- `internal/config` (`config.go`): `Load(path) (*Config, error)` (geen bestand = standaardwaarden), `Parse(text)`, `Default()`, `(*Config).Save(path)`, `Format()`, `Values()`, `Get(key)` (ook onbekende sleutels), `RCONAddr()`, `LogURL(host)`, `CleanTeamName(s)`. Velden: `Server`, `Port int`, `Password`, `Team1`, `Team2`, `Role` (`RoleStats` "stats" / `RoleControl` "bediening"), `ListenPort int` (standaard 27080), `ListenHost`, `Secret` (willekeurig, 16 hex), `Demo bool` ("aan"/"uit"), `DataDir` ("lielolan-data"), `ServerID` ("lielolan"). `FileName = "lielo-cs2.ini"`, `Keys`.

## Testen
- `cd cs2-tui && ./build.sh all`: vet + tests + windows-exe slagen. `GOOS=windows go build ./internal/...` slaagt ook. Met `-race` groen.
- 27 tests: rcon 8 (auth goed/fout, multi-packet, laat antwoord genegeerd, herverbinden na drop, drop tijdens een commando = één keer verstuurd, geen server, contextannulering); control 9 (volgorde stap 1 → 3× status (drop, stil, ok) → stap 2 → logsetup + fasen; Workshop + stage-1-extra zonder logsetup; alle modi; W/P/U/R/S/B/O/A incl. Extra-herhaling en reset na wissel; `lielo_wait`; SplitLieloWait; server nooit klaar; annuleren + ErrBusy; stap-1-fout); config 4 (ontbrekend bestand, round-trip met een .bat-ini incl. onbekende sleutel en stabiliteit, varianten, LogURL); presets 3 + gen 3 (`TestGeneratedUpToDate`: presets_gen.go == Generate(.bat); conversie; gewijzigde .bat geeft een fout).
- Geen fixtures; de tests lezen `lielolan/LieLoLan-CS2.bat` direct.
- Na een wijziging in de .bat: `cd cs2-tui/src && mise exec -- go generate ./internal/presets`.

## Beslissingen en afwijkingen van PLAN.md
- RCON houdt één verbinding open (de .bat verbindt per commando). Een drop ná het versturen is geen fout (zoals de .bat); de wachtlus telt "status" daarom pas als klaar bij een niet-lege uitvoer (strenger dan de .bat, die al een geslaagde auth genoeg vindt).
- Na een time-out van het wachten stuurt `SwitchMode` de regels toch (zoals de .bat) en meldt `PhaseWarning`.
- `Custom` met `lielo_wait` stuurt na stap 2 óók de logsetup (het is een mapwissel). Een lege stap 2 wordt niet verstuurd. Bij meerdere `lielo_wait` gaat alleen het deel tot de tweede mee (zoals `[regex]::Split` + `$parts[2]`).
- Mapnamen met spatie, `;` of aanhalingstekens worden geweigerd.
- Config schrijft CRLF en behoudt volgorde, commentaar en onbekende sleutels; dubbele sleutels: de laatste waarde telt bij lezen (zoals de .bat), bij schrijven blijft alleen de eerste regel. Een leeg wachtwoord wordt `lielo` + 4 cijfers (zoals de .bat), pas opgeslagen bij `Save`. `Stats=uit` (PLAN §1) wordt gelezen als `Role=bediening`. Role/Demo accepteren ook Engelse/numerieke waarden.
- De generator haalt ook de inline modusregels uit het menu (AR, DM, fun, Workshop) en de menulabels uit de .bat, zodat de TUI niets hoeft te herhalen.
- De oude `doc.go`'s van de vier pakketten zijn vervangen door pakketcommentaar in de nieuwe bestanden.

## Niet geverifieerd / aannames
- Gedrag van een echte CS2-server: of de RCON-verbinding bij `changelevel` wegvalt, en hoe lange antwoorden (bijv. `cvarlist`) worden verdeeld. De client werkt in beide gevallen, maar dit is niet tegen CS2 getest (test thuis).
- Teamnamen met diakrieten: de .bat schrijft de ini als ASCII en leest met de ANSI-codepagina; de Go-tool schrijft UTF-8. Een naam als "Zolderé" kan in de .bat verminkt raken. Advies voor de handleiding: teamnamen zonder diakrieten.
- Standaardpoort 27080 voor de HTTP-logontvanger is een keuze van deze stap (niet uit PLAN.md).

## Open punten en aanwijzingen voor de volgende stap
- Stap 5 (server): na het starten `ctrl.ApplyRules(ctx, presets.CompRules(24, t1, t2))` en `ctrl.SendLogSetup(ctx)` aanroepen na `WaitReady(ctx, 20*time.Second)`; argumentregel als `Start-Server` in de .bat.
- Stap 6 (TUI): bouw de client met `rcon.New(cfg.RCONAddr(), cfg.Password)`, `ctrl.SetTeams(cfg.Team1, cfg.Team2)`, `ctrl.SetLogURL(cfg.LogURL(lanIP))`. Draai wissels in een `tea.Cmd` en stuur de `Progress`-meldingen als berichten (`program.Send`). Menu-labels: `presets.Menu`; maplijsten + aanraders: `Mode.Maps`/`Mode.Rec`.
- Stap 7 (vote/demo): een pakket "modus + map" = `presets.Mode` + map + `RuleParams` → `ctrl.Mode(...)`. Demo: `ctrl.SetStage1Extra("tv_enable 1; tv_delay 0")` of `"tv_enable 0"`.
- `ErrBusy`: de TUI moet de knop uitschakelen of de melding tonen als er al een wissel loopt.
