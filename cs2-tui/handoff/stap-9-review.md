# Stap 9 – onafhankelijke review  (18-12-2026, review-agent)

Getoetst op commit `d58060d` (werkboom schoon). Gelezen: `prompts/2-tui-statistieken.md`, `prompts/3-tui-bouwen.md`, `CLAUDE.md`, `PLAN.md`, `docs/ONDERZOEK.md`, `LEESMIJ.txt`, `handoff/stap-*.md`, en gericht de code (`stats/build.go`, `control/control.go`, `ui/live.go`, `ui/model.go`, `server/*`, `config/config.go`, `ingest/ingest.go`, `presets_gen.go`). Er is geen code gewijzigd.

## Samenvatting
- `./build.sh all` slaagt: vet en alle tests groen, `lielolan-cs2.exe` 10,1 MB, zip 4,1 MB, versie `20261218-d58060d`.
- **Rooktests met de linux-binary:**
  - `--import testdata --print-stats` geeft de gouden totalen: 3–1, Martijn 5/1/1, ADR 112,3.
  - Twee keer importeren: 222 regels, ook de tweede keer.
  - `--headless`: de 3 HTTP-bodies twee keer gepost, plus één keer op een fout pad. Steeds 200, en er staan 222 regels in de store.
  - Daarna hetzelfde logbestand geïmporteerd: nog steeds 222 regels. Ontdubbeling live + bestand werkt dus, in elk geval op de zelfgemaakte fixtures.
  - Lockbestand: een tweede instantie wordt geweigerd.
  - Tegen `fakercon`: de logsetup wordt correct verstuurd.
  - Teamnamen uit de ini verschijnen in het scorebord.
- **Oordeel:**
  - De tool dekt de wensen grotendeels en is netjes opgebouwd. Afwijkingen van PLAN.md zijn per stap gedocumenteerd, op een paar na (zie onder).
  - De grootste onzekerheid is niet de code, maar het gedrag van de echte CS2-server. Daarvan is niets geverifieerd: de HTTP-logstroom, tijdstempels die in bestand en stroom gelijk zijn, `Match_Start` na de warmup en na een herstart. Al die punten falen **stil**: je ziet geen foutmelding, alleen lege of dubbele statistieken.
  - Er zijn twee nieuwe, echte problemen gevonden:
    1. Deathmatch en Arms Race leveren **geen** statistieken op. Bij FFA-deathmatch zouden kills bovendien als teamkill gaan tellen.
    2. De standaardrol `stats` laat elke vriend die de tool start de logstroom van de host "stelen".
- De .bat is nog een volwaardige terugvaloptie. De LEESMIJ is goed bruikbaar, maar mist een paar cruciale aanwijzingen.

## Wensen uit de prompt: gedekt / deels / niet
| wens | oordeel | toelichting |
|---|---|---|
| Alles wat de .bat kan (H, F, I, V, 1–8, O, W, P/U, R, S, B, A, C, `lielo_wait`) | gedekt | Presets worden gegenereerd uit de .bat; een sync-test bewaakt ze. |
| Stats per ronde, wedstrijd (incl. halftime), serie, dag (06:00–06:00), weekend; per speler en per team | gedekt, deels voor modi | Werkt voor rondegebaseerde modi (comp, wingman, retakes, fun, casual). **DM en Arms Race: niets** (zie R2). Een **serielabel** handmatig zetten kan wel in `stats` (`LIELO_MANUAL series`), maar zit niet in de UI. Series worden automatisch bepaald (per dag en per bezetting); niet gedocumenteerd als afwijking. |
| K/D/A, ADR, HS%, gewonnen rondes | gedekt | Plus schade, MVP, utility, flits en TK. ADR wordt begrensd op de resterende HP. |
| Terminologie | gedekt | Ronde, wedstrijd, serie, dag en weekend, consequent in de UI, de CSV en de LEESMIJ. |
| Teams vast (één per ruimte) | gedekt | Team1/Team2 uit `lielo-cs2.ini`, spelers.ini koppelt een Steam-ID aan team A/B; anders telt de meerderheid. |
| Map-vote soort a en b, winnaar uitvoeren incl. regels | gedekt | Via de chat, met timer, tussenstand, laatste stem telt, gelijkspel geregeld en handmatig +/-. Afwijking: 2–5 opties in plaats van 3–5 (gedocumenteerd). |
| Logs live + achteraf/terugval, ontdubbeling idempotent | gedekt (in tests) | Sleutel `sha1(server, ts, tekst, n)`; een onvolledige laatste regel van een groeiend bestand wordt overgeslagen. **Niet geverifieerd** dat CS2 in bestand en HTTP dezelfde seconde schrijft (R1). |
| Handmatige uitslag als laatste terugval | gedekt | Corrigeerbaar met een token per invoer (stap 8). |
| Demo standaard uit | gedekt | `Demo=uit` is de standaard. Uit bij de start = er wordt niets extra's gestuurd. |
| Steam-ID in plaats van naam | gedekt | `[U:1:N]`; bots krijgen `BOT:<naam>`. |
| Bewaard op schijf + export (CSV/samenvatting) | gedekt | `events.jsonl` met fsync. E maakt de CSV's en `samenvatting.txt`, C kopieert naar het klembord (`clip.exe`). |
| Eén bestand, weinig installeren | gedekt | Eén exe plus LEESMIJ in een zip. **Nog niet in het handboek** (stap 10 open): zonder stap 10 hebben de vrienden morgen geen downloadlink. |
| Bots buiten de spelerstotalen (instelbaar, PLAN) | deels | Bots staan in de spelerstabellen ("B BOT Bert") en zijn niet instelbaar. Was al gemeld (stap 6, mag 8) en ligt nog open. |
| PLAN: de tool toont de actieve luisteraar (`logaddress_list_http`) | niet | Komt nergens in de code voor en is niet als afwijking gedocumenteerd. Hangt samen met R3. |

## Risico's voor morgen (gerangschikt)

**R1 – blokkerend tot de thuistest het tegendeel bewijst: dubbel tellen als de sleutels van bestand en HTTP niet gelijk zijn.**
- De tool leest bij **elke start** op de host automatisch alle logbestanden in (`ImportServerLogs`).
- De ontdubbeling rekent erop dat CS2 in het bestand dezelfde seconde schrijft als in de HTTP-stroom: afkappen, niet afronden, en dezelfde klokwaarde. Ook moet de tekst exact gelijk zijn.
- De fixtures zijn zelf samengesteld, dus dit is nooit tegen echte CS2-uitvoer getest.
- Klopt het niet, dan verdubbelen alle kills na elke herstart van de tool, zonder enige melding.
- *Herstel:*
  1. Thuistest punt 4 is verplicht.
  2. Veiligheidsnet in `ingest.ImportDir`: tel per bestand hoeveel regels al bekend waren. Liggen er nieuwe regels binnen een tijdvak waarin al HTTP-regels zijn opgeslagen, toon dan een duidelijke waarschuwing en sla het bestand over. Een alternatief: de automatische import bij de start alleen doen als de store nog geen HTTP-regels heeft.
  3. Als nood-workaround zonder code: op de host na een herstart géén I drukken, en de start-import uitzetten (vereist een vlag; die bestaat nu niet).

**R2 – moet: Deathmatch en Arms Race geven geen statistieken; FFA-kills tellen als teamkill.**
- Rondes tellen alleen na `TeamWin` (`SFUI_Notice_*`). DM heeft één ronde die nooit zo eindigt.
- Gereproduceerd met een zelfgemaakte DM-log: `Match_Start`, `Round_Start`, 3 kills, `Game Over`. Resultaat: een lege tabel en een lege weekendtabel.
- Daarnaast zet de DM-preset `mp_teammates_are_enemies 1`. Een kill op iemand van dezelfde kant wordt in `build.go` dan `TeamKills++` en `Kills--`.
- Niet gedocumenteerd.
- *Herstel:*
  - Minimaal: in de LEESMIJ en op F3 vermelden dat DM, Arms Race en Workshop-aim geen statistieken krijgen.
  - Beter: een open ronde bij `Game Over` of `Loading map` afsluiten en meetellen, en in DM (onthouden via `game_mode 2` of FFA) kills tussen dezelfde kant als gewone kills tellen.

**R3 – moet: de standaardrol `stats` steelt de logstroom.**
- Een nieuwe ini krijgt altijd `Role=stats`.
- Start een vriend de tool met Server = IP van de host, dan stuurt zijn tool `logaddress_delall_http` plus zijn eigen LAN-URL.
- Gevolg: de host krijgt niets meer binnen, en ziet alleen "laatste regel … s geleden" oplopen.
- De LEESMIJ waarschuwt wel, maar de standaard is onveilig.
- *Herstel (klein):*
  - Een nieuwe ini krijgt `Role=bediening`, tenzij Server lokaal is (127.0.0.1 of een eigen adres) of [H] op deze pc wordt gebruikt. [H] zet de rol dan op stats.
  - Daarnaast: kleur de logstroom in de statusbalk rood als de laatste regel ouder is dan 60 s terwijl RCON ok is.
  - En stuur bij een stille stroom en RCON ok eenmalig `logaddress_list_http` en toon het antwoord in het Log.
- *Operationeel alternatief:* alleen de host draait de tool; de anderen gebruiken de .bat.

**R4 – moet (test): de volgende wedstrijd na `Game Over` of na de warmup wordt niet herkend.**
- Na `Loading map`, `Game_Commencing` of `Game Over` staat de afleiding op `phaseWarmup`. `Round_Start` wordt dan genegeerd totdat er een `World triggered "Match_Start"` komt.
- Comp start met `mp_warmup_pausetimer 1; mp_warmup_start`. Zonder **W** telt er dus niets, en de LEESMIJ zegt dat nergens.
- Met `mp_match_end_restart 1` is niet geverifieerd of CS2 na `Game Over` weer `Match_Start` logt.
- Komt die niet, dan valt elke tweede wedstrijd op dezelfde map stil weg.
- *Herstel:*
  - LEESMIJ: "Comp: druk W (warmup stoppen); pas daarna tellen de rondes."
  - Thuistest punt 3 en 5.
  - Valt het tegen: zet in `stats/build.go` na `Game Over` de fase op `phaseUnknown` in plaats van `phaseWarmup`, zodat een eerste `Round_Start` impliciet een wedstrijd start. Of gebruik `MatchStatus … RoundsPlayed: 0` als startsignaal.

**R5 – moet (test): de logstroom stopt na een mapwissel buiten de tool.**
- De tool stuurt de logsetup alleen na zijn eigen wissel, bij de start en met L.
- Het is niet geverifieerd dat `logaddress_add_http` en `log on` blijven werken na een `changelevel` door de .bat, de in-game stemming of de console.
- Er is geen automatisch herstel.
- *Herstel:*
  - Bij `Loading map` via HTTP is herstel niet nodig, want de stroom loopt dan nog.
  - Maar als de stroom stil is, langer dan 90 s terwijl RCON ok is en de rol stats is, dan automatisch één keer `SendLogSetup`. Dit kan in de bestaande tick, met rate-limit.
  - Tot die tijd geldt: na elke wissel buiten de tool **L** drukken (in de LEESMIJ zetten).

**R6 – moet: het handboek en de distributie (stap 10) zijn nog niet gedaan.**
- Het artifact bevat de nieuwe .bat (met `+log on`) en de zip nog niet.
- *Herstel:* stap 10 vandaag afronden, of de zip via een USB-stick of de groepsapp verspreiden.

**R7 – mag: Windows-gedrag is nooit gezien.**
- Het gaat om conhost en Windows Terminal (kaders, F-toetsen, Shift+Tab, plakken), [H] via `CreateProcess` met `CREATE_NEW_CONSOLE`, [F] via een elevated PowerShell, het lock via `LockFileEx`, `clip.exe` en SmartScreen/Defender.
- UTF-8-uitvoer is waarschijnlijk in orde: Go schrijft naar een console via `WriteConsoleW`.
- *Herstel:* thuistest punt 1, 2 en 11. Valt de tool weg, dan is de .bat de terugval.

**R8 – mag: `say` zonder aanhalingstekens.**
- Een `:` of `'` kan in CS2 vreemd worden weergegeven of gesplitst (stap 7, mag 2, nog open).
- *Herstel:* `say "<tekst>"` sturen. `"` wordt al uit de tekst gestript.

**R9 – mag: CPU op de host.**
- Bij elke wijziging bouwt de tool de statistieken opnieuw op, met een tick van 500 ms.
- Bij ~100k regels (zondag) kost dat 0,13–0,2 s per keer met een warme cache, dus ~¼–⅓ van een kern op de pc die ook server en client draait.
- *Herstel:* opnieuw bouwen hooguit elke 2–3 s, of alleen op de tabs Live, Stats en Stemming.

**R10 – mag: de tool sluiten terwijl CS2 blijft posten.**
- Het is onbekend of CS2 mislukte POST's buffert of opnieuw probeert (geheugen of hapering).
- *Herstel:* thuistest punt 9. Eventueel bij Q `logaddress_delall_http` sturen; de logbestanden blijven dan de terugval.

**R11 – mag: geen UI voor het serielabel, bots niet instelbaar.**
- Zie de tabel hierboven. Na het weekend oppakken of documenteren als afwijking.

## Is de .bat nog een volwaardige terugvaloptie?
Ja.
- De .bat is ASCII met CRLF (372/372). `index.html` bevat de actuele .bat.
- De wijzigingen in stap 8 zijn minimaal:
  - [H] start nu met `+log on +sv_logfile 1 +mp_logdetail 3`;
  - de ini wordt gelezen en geschreven als UTF-8;
  - de firewallregel gebruikt `-ErrorAction SilentlyContinue`.
- Alle menufuncties zijn ongewijzigd. De .bat en de tool delen `lielo-cs2.ini`; onbekende sleutels blijven behouden, en de BOM wordt door beide kanten goed gelezen (niet op Windows gedraaid).
- Belangrijk voordeel: start de host de server met de .bat, dan ontstaan er logbestanden. De tool kan ze later inlezen met I, of `--import` op een andere pc.
- Aandachtspunten:
  - `Set-Content -Encoding UTF8` in PS 5.1 is niet getest.
  - Het artifact heeft de nieuwe .bat nog niet (R6).
  - De .bat stuurt geen logsetup. Voor live stats na een .bat-wissel moet in de tool dus **L** (R5).

## Is de LEESMIJ bruikbaar voor een niet-programmeur?
Grotendeels ja. De opbouw is helder (starten, SmartScreen, rollen, toetsen per scherm, stemming, export, "test thuis", thuistest), het bestand is UTF-8 met BOM en CRLF, dus het opent goed in Kladblok. Wat ontbreekt of beter kan:
1. "Comp: druk **W** om de warmup te stoppen; daarvóór telt niets" (R4).
2. "DM, Arms Race en Workshop-aim: geen statistieken" (R2).
3. "Alleen de host gebruikt Rol = stats; zet op elke andere pc éérst Rol = bediening (F5) vóór je Server invult" (R3). Bij voorkeur ook als waarschuwing bovenaan.
4. "Na een mapwissel buiten de tool (.bat, console): druk L" (R5).
5. Thuistest: voeg de dubbeltelcontrole toe (punt 4 hieronder) en "na Game Over telt de volgende wedstrijd ook" (punt 5).
6. Jargon als RCON, logsetup, Steam-ID en ADR staat er zonder uitleg. Een regel per term in "Wat is het" zou helpen; dit is niet blokkerend.

## Thuistest-checklist (in deze volgorde, max. 12)
1. **Starten en weergave.** Exe uitpakken naast de .bat; SmartScreen en Defender doorlopen. Controleer in Windows Terminal én in het klassieke consolevenster: kaders, kleuren, F1–F7, Tab en Shift+Tab, plakken.
2. **[H] server starten** (de_dust2). Na ca. 1 min staat de statusbalk op "RCON: ok". In het Log staan "Logsetup verstuurd" en "luistert op 127.0.0.1 (alleen deze pc)". Verbind met `connect localhost:27015`. Loopt "Logstroom: laatste regel … s geleden" (< 5 s)? **Zo niet, dan zijn er geen live stats; ga terug naar de .bat en lees de logs achteraf in.**
3. **Comp-wedstrijd.** Kies 2 (comp 16), druk **W**, en zet met C `mp_maxrounds 4`. Speel met bots tot `Game Over`. Toont F2 Live de juiste stand, met halftime en kills? Is de wedstrijd in F3 "afgelopen"?
4. **Ontdubbeling op echte CS2-uitvoer (cruciaal, R1).** Noteer het aantal regels in de statusbalk en de K/D van een speler. Druk F6 → I (logbestanden inlezen). Daarna Q en opnieuw starten. De K/D moet gelijk blijven; het aantal regels mag hooguit licht stijgen. Verdubbelt er iets, dan mag de tool op de LAN niet op de host herstart worden met import (meld dit direct).
5. **Volgende wedstrijd (R4).** Wacht na `Game Over` op de herstart en speel 2 rondes (zo nodig W). Verschijnt er een tweede wedstrijd in F3?
6. **Mapwissel (R5).** Wissel via F1 (modus 6 Wingman) en daarna via de .bat. Blijft de logstroom vers? Zo niet: helpt L?
7. **Stemming.** Start F7, soort a (30 s), en typ `!2` in de chat. Zijn de chatregels leesbaar (`:`, `'`)? Telt de stem? Wordt na 5 s gewisseld, met de regels erbij? Doe daarna soort b met één pakket.
8. **Tweede pc.** Zet in de tool eerst Rol = bediening en dan Server = IP van de host. Werken P/U, S en A? Blijft de logstroom op de host lopen? Test ook bewust één keer Rol = stats op de tweede pc om het "stelen" te zien (R3), en zet het daarna terug.
9. **Tool sluiten tijdens het spel** (2 min). Hapert het spel niet? Na het opnieuw starten loopt de stroom weer, het gat is aangevuld uit de logbestanden en er is niets dubbel (vergelijk met punt 4).
10. **DM en Arms Race (R2).** Kies 4 en daarna 3, en speel 1 min. Bevestig dat er geen stats komen, zodat de groep weet wat te verwachten.
11. **Export en klembord.** F3: E (kijk in `lielolan-data\export`, open een CSV in Excel), en C, plakken in Kladblok en WhatsApp Web. Zijn é en de emoji heel?
12. **.bat-terugval.** Sluit de tool en start de server met de .bat [H]. Komt er een `.log` in `game\csgo\logs`? Werken de menu's van de .bat met de ini die de tool schreef (teamnamen)? Start daarna de tool: leest hij die logs in? Optioneel: demo aan (F5), één wedstrijd spelen, en controleren of er een `lielolan_*.dem` in `game\csgo\` staat.

## Herstel
(18-12-2026, herstel-agent. `./build.sh all` groen incl. zip; `go test -race ./...` groen.)

- **R1a – kruisbron-vangnet** (`store/store.go`): in `Append` wordt een nieuwe bestands- of HTTP-regel overgeslagen als de andere bron al een regel heeft met dezelfde genormaliseerde tekst (`NormText`: witruimte/CR aan het eind weg) binnen ±2 s (`CrossWindow`) die nog niet gekoppeld is. Koppeling één-op-één, dichtstbijzijnde eerst; exacte sleuteltweelingen claimen hun partner vóór de vage stap, zodat twee echte identieke regels er twee blijven. Overgeslagen sleutels worden per sessie onthouden (I twee keer = niets nieuws); na een herstart wordt de koppeling opnieuw afgeleid. Teller `CrossSkipped`, melding "Vangnet: …" in het Log na I/start-import. Tests `ingest/cross_test.go`: ts +1/−1/+2 s, beide volgordes, spaties + CRLF, herstart, groeiend bestand gemengd met posts, identieke regels (2/3 blijven 2/3). Alle bestaande ontdubbelingstests groen.
  *Restrisico:* twee échte identieke regels binnen 2 s waarvan de ene alleen in het bestand en de andere alleen in de stroom staat, worden in die sessie samengevoegd (kills hebben coördinaten, dus in de praktijk alleen bij `Round_Start`-achtige regels; die tellen niet dubbel mee).
- **R1b – diagnose** (`stats/build.go`): per wedstrijd `DupSuspect` als ≥ 2 kill-teksten uit beide bronnen komen, of als in een ronde met kills uit beide bronnen een slachtoffer twee keer sterft. Eenmalige melding per wedstrijd in het Log en "LET OP: mogelijke verdubbeling" in de statusbalk; uitgelegd in de LEESMIJ.
- **R1c – start-import:** gekozen voor *standaard wel inlezen, met het vangnet* (vult gaten na een herstart; het vangnet + de diagnose dekken het risico). Nieuwe ini-sleutel `StartImport` (aan/uit, F5 "Logbestanden bij start") als nood-workaround zonder code; I blijft werken.
- **R2 – DM/AR:** wedstrijden zonder één beëindigde ronde worden bij Game Over "afgebroken" (geen 0-0-wedstrijd in de totalen). Modus wordt uit `rcon from …` (`game_type`/`game_mode`), `server_cvar`, `Game Over: deathmatch|gungameprogressive` en `ar_*`-maps afgeleid (`Model.NoStatsMode`); F2 en F3 tonen dan een rode melding, en altijd een korte uitleg (DM/AR/Workshop-aim geen stats; comp pas na W). `mp_teammates_are_enemies` (uit rcon-regel of server_cvar) maakt kills/schade/assists op dezelfde kant gewone vijandkills. Is de instelling niet in de log te zien, dan blijft het teamkill (−1): de fun-presets zetten hem niet aan en DM telt toch niet, dus dat is de minst schadelijke keuze.
- **R3 – rol:** zonder `Role`/`stats` in de ini wordt de rol `stats` alleen als Server lokaal is (127.0.0.1/localhost/eigen IP, `config.IsLocalServer`), anders `bediening`. Bestaande `Role=` blijft ongemoeid. In F5 zet het wijzigen van Server van lokaal naar een andere pc de rol op bediening (met melding); F5 toont een vaste regel, rood als stats + externe server. (`TestRoundTripBatIni` verwacht nu `Role=bediening` voor de .bat-ini met een extern IP.)
- **R4:** test `TestNextMatchAfterGameOver` (fixture tot Game Over + nieuwe wedstrijd zonder Loading map, met én zonder Match_Start). Zonder Match_Start werd de tweede wedstrijd niet geteld; hersteld: na Game Over is de fase `phaseUnknown`, dus de eerste `Round_Start` start impliciet een wedstrijd. Een impliciete wedstrijd zonder beëindigde ronde (warmup) wordt bij een echte Match_Start weggegooid (`TestWarmupAfterGameOverLeavesNoTrace`).
- **R5 – logstroom-wachter** (`ui/streamwatch.go`): elke 15 s; rol stats, RCON verbonden, geen actie bezig, > 90 s geen HTTP-post (of sinds de start) → `status`; bij spelers (of onbekend formaat) logsetup opnieuw, max. 1× per 2 min, eigen goroutine, melding in het Log. Tests met rcontest (`SetStatus` toegevoegd) en een nepklok via `checkStream(now)`, plus een goroutine-test met korte intervallen.
- **LEESMIJ:** blok "Vier regels voor de LAN" bovenaan (rol, W bij comp, geen stats bij DM/AR, L na een wissel buiten de tool / automatisch herstel), standaardrol, "Logbestanden bij start", uitleg "mogelijke verdubbeling", thuistest vervangen door de 12-puntenlijst hierboven (kort). BOM en CRLF behouden.
- Niet gedaan (buiten opdracht): R6–R11.

## Controle herstel
(18-12-2026, controle-agent, op commit `49baa25`. Er is geen code gewijzigd.)

**Uitkomst: niets blokkerend.** `./build.sh all` is groen (vet, tests, exe 10,2 MB, zip, versie `20261218-49baa25`). `go test -race -count=1 ./...` is ook groen.

### Kruisbron-vangnet (`store.Append`)
- **Idempotent na een herstart: ja.** `claimed` en `skipKeys` worden niet opgeslagen; na een herstart begint de koppeling leeg. Toch kan een herimport niet dubbel tellen:
  - Een regel die eerder als tweeling is overgeslagen, staat niet in `events.jsonl`.
  - Bij de herimport vindt zo'n regel dezelfde, nu weer vrije partner van de andere bron.
  - Exacte sleuteltweelingen binnen dezelfde batch claimen hun partner eerst (pass 1).
  - Een bestand wordt per bestand in één `Append` ingelezen.
  - De HTTP-stroom speelt na een herstart niets opnieuw af. Doet CS2 dat via een retry toch, dan is het een exacte dubbel of vindt de regel de opgeslagen bestandsregel als vrije partner.
- **Eigen controle met een kopie van de module in de scratchpad:**
  - Opzet: 100k HTTP-regels met ms-tijd, in batches van 10. Daarna als bestand opnieuw ingelezen, met de tijd *afgerond* op de seconde (± de helft van de regels verschuift 1 s). Dat drie keer, telkens na een herstart (`OpenServer` opnieuw).
  - Resultaat: steeds 0 toegevoegd, 50 000 vangnet-overslagen en lengte 100 000.
  - Tijden: laden 0,4–0,7 s, herimport 0,26–0,34 s. Dat is geen merkbare O(n²).
- **mag – grens van de gulzige koppeling.** De koppeling neemt de dichtstbijzijnde partner eerst en is één-op-één. Daardoor gaat ze mis bij veel identieke regels per seconde, of bij een verschuiving van 2 s:
  - Kunstmatige stresstest: één tekst 25 000× (≈ 7× per seconde, afgerond). Bij de eerste herimport kwamen er **3 regels bij**; daarna bleef het stabiel.
  - Die herimport kostte 0,8–1,5 s, door de lineaire scan over `byText` per tekst.
  - In echte CS2-logs komt zo'n dichtheid niet voor: kills en schade hebben coördinaten en HP, en Round_Start/End liggen seconden uit elkaar.
  - Wel een restrisico bij een **verschuiving van 2 s** met dezelfde tekst 1 s uit elkaar (H 10/11, F 12/13 → F13 vindt niets).
  - Het vangnet helpt niet bij een tijdzone- of klokverschil van meer dan 2 s tussen bestand en stroom. Dan telt alles dubbel en vangt alleen de diagnose (R1b) het op. Thuistest punt 4 blijft dus verplicht.
- **Ten onrechte weggooien:** dit kan alleen als dezelfde tekst binnen ±2 s *uitsluitend* in het bestand staat en de andere *uitsluitend* in de stroom. Dat gebeurt in de praktijk alleen aan de rand van een gat (tool dicht of herstart).
  - Kills, `attacked` en `threw` hebben coördinaten en HP en botsen niet.
  - Botsen kan wel bij `purchased`, `assisted killing`, `say` en de vaste `round_stats`-JSON-regels (`JSON_BEGIN{`, `}}JSON_END`).
  - Geen van die regels telt mee in K/D/ADR. Twee identieke `say !N` binnen 2 s: de laatste stem telt toch. Aanvaardbaar.
- **mag – volgorde binnen een seconde.** Bij een overgeslagen tweeling zet `batch[k] = s.recs[idx].Ord` de Ord van de partner als `prev`. Die partner kan in een andere seconde staan. Een nieuwe regel direct erna, in dezelfde seconde, kan daardoor vóór eerdere opgeslagen regels van die seconde gesorteerd worden.
  - Dit speelt alleen bij een mix van nieuwe en overgeslagen regels in één seconde, dus aan de rand van een gat.
  - Herstel: `prev` niet zetten (of op NaN) bij een vangnet-overslag.
- **Thread-safety:** in orde. Alle nieuwe velden (`keyIdx`, `byText`, `claimed`, `skipKeys`, `crossSk`) worden alleen onder `s.mu` gebruikt. De uitzondering is `load`, maar die draait vóór de eerste gelijktijdige toegang. `recs` wordt nooit herordend, dus de int32-indexen blijven geldig. `commitSkips` wordt pas na een geslaagde fsync uitgevoerd, of als er niets is toe te voegen. Een schrijffout laat de koppelingen dus ongemoeid.
- **Diagnose R1b:** de controle is passend. Een kill-tekst (met coördinaten) uit beide bronnen is een echte dubbel. "Slachtoffer twee keer dood in een ronde met beide bronnen" kan vals alarm geven in respawn-modi aan de rand van een gat; dat is aanvaardbaar.

### Overige punten
- **R2 – in orde.**
  - De modus wordt afgeleid uit `rcon from` (`game_type`/`game_mode`), `server_cvar`, `Game Over: <mode>` en `ar_*`.
  - `ffa` blijft over mapwissels heen staan. Dat is terecht, want de cvar blijft ook staan. `$Reset` zet `mp_teammates_are_enemies 0`, dus na een volgende modus gaat het weer uit.
  - **mag (test thuis):** niet geverifieerd is of CS2 een lange rcon-opdracht volledig logt. Wordt de regel afgekapt, dan mist de afleiding `game_mode`/`teammates` aan het eind. Gevolg: DM wordt alleen herkend via `Game Over: deathmatch`, en tot dan zijn FFA-kills teamkills (DM telt toch niet).
- **R3 – in orde op de host.**
  - Een .bat-ini zonder `Role` krijgt via [H] in de .bat `Server=127.0.0.1`. De tool ziet dat als lokaal en kiest `stats`. Bij een eigen LAN-IP geeft `net.InterfaceAddrs` ook `stats`. Bij een IP van een andere pc wordt het `bediening`.
  - De afgeleide rol wordt bij de eerstvolgende opslag vast in de ini geschreven.
  - **mag:** [H] in de *tool* zet wel `Server=127.0.0.1`, maar niet `Role=stats`. Dat is anders dan het herstelvoorstel in de review. Een pc met een eerder opgeslagen `Role=bediening` die host wordt, krijgt dus geen stats. F5 toont dan wel de grijze rolregel, maar geen rode waarschuwing. Herstel: in `StartServer` ook `c.Role = config.RoleStats` zetten, met een melding.
- **R4 – in orde.** Na Game Over geldt `phaseUnknown`. Een impliciete wedstrijd zonder beëindigde ronde wordt bij Match_Start weggegooid. Beide gevallen zijn getest.
- **R5 – in orde.**
  - De controle draait in een eigen goroutine en `status` heeft een time-out van 10 s, dus de UI blokkeert niet.
  - Er wordt pas iets gedaan na 90 s stilte, en hooguit 1× per 2 min.
  - Bij 0 spelers wordt niets verstuurd en komt er geen melding.
  - `lastResend` wordt alleen in die goroutine gebruikt.
  - **mag:**
    - Bij een lege server en een stille stroom gaat er elke 15 s een `status` via RCON. Die verschijnt als `rcon from`-regel in het serverlog en is verder onschadelijk.
    - Bij een onbekend statusformaat, of alleen bots (die soms worden weggekickt en de server laten slapen), komt er elke 2 min een rode Log-regel.
- **LEESMIJ – in orde.** UTF-8 met BOM, CRLF op alle 231 regels; het blok "Vier regels voor de LAN" staat bovenaan.
