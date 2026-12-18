# Stap 5 – server (Windows)  (18-12-2026, bouwagent)

## Gebouwd
Pakket `internal/server` (pakketcommentaar in `vdf.go`; `doc.go` is weg).
- `vdf.go`: tekst-KeyValues-parser. `ParseVDF([]byte) (*KV, error)` met `KV{Key, Value, Children}`, `(*KV).Child(key)` (hoofdletterongevoelig), `IsBlock()`. Kent `"..."` met `\\ \" \n \t`, kale tokens, `//`-commentaar, BOM. `LibraryFolders([]byte) ([]Library, error)`, `Library{Path, Apps []string}`, `HasApp(id)`; nieuw formaat (`"0" { "path" … "apps" { "730" … } }`) en oud (`"1" "D:\\Lib"`).
- `find.go`: `Install{Library, GameDir, Exe, LogDir}` (Windows-paden: `…\game\bin\win64\cs2.exe`, `…\game\csgo\logs`). `Find() (Install, error)` = `Locate(SteamRoots(), osFS)`. `Locate(roots, FS)`, `Candidates(roots, FS) []string`, `InstallAt(library)`. Interface `FS{ReadFile, Exists}`. Zoekvolgorde: bibliotheken met app 730 (volgens de vdf) → Steam-mappen uit het register → overige bibliotheken → `C:\Program Files (x86)\Steam`; dubbele paden (hoofdletters, `/` vs `\`) eruit. `ErrNotFound` (NL-tekst van de .bat), `CS2AppID`.
- `find_windows.go`: `SteamRoots()` leest `SteamPath`/`InstallPath` uit HKCU\Software\Valve\Steam, HKLM\SOFTWARE\WOW6432Node\Valve\Steam en HKLM\SOFTWARE\Valve\Steam via `golang.org/x/sys/windows/registry`. `find_other.go`: `nil`.
- `start.go`: `StartArgs(cfg *config.Config, mapName string) []string` = argumentregel van [H] + `+log on +sv_logfile 1 +mp_logdetail 3` (`LogArgs`). `CommandLine(exe, args) string` (weergave). `StartServer(in Install, cfg, map) (pid int, err error)` (controleert map met `control.ValidMap` → `ErrBadMap`, en een leeg wachtwoord). `AfterStart(ctx, ctrl *control.Controller) error`: `WaitReady(20 s)` → `ApplyRules(presets.CompRules(24, team1, team2))` (teams uit `ctrl.Params()`) → `SendLogSetup`; bij `control.ErrNotReady` geen regels (zoals de .bat). UI-teksten `HintKeepWindow`, `HintPlayLocal` (+ poort erachter plakken). `ErrUnsupported`.
- `start_windows.go`: `Start(exe, args) (pid, error)` via `syscall.CreateProcess` met `CREATE_NEW_CONSOLE`, werkmap = map van de exe, géén doorgegeven handles (anders gaat de serverconsole naar NUL, wat `os/exec` zou doen). Wacht niet; het proces blijft draaien als de tool stopt. `start_other.go`: `ErrUnsupported`.
- `firewall.go`: `FirewallOptions{CS2Exe, ListenPort, SetPrivate}`, `FirewallScript(o) (string, error)`: per regel eerst `Remove-NetFirewallRule` (geen dubbele regels bij herhalen), dan `New-NetFirewallRule` zoals de .bat: `RuleCS2` = "LieLoLan CS2" (`-Program cs2.exe`, zelfde naam als de .bat) en `RuleTool` = "LieLoLan CS2-tool" (`-Protocol TCP -LocalPort <ListenPort>`); optioneel `Set-NetConnectionProfile Private`. `ElevatedArgs(script) []string`: argumenten voor `powershell.exe` die `Start-Process powershell -Verb RunAs -Wait -PassThru … -EncodedCommand` doet en de exitcode doorgeeft (1223 = UAC geweigerd). `EncodePS`/`DecodePS` (UTF-16LE + base64). Fouten `ErrCancelled`, `ErrFirewall`, `ErrNothingToDo`; melding `MsgFirewallDone`.
- `firewall_windows.go`: `RunFirewall(ctx, o) error` (blokkeert tot het elevated venster dicht is; draai in een `tea.Cmd`). `firewall_other.go`: `ErrUnsupported`.
- `lan.go`: `LANAddrs() ([]Addr, error)`, `Addr{IP, Net, Interface, Virtual}`; filtert down/loopback/link-local/IPv6; virtuele adapters (vEthernet/WSL/Hyper-V/VirtualBox/VMware/Docker/VPN/Tailscale/ZeroTier/Radmin/Hamachi, CGNAT 100.64/10) achteraan met `Virtual=true`; privéadressen voor publieke. `LANIPs(addrs) []string` (echte adapters, anders de virtuele). `SuggestLogHost(server, addrs)`: server = loopback/localhost/leeg of een eigen adres → `127.0.0.1`; anders het eigen adres in het subnet van de server; anders het eerste LAN-adres. `SuggestLogURL(cfg, addrs)` (ListenHost uit de ini wint; "" bij rol bediening). `NeedsToolFirewall(cfg, addrs)`. `InfoLines(cfg, ips) []string` = [I] uit de .bat.

## Testen
- `cd cs2-tui && ./build.sh test` (of `mise exec -- go test -race ./internal/server`); `GOOS=windows go vet ./...` en `GOOS=windows go test -c ./internal/server` slagen.
- 10 tests in `server_test.go`: vdf (nieuw en oud formaat, escapes, BOM, foutgevallen), Locate/Candidates met nep-FS (730-bibliotheek eerst, registerpad met `/` en kleine letters, terugval, standaardmap, niet gevonden), StartArgs (exacte regel + controle dat de regel in de .bat nog dezelfde is), CommandLine, StartServer (slechte map, stub), FirewallScript + ElevatedArgs (binnenste script terug-gedecodeerd, `'` in pad), EncodePS ("Privé"), filterAddrs/LANIPs/SuggestLogHost/SuggestLogURL/NeedsToolFirewall, InfoLines, AfterStart tegen `rcontest` (volgorde status → regels → logsetup).
- Fixtures: `internal/server/testdata/libraryfolders.vdf` (3 bibliotheken, 730 in D:\SteamLibrary, CRLF, commentaar, `\"` in label), `libraryfolders_old.vdf`.

## Beslissingen en afwijkingen van PLAN.md
- Register via `golang.org/x/sys/windows/registry` (v0.47.0 stond al in go.mod/go.sum als indirect). go.mod is niet aangepast; `go mod tidy` zou alleen het `// indirect`-commentaar weghalen.
- Firewall: de cs2.exe-regel heet net als in de .bat "LieLoLan CS2" en wordt eerst verwijderd en dan opnieuw gemaakt (de .bat maakt bij elke [F] een extra regel). Een fout bij `Set-NetConnectionProfile` (bijv. domeinnetwerk) wordt genegeerd, zoals in de .bat.
- `Start` gebruikt `CreateProcess` direct in plaats van `os/exec`, omdat `os/exec` NUL-handles meegeeft.
- Startparameters: wachtwoord met een spatie wordt correct gequote (de .bat zou het splitsen).

## Niet geverifieerd / aannames (test thuis)
- Niets is op Windows gedraaid: registerlezen, `CreateProcess` met een eigen consolevenster, de elevated PowerShell (UAC-weigering → exitcode 1223 via `-ErrorAction Stop`), en of de buitenste PowerShell de TUI-console niet verstoort (uitvoer wordt opgevangen).
- `net.Interfaces()` op Windows geeft de vriendelijke adapternamen ("Ethernet", "vEthernet (WSL)"); de herkenning van virtuele adapters is een naamheuristiek.
- `+log on +sv_logfile 1 +mp_logdetail 3` als startparameters (PLAN §5 "niet geverifieerd").

## Open punten en aanwijzingen voor de volgende stap
- Stap 6 (TUI), knop H: `in, err := server.Find()` → mapkeuze (`presets.MapsComp`, `RecComp`) → `server.StartServer(in, cfg, map)` → `cfg.Server = "127.0.0.1"; cfg.Save(...)` → RCON-client opnieuw maken → `ctrl.SetLogURL(server.SuggestLogURL(cfg, addrs))` → `server.AfterStart(ctx, ctrl)` in een `tea.Cmd` → `HintKeepWindow`, `InfoLines`, `HintPlayLocal + port`.
- Knop F: `server.RunFirewall(ctx, server.FirewallOptions{CS2Exe: in.Exe (leeg als niet gevonden), ListenPort: cfg.ListenPort (alleen als NeedsToolFirewall of Role=stats), SetPrivate: true})`.
- Knop I: `addrs, _ := server.LANAddrs(); server.InfoLines(cfg, server.LANIPs(addrs))`. Logsetup-URL bij de start: `server.SuggestLogURL(cfg, addrs)`.
- Logbestanden opnieuw inlezen (stap 2/6): `Install.LogDir`.
- Tijdens deze stap werkte een andere agent in `internal/rcon` (tijdelijk faalde de build); `./build.sh all` slaagde daarna met die (niet door mij gecommitte) wijzigingen.

## Controle
(18-12-2026, controle-agent; alleen gelezen en gedraaid, geen code gewijzigd.)

Gedraaid: `./build.sh all` ok (exe 4,6 MB, alle tests groen); `GOOS=windows go vet ./...` ok; `go test -race ./internal/server/...` ok (10 tests); `go mod tidy -diff` offline (GOPROXY=off) — zie hieronder.

Blokkerend: geen.

Moet:
- **go.mod niet tidy.** `go mod tidy -diff` zet `golang.org/x/sys v0.47.0` in het eerste require-blok (direct) en haalt de `// indirect`-regel weg. De overdracht zegt dat tidy "alleen het commentaar weghaalt"; het is wel een wijziging. Met `GOFLAGS=-mod=mod` past `GOOS=windows go vet` go.mod ook zelf aan (tijdens de controle teruggezet). Oplossing: `GOPROXY=off mise exec -- go mod tidy` (werkt offline) en go.mod meecommitten.

Mag:
- **Wachtwoord met `"` of `;`.** `Start` gebruikt `syscall.EscapeArg` (MSVC-regels: `\"`, backslashes voor een `"` verdubbeld). Voor paden met spaties (`Program Files (x86)`, `Counter-Strike Global Offensive`) en een wachtwoord met een spatie is dat goed, en `lpApplicationName` wordt los meegegeven. Maar de commandoregelparser van CS2/Source kent waarschijnlijk geen `\"`-escape. Een `"` in het wachtwoord komt dan verkeerd aan, en een `;` kan na `+rcon_password` als scheidingsteken van commando's werken. Advies: in `StartServer` een wachtwoord met `"`, `;` of regeleinde weigeren (zoals `ValidMap`), of dat bij het invoeren in de UI controleren. De bewering "de .bat zou het splitsen" (wachtwoord met spatie) is niet geverifieerd: `+cvar a b` kan in Source ook als één waarde "a b" aankomen. Formuleer het voorzichtiger.
- **Get-NetConnectionProfile zonder -ErrorAction.** Onder `$ErrorActionPreference='Stop'` geeft `Get-NetConnectionProfile` zonder netwerkverbinding een fout. De catch geeft dan exitcode 2 (`ErrFirewall`), terwijl de regels al gemaakt zijn. Advies: `Get-NetConnectionProfile -ErrorAction SilentlyContinue | ...`. Ook staat in `MsgFirewallDone` "netwerk op Privé gezet", ook als dat stil mislukte (domeinnetwerk). Dat is een kleinigheid.
- **psQuote** verdubbelt alleen `'`. PowerShell ziet ook de typografische quotes U+2018–U+201B als enkele aanhalingstekens. In Steam-paden komen die praktisch nooit voor; voor de volledigheid kun je ze ook verdubbelen.
- In de buitenste PowerShell geeft elke fout van `Start-Process` 1223 (`ErrCancelled`), niet alleen een UAC-weigering. Dat is acceptabel, de melding dekt het ("of geen beheerdersrechten").

In orde bevonden:
- Startargumenten: volgorde en waarden gelijk aan `$argLine` van [H] (`-dedicated -console -usercon -port P -maxplayers 12 +sv_lan 1 +game_type 0 +game_mode 1 +map M +rcon_password W +hostname LieLoLan`) plus `+log on +sv_logfile 1 +mp_logdetail 3`. De werkmap is de map van de exe, met `CREATE_NEW_CONSOLE`, zonder overgeërfde handles en zonder wachten (zoals Start-Process). De map wordt gevalideerd, en een leeg wachtwoord wordt geweigerd.
- Register: HKCU `Software\Valve\Steam` en HKLM `SOFTWARE\WOW6432Node\Valve\Steam` (SteamPath én InstallPath, zoals de .bat), plus HKLM `SOFTWARE\Valve\Steam` (onschadelijk). `/` wordt `\`.
- vdf-parser: `\\ \" \n \t` (onbekende escapes blijven letterlijk), kale tokens, `//`-commentaar, BOM, CRLF, lege blokken, hoofdletterongevoelige sleutels, oud en nieuw formaat, meerdere bibliotheken. Een ontbrekend of kapot bestand slaat alleen die Steam-map over; de registermappen en `C:\Program Files (x86)\Steam` worden daarna nog geprobeerd. Dubbele paden worden hoofdletterongevoelig verwijderd.
- Firewall: de scriptsyntaxis klopt (try/catch, `| Out-Null`, `exit 2`), de paden staan tussen enkele quotes met `''`, en `Remove-` vóór `New-NetFirewallRule` voorkomt dubbele regels (dezelfde DisplayName als de .bat). Elevatie gaat via `Start-Process powershell -Verb RunAs -Wait -PassThru -ErrorAction Stop`, met de exitcode via `exit $p.ExitCode`. Het binnenste script gaat als `-EncodedCommand` (base64, zonder spaties, veilig in `-ArgumentList`). Of `$p.ExitCode` met `-Verb RunAs` op Windows PowerShell 5.1 echt gevuld is: test thuis (bij `$null` wordt het `exit 0`, dus geen valse fout).
- Blokkeren: `RunFirewall` gebruikt `exec.CommandContext`. `AfterStart` is ctx-gestuurd. `Start` wacht niet. `Find` en `LANAddrs` doen alleen snelle lokale I/O zonder ctx, en dat is acceptabel.
- De overdracht klopt met de code (functies, bestanden, testaantal, fixtures). De enige onjuistheid is de go.mod-opmerking hierboven.
