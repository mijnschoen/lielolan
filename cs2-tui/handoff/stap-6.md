# Stap 6 – TUI basis  (18-12-2026, bouwagent stap 6)

## Gebouwd
Alleen `internal/ui` en `cmd/lielolan-cs2` gewijzigd; geen API-aanvullingen in andere pakketten, geen nieuwe modules (Bubbles v2 staat niet in go.mod, dus niet gebruikt: eigen eenvoudige lijst/tekstinvoer).
- `internal/ui/app.go` – de kern zonder terminal (`App`, veilig voor gelijktijdig gebruik):
  - `Options{ConfigPath, DataDir, ExeDir, WorkDir, ListenAddr, NoServerLogs, NoLogSetup}`, `ResolveConfigPath(o)`: `--config`, anders de eerste bestaande van `<exe-map>/lielo-cs2.ini` en `<werkmap>/lielo-cs2.ini`, anders naast de exe. Bestaat de ini nog niet, dan wordt hij bij de start geschreven (wachtwoord en geheim blijven zo gelijk).
  - `NewApp(o) (*App, error)`: config laden (fout bij parsen = waarschuwing in het Log), datamap = `--data`, anders `Config.DataDir` relatief aan de map van de ini (standaard `lielolan-data` naast de exe), `store.OpenServer`, `ingest.New`, `spelers.ini`, RCON-client + `control.Controller`.
  - `Start()`: bij Role=stats de HTTP-listener (`StartListener`, altijd op alle interfaces `:<ListenPort>`; `ReadHeaderTimeout`/`ReadTimeout`), en op de achtergrond `ImportServerLogs()` (`server.Find()` → `ImportDir(LogDir)`, nooit `ImportFile` per bestand) en `SendLogSetup()` (niet blokkerend; fout → Log).
  - `Rebuild(force) (*stats.Model, changed bool)`: één `stats.Cache` per store; bouwt alleen opnieuw als `Store.Version()` of de spelers.ini-versie veranderde. `Model()`, `Tail()` (laatste 30 logregels).
  - `UpdateConfig(func(*config.Config) error)`: valideren → `Save` → RCON-client vervangen, teams, log-URL (`server.SuggestLogURL`), listener herstarten als rol/poort/geheim veranderde. `Config()` geeft een kopie.
  - `UpdatePlayers(func(*stats.PlayerDirectory))` → `SavePlayersINI`. `Export()` → `export.WriteAll(<data>/export, m)`.
  - `StartServer(ctx, map)` ([H]: Find → StartServer → Server=127.0.0.1 opslaan → AfterStart → info), `Firewall(ctx)` ([F]), `InfoLines()` ([I] + log-URL).
  - `RCONStatus()`: via `rcon.Client.Connected()` (atomic, blokkeert niet) + laatste fout. RCON-client zit achter een eigen `Executor` (`swapExec`) zodat hij bij nieuwe instellingen vervangen kan worden; de oude wordt met `go Close()` gesloten.
  - `LogBuffer` (meldingen, voortgang van control, RCON-uitvoer; max. 400).
- `internal/ui/scoreboard.go`: `CurrentBoard(m)` (lopende wedstrijd via `LiveView`, anders de laatste afgelopen), `BoardLines/BoardText` (platte tekst, ook voor headless), `Timeline` (`1:A 2:B | 3:A 4:A`, `|` = kantwissel), `StatsLines(m, scope, teams, sortKey, desc)`, `WeekendText`.
- `internal/ui/model.go` + `views.go`: Bubble Tea v2-model (`NewModel(app)`), tabs, dialogen (bevestigen, lijst, tekstinvoer met plakken), statusbalk, huisstijl (#2340d8 / #ff5a36, `NormalBorder`, geen emoji of pijltekens).
- `internal/ui/headless.go`: `RunHeadless(ctx, app, w, interval)`.
- `cmd/lielolan-cs2/main.go`: vlaggen `--config`, `--data`, `--headless`, `--interval` (standaard 10s), `--print-stats` (scorebord + weekendtabel, geen servercontact), `--import <map>` (logbestanden uit een map, bijv. een gekopieerde logmap), `--version`.

## Gebruiksaanwijzing (toetsen)
Overal: **Tab / Shift+Tab** of **F1–F6** = scherm wisselen, **E** = exporteren (CSV + samenvatting naar `lielolan-data\export`), **Q** of Ctrl+C = afsluiten (de server blijft draaien). In een dialoog: pijltjes + Enter, **Esc** = terug; bevestigen met **J**/Enter, **N** = nee.
- **F1 Bediening** – dezelfde letters als de .bat: **H** server starten (bevestigen + startmap), **F** firewall (admin), **I** info/IP, **V** naar Instellingen, **1**–**4**, **6** modus → maplijst (aanraders eerst, "Andere map typen ..."), **5** fun-ronde → map, **7** aantal spelers → map, **8** Workshop-lijst, **O** oneven-keuze, **W** warmup stoppen, **P** pauze, **U** verder, **R** herstart (bevestigen), **S** teams wisselen, **B** bots eruit, **A** regels opnieuw, **C** eigen commando (plakken mag; `; lielo_wait N` werkt), **L** logsetup opnieuw. Voortgang van een wissel staat onder "Laatste meldingen".
- **F2 Live** – scorebord van de lopende wedstrijd (anders de laatste afgelopen): stand, rondetijdlijn, per team K/D/A/ADR/HS%/schade.
- **F3 Statistieken** – links/rechts = soort (wedstrijd, ronde, serie, dag, weekend), op/neer = welke, **T** = spelers/teams, **S**/Shift+S = sorteerkolom (gemarkeerd met `v`/`^`), **O** = volgorde.
- **F4 Spelers** – op/neer, **A**/**B** = vast team, **X** = geen vast team, **N**/Enter = naam, **+** = Steam-ID toevoegen, **D** = uit spelers.ini, **1**/**2** = naam van team A/B. Alles direct opgeslagen in `lielolan-data\spelers.ini`; `(A)` = laatst gezien in team A (niet vast).
- **F5 Instellingen** – op/neer, Enter = wijzigen (Rol en Demo wisselen direct), **L** = logsetup opnieuw. Direct opgeslagen in `lielo-cs2.ini` en toegepast. Onderaan: status logontvanger, log-URL, datamap.
- **F6 Log** – meldingen + RCON-uitvoer, laatste logregels van de server; **I** = lokale logbestanden opnieuw inlezen, **L** = logsetup opnieuw.
- Statusbalk: RCON (ok / niet verbonden / fout), logstroom (laatste regel x s geleden), aantal opgeslagen regels, aantal lopende acties.
- Zonder terminal: `lielolan-cs2.exe --headless` (scorebord naar de console bij wijziging, hooguit elke `--interval`); `lielolan-cs2.exe --print-stats [--import map]`.

## Testen
- `cd cs2-tui && ./build.sh all` slaagt (vet, alle tests, `dist/lielolan-cs2.exe` 9,9 MB). `go test -race ./internal/ui` groen.
- `internal/ui/ui_test.go` (8 tests, directe Update-aanroepen, geen teatest; Cmd's worden synchroon uitgevoerd): tabwissel (Tab, Shift+Tab, F3, V, Q, View op elk scherm); W/P/U/S/B sturen de juiste commando's naar `rcontest`; R en H vragen bevestiging (N/Esc annuleert); [1] → maplijst → de_inferno: stap 1 (`game_mode 1 … changelevel de_inferno`), stap 2 (`mp_maxrounds 24`), logsetup (`/log/test42`); [5] fun, [C] eigen commando via getypte tekst, [O] oneven; Instellingen: poort en teamnaam opgeslagen in de ini en toegepast op de controller, ongeldige poort geweigerd; **e2e**: `App.Start()` met listener op 127.0.0.1:0, `match1.http.txt` 2× via echte HTTP-POSTs → 222 regels, scorebord met de gouden totalen uit `logline/testdata/README.md` (Martijn 5/1/1 ADR 112,3 HS 60% schade 449, Henk, Klaas, Piet; 3–1; tijdlijn `1:A 2:B | 3:A 4:A`), weekendtabel, Live/Statistieken-scherm, spelers.ini via toets B, export; headless-uitvoer; `ResolveConfigPath`.
- Handmatig: linux-build `--headless` + Python-POST van de fixture → zelfde scorebord; `--print-stats --import internal/logline/testdata` idem.

## Beslissingen en afwijkingen van PLAN.md
- De listener bindt altijd op alle interfaces (`:<ListenPort>`); `ListenHost` blijft alleen het adres in de log-URL (binden op een niet-lokaal adres zou falen).
- Datamap relatief aan de map van de ini (= naast de exe in het normale geval).
- Wijzigingen in Instellingen en Spelers worden direct opgeslagen (geen aparte opslaan-knop). `DataDir` geldt pas na een herstart.
- Wachtwoord met `"` of `;` wordt in de UI geweigerd (controle stap 5, mag).
- Live toont na het einde van een wedstrijd de laatste afgelopen wedstrijd (een afgebroken poging wordt overgeslagen).
- Bots staan in het scorebord (bij hun team), zoals `PlayerTable` ze geeft.
- Extra toets **L** (logsetup opnieuw) in Bediening, Instellingen en Log.

## Niet geverifieerd / aannames (test thuis)
- Niets op Windows gedraaid: weergave in conhost/Windows Terminal (kaders `┌─┐`, kleuren), F-toetsen en Shift+Tab in conhost, plakken (bracketed paste) in conhost; [H] en [F] (Windows-code uit stap 5).
- `stats.Label` gebruikt `·` en `–`; die staan in de gangbare consolefonts, maar zijn niet in conhost gezien.

## Open punten en aanwijzingen voor de volgende stap
- Stap 7: scherm **Stemming** toevoegen als extra tab in `TabNames` (+ `views.go`); chatregels komen via `Store`/`Rebuild` of een `Ingester.OnNew`-haak. Demo-schakelaar staat al in Instellingen (`Config.Demo`), maar doet nog niets: bij `UpdateConfig`/start `Ctrl.SetStage1Extra(...)` zetten en `tv_record` bij Match_Start.
- Stap 8: kopiëren naar klembord (`export.Summary`) ontbreekt bewust; de export-knop (E) werkt al.
- Logbestanden worden alleen bij de start en met [I] in het Log-scherm ingelezen (geen periodieke herimport).
- Bij een lange wissel kan de gebruiker andere acties starten; control weigert een tweede wissel met `ErrBusy` (melding in het Log).
