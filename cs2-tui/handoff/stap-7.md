# Stap 7 – map-vote + handmatige uitslag + demo  (18-12-2026, bouwagent stap 7)

## Gebouwd
- `internal/vote` (nieuw; `doc.go` vervangen door pakketcommentaar in `option.go`):
  - `option.go`: `Kind` (`KindMap` = soort a, `KindPackage` = soort b), `Option{Label, ModeKey, Map, FunKey, Players, Current}` met `Resolve() (presets.Mode, presets.RuleParams, error)` (valideert ook fun-sleutel en Retakes 4–8; controle stap 4 mag 6), `Validate`, `Describe`, `Extra`. `MapOptions(mode, current, includeCurrent, n, base)` (huidige map eerst, dan de lijst met aanraders voorop). Pakketten: `DefaultPackages()`, `ParsePackage/ParsePackages/FormatPackages`, `LoadPackages(path)` (ontbreekt → standaardlijst schrijven), `SavePackages`. Bestand `lielolan-data\stempakketten.txt`, regels `naam | modus (1-7) | map | extra` (extra = fun-ronde 1–6 of spelers 4–8), CRLF, `#`-commentaar.
  - `session.go` (puur, geen klok/sleeps): `NewSession(kind, opts, Settings{Duration 30 s, ResultDelay 5 s}, now, rnd)`, `Chat(logline.Chat, logTijd) bool`, `AddManual(i, delta)`, `Step(now) Step{Say, Execute}` (tussenstand halverwege, uitslag op de deadline, `Execute` na 5 s), `Decide(i, now)` (host kiest direct), `Cancel()`, `Finish(err)`, `Tally()`, `Winner()`, `OpenLines()`. Fasen `PhaseRunning/Announced/Executing/Done/Failed/Cancelled`. `ParseVote("!2")`, `SayText(s)` (ASCII, `"`→`'`, `;`→`,`, diakrieten vereenvoudigd, max. 120 tekens).
  - `runner.go`: `NewRunner(Deps{Clock, Say, Switch, Rand, Logf})`, `Start(kind, opts, set, startSeq, logStart)` (`ErrActive`), `Feed([]store.Record)`, `Tick()`, `Cancel()`, `Decide(i)`, `AddManual(i, d)`, `Snapshot()`. `Watch(ctx, store, fromSeq, fn)`: roept fn aan met elke nieuwe batch store-records.
- `internal/store` (kleine API-aanvulling): `(*Store).Since(seq) []Record` (records na Seq, aankomstvolgorde) en `LastSeq()`. Nodig voor een goedkope live-watcher (anders elke POST een volledige kopie + sortering).
- `internal/ui`:
  - `live.go`: `App.initLive/startLive` (vanuit `NewApp`/`Start`): RCON-wachtrij (één goroutine, volgorde gegarandeerd; `drainQueue` als barrière zodat de uitslag in de chat staat vóór de wissel), store-watcher (alleen `Source == http`, vanaf de stand bij de start: geen reactie op oude of geïmporteerde regels), vote-ticker (250 ms). `App.Vote *vote.Runner`, `StartVote`, `Packages/SetPackages`, `Current()/SetCurrent()` (huidige modus/map: uit de eigen wissels + `Loading map`/`Match_Start` uit de logstroom), `StreamOK()` (logregel < 2 min geleden), `AddManualResult`, `CancelManualResult`, `ParseManualInput`, `DemoName`, demo-afhandeling. `Options.Clock` (tests).
  - `votescreen.go`: scherm **F7 Stemming**. `model.go`: tab `TabVote` (achteraan, zodat F1–F6 gelijk blijven), Bediening onthoudt na een geslaagde wissel modus+map (`track`), Statistieken **M**/**X**, Demo-uitleg in Instellingen. `views.go`: render/help.
- `cmd/lielolan-cs2`: geen wijziging nodig.

## Gebruiksaanwijzing Stemming (F7)
Werkt het best met de live logstroom (statusbalk "Logstroom: ... s geleden"). Zonder stroom staat bovenaan een rode melding; je kunt dan toch starten en stemmen met de hand tellen, of direct kiezen.
- **Voorbereiden** – **K** wisselt de soort:
  - **a: nieuwe map (huidige modus)** – lijst van de maps van de modus, aanraders gemarkeerd, de huidige map (uit de log of de laatste wissel) staat als "(huidige)". Standaard aangevinkt: de huidige + aanraders, samen 4. **M** = andere modus (bij fun-ronde: welke ronde, bij Retakes: aantal spelers). **H** = terug naar de huidige modus en map. Weet de tool de modus niet (tool net gestart, wissel via de .bat), dan staat er "(aangenomen; kies met M)" en geldt Competitive 24.
  - **b: modus + map (pakketten)** – lijst uit `lielolan-data\stempakketten.txt` (de eerste 4 aangevinkt). **N** = nieuw pakket (`naam | modus | map | extra`, bijv. `Messen op Office | 5 | cs_office | 1`), **R** = bewerken, **X** = verwijderen (bevestigen). Direct opgeslagen; het bestand mag ook in Kladblok bewerkt worden (geldt na herstart van de tool).
  - **op/neer + spatie** = optie aan/uit (2 tot 5 opties). **D** = duur (10–300 s, standaard 30). **G** of **Enter** = starten.
- **Tijdens de stemming** – de chat krijgt "MAPSTEMMING Typ !1 t/m !N ..." en per optie een regel; halverwege de tussenstand; op het eind de uitslag en na 5 s de wissel (stap 1 → wachten → regels → logsetup, met demo-instelling). Op het scherm: aftellen, stemmen per optie, wie wat stemde. **op/neer** + **+**/**-** = handmatige stem erbij/eraf (bijv. iemand zonder chat, of zonder logstroom). **Enter** = deze optie direct kiezen (bevestigen; wissel na 5 s). **X** = afbreken (tot de wissel begint).
- Regels: alleen `!<nr>` (ook `! 2`) in say of say_team, per Steam-ID telt de laatste stem, bots en console tellen niet, alleen regels die ná de start binnenkomen (en met een logtijd ≥ de laatste logregel bij de start). Gelijkspel (of geen stemmen): de huidige map/pakket blijft als die meedoet, anders loting. Wint de huidige map, dan **geen** wissel ("Die blijft, geen wissel.").
- **Handmatige uitslag** (F3 Statistieken): **M** → `map scoreA scoreB [uu:mm]`, bijv. `de_dust2 13 9` of `de_dust2 13-9 21:30` (tijd later dan nu = gisteren). Opgeslagen als `LIELO_MANUAL result map="de_dust2" a=13 b=9` met die tijd. **X** op een handmatige wedstrijd (soort wedstrijd) = intrekken (`LIELO_MANUAL cancel`).
- **Demo** (F5 Instellingen, "Demo opnemen", test thuis): aan → bij de volgende wissel `tv_enable 1; tv_delay 0` in stap 1; bij `Match_Start` (live) `tv_record lielolan_<map>_<jjjjmmdd-uummss>` (logtijd; bij een nieuwe Match_Start eerst `tv_stoprecord`); bij `Game Over` `tv_stoprecord`. Uit → `tv_enable 0` in stap 1 van elke volgende wissel. Staat demo bij de start al aan, dan geldt het meteen.

## Testen
- `cd cs2-tui && ./build.sh all` slaagt (vet, alle tests, `dist/lielolan-cs2.exe` ~10 MB). `go test -race -count=5` op de nieuwe tests groen.
- `internal/vote/vote_test.go` (6 tests): `ParseVote`; telling (bot telt niet, stem vóór LogStart telt niet, laatste stem telt, `!4` bij 3 opties telt niet, tussenstand één keer, stem na de uitslag telt niet, wissel pas na 5 s); gelijkspel (huidige blijft zonder wissel, anders loting onder de gelijken, handmatige stemmen tellen mee); opties/pakketten (MapOptions, rondreis bestandsformaat, foute regels, SayText); **end-to-end**: chatregels via de echte `ingest.HTTPHandler` (httptest) → store → `Watch` → Runner met nepklok → `control.Mode` tegen `rcontest`: say-regels zonder aanhalingstekens, tussenstand, uitslag vóór `changelevel ar_baggage`, logsetup; stemmen van vóór de start tellen niet; afbreken en direct kiezen.
- `internal/ui/vote_ui_test.go` (4 tests, App met listener op 127.0.0.1:0, nepklok): soort a via het scherm (huidige map uit `Loading map` via HTTP, F7, G, chat via HTTP, +/-, uitslag, stap 1/2 voor de_dust2, `Current()` bijgewerkt, geen `tv_` bij demo uit); soort b (pakket toevoegen + bestand, max. 5, afbreken, direct kiezen → Arms Race); demo (stap 1 met `tv_enable 1; tv_delay 0`; fixture via HTTP → precies `tv_record …_20261219-200200`, `tv_stoprecord`, `tv_record …_20261219-200701`; uitzetten → `tv_enable 0`); handmatige uitslag + intrekken + foute invoer.
- `ui_test.go`: `TestTabSwitch` aangepast (er is nu een 7e tab achteraan).

## Beslissingen en afwijkingen van PLAN.md
- 2–5 opties toegestaan (PLAN: 3–5), zodat ook een keuze tussen twee kan.
- Wint de huidige map (soort a, of het pakket dat nu draait), dan wordt er niet opnieuw geladen.
- Zonder logstroom: starten mag gewoon (met melding); de host telt met +/- of kiest direct.
- Huidige modus: de TUI kan de modus niet van de server lezen; hij onthoudt de laatste eigen wissel (Bediening of stemming). Workshop-wissels en de .bat worden niet gezien.
- Demo uit stuurt `tv_enable 0` bij **elke** volgende wissel (onschuldig; de stage-1-extra blijft staan). Alleen als demo uit staat bij de start wordt er niets extra's gestuurd. `Custom` met `lielo_wait` neemt de demo-extra niet mee (zoals in stap 4 vastgesteld).
- `tv_stoprecord` bij Game Over ook als de tool zelf geen opname startte (demo aan; bijv. na een herstart van de tool).
- De RCON-wachtrij (say en tv_-commando's) loopt los van de bediening; een wissel van de stemming wacht tot de wachtrij leeg is (max. 30 s).

## Niet geverifieerd / aannames (test thuis)
- `say` via RCON zonder aanhalingstekens, lengte < 120 tekens, en of de server-say zelf in de log komt (de tool negeert Console/SteamID 0).
- Demo: of `tv_enable 1` in stap 1 (vóór `changelevel`) genoeg is voor `tv_record` bij Match_Start, waar het `.dem`-bestand komt (waarschijnlijk `game\csgo\`), en of `tv_delay 0` nodig/toegestaan is.
- Diakrieten in de CS2-chat: niet getest; de tool stuurt alleen ASCII.
- Niets op Windows gedraaid (zie stap 6). De tabbalk is met 7 tabs ~102 tekens breed (conhost standaard 120).

## Open punten en aanwijzingen voor de volgende stap
- Stap 8: in `LEESMIJ.txt` de Stemming-uitleg en het pakketbestand opnemen; teamnamen/labels zonder diakrieten adviseren.
- Eventueel: de duur en de standaardselectie onthouden in de ini (nu alleen in het geheugen; standaard 30 s).
- Een handmatige uitslag krijgt de tijd van invoer (of de opgegeven uu:mm); voor een andere dag moet de tijd vóór 06:00 / de dag kloppen.
