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

## Controle  (18-12-2026, controle-agent stap 6 + mijlpaal A)
Gecontroleerd op commit `1f345dc`. `./build.sh all` slaagt (vet, tests, `lielolan-cs2.exe` 9,9 MB, linux-build); `go test -race -count=1 ./...` groen (ui 9,6 s, geen races).

**Oordeel: 0 blokkerend, 3 moet, 7 mag.** Stap 6 en mijlpaal A zijn in orde; de moet-punten kunnen in stap 7/8 mee.

Goed bevonden:
- Alle menufuncties van de .bat (H F I V 1–8 O W P U R S B A C Q) zitten in Bediening en roepen de juiste `control`/`server`-functies aan; [5] fun → map, [7] 4–8 spelers → map, [8] Workshop-lijst, [O] oneven, R/H met bevestiging. Extra: L (logsetup), E (export).
- Niets blokkeert de UI: RCON-acties, export, [I]-import en `Rebuild` lopen in `tea.Cmd`'s; startimport en logsetup in een goroutine; `RCONStatus` via atomic `Connected()`. Het model wordt alleen in `Update` gewijzigd (de Cmd-closures lezen alleen `m.app`, dat nooit verandert). Synchroon in `Update` blijven alleen kleine dingen: ini/spelers.ini schrijven, `LANAddrs`, listener herstarten.
- Startvolgorde: ini (ontbreekt → standaard + direct geschreven, wachtwoord `lielo####` en geheim willekeurig), datamap, store, ingest, spelers.ini, RCON; `Start()`: listener, daarna op de achtergrond `ImportDir(LogDir)` en de logsetup. Rol bediening: geen listener, geen logsetup (log-URL leeg, dus ook geen `logaddress_delall_http` bij een moduswissel).
- Foutafhandeling (met de echte binary bekeken): server onbereikbaar → "Logsetup niet verstuurd (server niet bereikbaar?) …"; poort bezet → "Logontvanger kan niet starten op :27580 …", de tool draait verder; kapotte ini (`Port=abc`, `ListenPort=99999`, `Role=raar`, rommelregels) → waarschuwing per regel, standaardwaarden, bestand wordt niet overschreven; ontbrekende ini → aangemaakt met CRLF.
- Live/Statistieken komen rechtstreeks uit `stats` (`LiveView`, `PlayerTable`, scopes); scorebord en weekendtabel kloppen met de gouden totalen (zie e2e).
- lielo-cs2.ini: zelfde `Sleutel=Waarde`, CRLF, onbekende regels blijven staan; de .bat leest alle sleutels in en schrijft ze ook terug (extra sleutels gaan niet verloren). spelers.ini wordt alleen door de tool gebruikt en atomisch geschreven.
- Paden naast de exe via `os.Executable` + `EvalSymlinks`; datamap relatief aan de map van de ini.

Bevindingen:
1. **moet** – Na het wijzigen van Luisterpoort, Geheim, Adres in log-URL, Server of Rol (naar stats) in Instellingen wordt de logsetup niet opnieuw gestuurd. De listener verhuist wel, maar de server blijft naar de oude URL posten: de stats stoppen stil tot iemand L drukt of van modus wisselt. Stuur bij die velden automatisch `SendLogSetup` in een `tea.Cmd` (of minstens een flash "Druk L om de server de nieuwe log-URL te geven").
2. **moet** – Geen bescherming tegen twee instanties op dezelfde datamap (bijv. twee keer dubbelklikken). De tweede krijgt "poort bezet" maar opent dezelfde `events.jsonl`, importeert de lokale logbestanden en kan met [I] regels die de eerste intussen via HTTP opsloeg nog eens wegschrijven (zijn ontdubbelingsindex is van het moment van openen) → dubbele kills. Voorstel: een lockbestand in de datamap (exclusief openen; op Windows blijft het vergrendeld zolang het proces leeft) en bij een tweede instantie een duidelijke melding ("De tool draait al") + stoppen of alleen-lezen.
3. **moet** – Teamnamen: Instellingen (Team1/Team2 in lielo-cs2.ini, gebruikt in de wedstrijdregels en de statusregel "teams: Oude Rotten / Jonge Honden") en het scorebord/de statistieken (TeamNames uit spelers.ini, toets 1/2 in Spelers) zijn twee losse bronnen. In de e2e met Team1="Oude Rotten" toonde Live "Team A 3 - 1 Team B". Gebruik Team1/Team2 als standaard voor team A/B zolang spelers.ini geen naam heeft (Team1 begint CT = team A, zoals in de fixture), of maak er één instelling van.
4. **mag** – De listener bindt altijd op alle interfaces. Op de host (log-URL `127.0.0.1`) is dat niet nodig en geeft Windows bij de eerste start toch de firewallvraag. Bind op `127.0.0.1:<poort>` als de log-URL-host loopback is.
5. **mag** – Bij "poort bezet" geen hint dat de tool waarschijnlijk al draait; de tool stuurt dan toch zijn logsetup (dezelfde URL, dus meestal onschuldig). Ook toont de log `[::]:27580`; netter: "poort 27580 (alle netwerkkaarten)".
6. **mag** – Start de exe vanuit Verkenner en faalt `NewApp` (bijv. datamap niet schrijfbaar), dan sluit het consolevenster direct na "Fout: …". Wacht op Enter als stdin een console is.
7. **mag** – `View` past `m.stIdx` aan via `currentScope()` (wijziging buiten `Update`). In Bubble Tea v2 draait View in dezelfde goroutine, dus geen race, maar het hoort in `Update`.
8. **mag** – De weekendtabel van `--print-stats` toont "B BOT Bert"; PLAN zegt bots buiten de spelerstotalen (instelbaar). Klopt met `PlayerTable`, maar overweeg bots daar weg te laten of apart te zetten.
9. **mag** – Een POST met een fout geheim krijgt ook 200 (by design in ingest, niets opgeslagen). Prima, maar laat de statusbalk of het Log "POST met onbekend pad ontvangen" tonen; dat helpt bij een typfout in de log-URL.
10. **mag** – Windows niet gezien (zoals de bouwagent al meldt): kaders/kleuren in conhost, F-toetsen, Shift+Tab, plakken, [H]/[F]. `·`/`–` staan in Consolas en Lucida Console. Test thuis met `fakercon` (zie hieronder).

### Mijlpaal A e2e
Nieuw ontwikkelhulpmiddel `cs2-tui/src/cmd/fakercon` (nep-CS2-RCON op vaste poort; gedrag als `rcontest`: leeg type-0-pakket vóór het auth-antwoord, id -1 bij fout wachtwoord; elk commando naar stdout als `CMD ...`; `-status bestand` wordt per `status` opnieuw gelezen; `-drop changelevel` sluit de verbinding zoals bij het laden van een map; `-host 0.0.0.0` voor een andere pc). Thuis: `go run ./cmd/fakercon -port 27015 -password <uit lielo-cs2.ini>`.

Alles in een tijdelijke map (`$S` = scratch), binary `dist/lielolan-cs2-linux` van commit `1f345dc`:
```
printf 'Server=127.0.0.1\r\nPort=27515\r\nPassword=geheim99\r\nTeam1=Oude Rotten\r\nTeam2=Jonge Honden\r\nListenPort=27580\r\nListenHost=127.0.0.1\r\nSecret=e2etest\r\n' > $S/lielo-cs2.ini
fakercon -port 27515 -password geheim99 > fakercon.out &
lielolan-cs2-linux --headless --interval 1s --config $S/lielo-cs2.ini > run1.out &
# match1.http.txt gesplitst op '--- POST ---' in body0..2 (22, 79, 121 regels), twee rondes:
for r in 1 2; do for i in 0 1 2; do curl -X POST --data-binary @body$i.txt http://127.0.0.1:27580/log/e2etest; done; done   # 6x 200
curl -X POST --data-binary @body0.txt http://127.0.0.1:27580/log/fout                                                       # 200, niets opgeslagen
wc -l lielolan-data/events.jsonl                       # 222
kill -INT <tool>; lielolan-cs2-linux --headless --config ... --import $S/logs   # logs/ = kopie van match1.log
#   "Logbestanden ingelezen uit .../logs: 0 nieuwe regel(s)."; events.jsonl 222; daarna de 3 bodies nog eens gepost: 222
lielolan-cs2-linux --print-stats --config ... --import $S/logs              # 222, zelfde scorebord + weekendtabel
```
Resultaat (scorebord na de POSTs, identiek na herstart en `--print-stats`):
```
de_inferno  19-12 20:02  (laatste wedstrijd, afgelopen)
Team A  3 - 1  Team B
Rondes: 1:A 2:B | 3:A 4:A
Martijn  5 1 1  112,3  60%  449  |  Henk   2 2 1  71,0 100% 284
Klaas    2 4 0   50,0 100%  200  |  Piet   0 3 0  24,3 100%  97  |  BOT Bert 0 3 1 22,3 - 89
```
= de gouden totalen uit `logline/testdata/README.md` (Piet K 0 = 1 vijandkill − 1 teamkill; weekend: MVP Martijn/Henk/Klaas 1, TK Piet 1, gewonnen wedstrijden Martijn/Henk 1).
- `events.jsonl`: **222** na 2× posten; **222** na herstart + `--import match1.log`; **222** na nog een keer posten. Ontdubbeling HTTP ↔ bestand werkt over een herstart heen.
- nep-RCON ontving bij elke start: `log on; sv_logfile 1; mp_logdetail 3; logaddress_delall_http; logaddress_add_http "http://127.0.0.1:27580/log/e2etest"`.
- Echte TUI in een pseudo-terminal (`script -qfec "stty cols 120 rows 40; lielolan-cs2-linux --config ..."`, toetsen Tab, F3, F1, W, Q via stdin): start, rendert Bediening (alle menuregels, statusregel "Server 127.0.0.1:27515 teams: Oude Rotten / Jonge Honden rol: stats", laatste meldingen), F-toetsen werken, W stuurde `mp_warmup_pausetimer 0; mp_warmup_end` naar de nep-RCON ("Warmup stoppen: klaar."), Q sluit netjes af ("LieLoLan CS2 gestopt ..."). Geen panic, exitcode 0.
- Foutgevallen (zie boven): server onbereikbaar, poort bezet, kapotte en ontbrekende ini – geen crash, duidelijke meldingen.

## Herstel  (18-12-2026, herstel-agent stap 6)
Moet-punten 1–3 en mag-punten 4 (loopback), 6 (Enter bij startfout) en de tabbalk opgelost; overige mag-punten blijven liggen. Alleen `internal/ui` en `cmd/lielolan-cs2` gewijzigd, geen API elders.
1. **Logsetup na wijziging** – `App.UpdateConfig` stuurt de logsetup opnieuw (goroutine, blokkeert de UI niet) als de log-URL verandert (luisterpoort, geheim, adres in log-URL, server via automatisch adres) of als Server, Poort, Wachtwoord of Rol (naar stats) wijzigt. De listener herstart bij een andere rol, luisterpoort, geheim of bindadres. Teamnaam/demo sturen niets. Met `NoLogSetup` (alleen `--print-stats`/tests) niet.
2. **Lockbestand** – `lielolan-data\lielolan-cs2.lock` (`lock.go`, `lock_unix.go` met `flock`, `lock_windows.go` met `LockFileEx` op een bytebereik ver voorbij het einde, zodat de PID leesbaar blijft). Het OS geeft het lock vrij bij het einde van het proces, ook na een crash: een achtergebleven bestand blokkeert dus nooit, alleen een levend proces. Tweede instantie (ook `--headless`/`--print-stats`): "Fout: de tool draait al met datamap …, PID n. Sluit eerst dat venster (of gebruik --data …)". Windows-variant alleen gecompileerd (`GOOS=windows go vet`), niet gedraaid: test thuis met twee keer dubbelklikken.
3. **Teamnamen: één bron = `lielo-cs2.ini` Team1/Team2** (compatibel met de .bat). Team1 = team A (begint CT, zoals de wedstrijdregels), Team2 = team B. `App.dirLocked` legt die namen over spelers.ini heen voor Live, Statistieken, Spelers, export en `--print-stats`; de statusregel toont "teams: A … / B …". In Spelers zetten 1/2 nu Team1/Team2 in de ini (`App.SetTeamName`); spelers.ini krijgt bij elk opslaan een kopie van de namen (alleen informatief). Afwijkende namen in een oude spelers.ini worden genegeerd (melding in het Log).
4. **Tabbalk** – `tabBar()` kiest de breedste vorm die past: volledig (~104), korte labels voor de niet-actieve tabs (Bedien/Live/Stats/Spelers/Instel/Log/Stem) met titel (≤ 84), zonder titel (≤ 77, past in 80), anders alleen F-nummers + de actieve naam. **Startfout**: in TUI-modus wacht de exe op Enter ("Druk op Enter om af te sluiten.") als stdin een console is. **Loopback**: is de host van de log-URL loopback (127.0.0.1), dan bindt de listener op `127.0.0.1:<poort>` (geen firewallvraag), anders op alle netwerkkaarten; de log zegt welke.
- Tests: `internal/ui/herstel6_test.go` (lock + verouderd lockbestand, logsetup na geheimwijziging en niet na teamnaam, bindadres, teamnamen in scorebord/statusregel/statistieken/spelers.ini, tabbalk op 80/60 kolommen). `./build.sh all` en `go test -race ./...` groen. Handmatig: tweede `--headless` op dezelfde datamap stopt met de melding; listener meldt "127.0.0.1:27581 (alleen deze pc)".
