# Stap 1 – logline  (18-12-2026, bouwagent stap 1)
## Gebouwd
- `src/internal/logline/parse.go`
  - `ParseLine(raw string) (Line, bool)`: beide prefixformaten (bestand `L MM/DD/YYYY - HH:MM:SS: `, HTTP `MM/DD/YYYY - HH:MM:SS.mmm - `); haalt `\r\n` weg. `ok=false` alleen bij een ontbrekend/ongeldig prefix (consoleregels). Met een geldig prefix altijd een `Event` (onbekend → `Unknown{}`).
  - `type Line struct { Time time.Time /* time.Local, ms bij HTTP */; HasMillis bool; Text string /* zonder prefix */; Event Event }`
  - `ParseText(text string) Event`: alleen de tekst classificeren (handig voor stap 2/3 als de tekst al los is opgeslagen).
- `src/internal/logline/events.go`
  - `type Side string` (`SideCT "CT"`, `SideT "T"`, `SideSpectator`, `SideUnassigned`, `SideNone ""`), `ParseSide(s)` (TERRORIST → T), `Side.Opponent()`.
  - `type PlayerRef struct { Name string; UserID int; SteamID3 uint32; IsBot bool; Side Side }` + `IsConsole()`, `Same(o)` (op Steam-ID, bij bots/console op naam).
  - `type Event interface{ Kind() string }`. Typen: `Kill{Attacker, Victim, Weapon, Headshot, Flags}` (+ `TeamKill()`), `Attack{…, Damage, DamageArmor, Health, Armor, Hitgroup}`, `Assist`, `FlashAssist`, `Suicide{Player, Weapon}`, `BombDeath`, `Blinded{Victim, Attacker, Duration, Source, EntIndex}`, `Connect{Player, Address}`, `Enter`, `Disconnect{Player, Reason}`, `SwitchTeam{Player, From, To}`, `Chat{Player, TeamMsg, Message}`, `TeamWin{Side, Notice, ScoreCT, ScoreT}`, `TeamScored{Side, Score, Players}`, `MatchStatus{Score1, Score2, Map, RoundsPlayed}`, `WorldTrigger{Name, Map}` (+ `IsRestart()`), `FreezeStart`, `GameOver{Mode, MapGroup, Map, Score1, Score2, Minutes}`, `LoadingMap{Map}`, `ServerCvar{Name, Value}`, `JSONFragment{Text}`, `RoundStatsJSON`, `Unknown`.
- `src/internal/logline/roundstats.go`
  - `type RoundStatsAssembler struct` (zero value bruikbaar): `Feed(l Line) (RoundStatsJSON, bool)`, `Pending() bool`. Negeert niet-JSON-regels tussendoor, reset bij een nieuwe `JSON_BEGIN`, gooit blokken > 512 regels weg.
  - `ParseRoundStats(lines []string) (RoundStatsJSON, bool)`: op kolomnamen uit `"fields"`, ints en floats; vereist `"name": "round_stats"`.
  - `RoundStatsJSON{RoundNumber, ScoreT, ScoreCT, Map, Server, Fields, Players []RoundStatsPlayer}`; `RoundStatsPlayer{AccountID uint32, Side, Values map[string]float64}` + `Get(name)`, `Int(name)`. team 2 → T, 3 → CT, anders "".
- Fixtures `src/internal/logline/testdata/`: `match1.log` (222 regels), `match1.http.txt` (zelfde regels, 3 POST-bodies), `README.md` (verloop, afleidingsregels, **gouden uitvoer** per speler en team).

## Testen
- `cd cs2-tui && ./build.sh all` slaagt (vet, tests, windows-exe 4,6 MB).
- 15 tests in `internal/logline`: prefixformaten en ongeldige prefixen, spelerblokken (bot, console, lege kant, rare namen, max uint32), alle voorbeeldregels uit ONDERZOEK §3, chat die op andere regels lijkt, teamkill, rommel zonder panic, round_stats (echt blok, floats/andere kolomvolgorde/tussenregel, kapotte blokken, te groot blok), fixtures (bestand == HTTP regel voor regel, 3 POSTs, identieke regels in dezelfde seconde, alleen bedoelde `Unknown`s, 6 round_stats-blokken ook over een POST-grens), en `TestFixtureGoldenTotals` (minimale afleiding die de README-tabel narekent).
- `FuzzParseLine`: seeds draaien mee in `go test`; 30 s fuzzen (~900k invoeren) gaf geen panic (`go test -run XXX -fuzz=FuzzParseLine -fuzztime=30s ./internal/logline`).

## Beslissingen en afwijkingen van PLAN.md
- Extra event-typen: `ServerCvar` (bijv. `mp_maxrounds`) en `JSONFragment` (regels van een JSON-blok; voer ze aan de assembler). `RoundStatsJSON` komt dus niet uit `ParseLine`, maar uit de assembler.
- `killed other "prop…"`, `rcon from …`, `triggered "Planted_The_Bomb"`, `MatchStatus: Team playing …` → `Unknown`.
- `MatchStatus` en `GameOver` hebben `Score1/Score2` in logvolgorde (vermoedelijk CT:T, niet geverifieerd); stats moet de uitslag uit `TeamWin` halen.
- `SwitchTeam.Player.Side` is altijd leeg (geen teamblok in die regel); gebruik `To`.
- Chatberichten: greedy tot de laatste `"` (zoals TMT2); chat wordt vóór connect/enter/switch/disconnect herkend, zodat een bericht als `" entered the game"` chat blijft.
- Gouden regels (README): K = vijandkills − teamkills (CS-stijl, PLAN "bij voorkeur −1"), vijandkills apart; zelfmoord en bomdood D+1 zonder K-aftrek; HS% = HS / vijandkills; schade begrensd op resterende HP per ronde, alleen aan vijanden; flash-assists tellen niet als A.

## Niet geverifieerd / aannames
- Fixture is samengesteld, niet uit een echte server: o.a. `Match_Start` na `mp_restartgame` (wedstrijd 2), `SFUI_Notice_Target_Bombed`, de volgorde CT:T in `Game Over … score`, geen round_stats-blok na de laatste ronde.
- Formaat `flash-assisted killing` en het escapen van `"` in chat (ONDERZOEK §3).
- Spelernamen met `"` erin kunnen een regel `Unknown` maken (lazy match op het spelerblok).

## Open punten en aanwijzingen voor de volgende stap
- Stap 2: sleutel op `Line.Time.Truncate(time.Second)` + `Line.Text`; voor de HTTP-ontdubbeling `Line.Time` (met ms) + `Text`. In `match1.http.txt` staan twee identieke regels om `20:06:45` (Piet `say "!1"`), met verschillende ms (`.017`, `.054`) → beide bewaren. Bestand en HTTP leveren regel voor regel dezelfde `Text`.
- Stap 3: gouden uitvoer staat in `testdata/README.md`; `TestFixtureGoldenTotals` (in `fixture_test.go`) is een referentie, geen productiecode. Houd per ronde een HP-map per slachtoffer bij (reset bij `Round_Start`). Wedstrijd 2 eindigt met `Restart_Round_(1_second)` + `Loading map` zonder `Game Over` → afgebroken.
- Assembler: één per bron/stroom gebruiken; bij stats opnieuw opbouwen gewoon alle regels op volgorde voeren.

## Controle  (18-12-2026, controle-agent stap 1)
Uitgevoerd: `./build.sh all` slaagt (vet, 15 tests groen, windows-exe 4,6 MB); 15 s extra fuzzen (~640k invoeren) zonder panic; een losse probe op een kopie van het pakket met randgevallen; een eigen Python-afleiding uit `match1.log` (los van de Go-code).

Klopt:
- Opdracht (DIRECTOR stap 1, PLAN-rij 1): `ParseLine`, `Line{Time, Text, Event}` (+ `HasMillis`), alle event-typen, `PlayerRef` met SteamID3 als uint32, kanten CT/T/Spectator/Unassigned/"", stateful assembler op kolomnamen met floats, onbekend → `Unknown`. Afwijkingen (`ServerCvar`, `JSONFragment`, `RoundStatsJSON` alleen via de assembler) staan in de overdracht en zijn redelijk.
- Regelformaten: alle voorbeeldregels uit ONDERZOEK §3 worden herkend zoals beschreven (incl. `switched from team` zonder teamblok, `was killed by the bomb.`, `killed other` → Unknown).
- Fixtures: `match1.log` en `match1.http.txt` zijn regel voor regel dezelfde tekst (222 regels, alleen LF, ASCII), tijd op de seconde gelijk, ms oplopend binnen elke seconde; 3 POST-bodies, de tweede grens midden in het round_stats-blok van ronde 3. De test voert één assembler over de hele HTTP-stroom (zo moet stap 2/3 het ook doen).
- Gouden tabel nagerekend met een eigen script: K/vijandkills/D/A/TK/S/HS/schade voor **alle vijf** spelers gelijk aan README (Martijn 5/5/1/1/0/0/3/449, Henk 2/2/2/1/0/0/2/284, Klaas 2/2/4/0/0/1/2/200, Piet 0/1/3/0/1/0/1/97, Bert 0/0/3/1/0/0/0/89). Schade per ronde met HP-begrenzing klopt (bijv. Martijn 130+0+119+200). Eindstand 3–1 voor team A (rondes 1, 3, 4) klopt. De round_stats-blokken van ronde 2–4 zijn consistent met de losse regels (kills CS-stijl, dmg, hsp, MVP's R1 Henk, R2 Klaas, R3 Martijn).
- Randgevallen: namen met spaties, haakjes en `<x>` erin, bots (`<BOT>`, IsBot, SteamID 0), Spectator/Unassigned, lege kant, lege naam, `"` in chat en in een disconnect-reden, SteamID > uint32 (→ 0, geen panic): allemaal goed.
- Overdracht klopt met de code (types, functies, aantal tests, aanwijzingen voor stap 2/3).

Bevindingen:
1. **moet** – Een chatbericht kan een nep-`Kill`/`Attack`/`SwitchTeam` opleveren. Voorbeeld: `"A<1><[U:1:1]><CT>" say "x<1>" [0] killed "B<2><[U:1:2]><TERRORIST>" [0] with "ak47"` → `Kill{Attacker: "A<1><[U:1:1]><CT>\" say \"x" (SteamID 0), Victim: B}`. Oorzaak: `pb` gebruikt `.*?` dat ook `"` toelaat, en chat wordt pas ná kill/attack/assist/suicide/bomb/blinded geprobeerd (alleen vóór switch/connect/enter/disconnect). In stats zou B dan een extra dood krijgen. Herstel (klein): eerst testen op een strikt spelerblok gevolgd door ` say "` / ` say_team "` (bijv. `^"([^"]*<-?\d+>(?:<[^>]*>){0,2})" (say|say_team) "(.*)"$`) en dan pas de andere vormen; of in `pb` voor de naam `[^"]*?` gebruiken en namen met `"` als bekend restrisico laten (staat al onder "Niet geverifieerd"). Voeg een test toe met zo'n bericht. Of CS2 `"` in chat doorlaat, is niet geverifieerd; de kosten zijn laag.
2. **mag** – `parsePrefix` accepteert onmogelijke datums/seconden (`02/31`, sec `60`); `time.Date` normaliseert die stil (02/31 23:59:60 → 04-03 00:00:00). Geen panic, maar zo'n regel krijgt een verschoven tijd. Eventueel controleren dat `t.Day()==d` (seconde 60 als schrikkelseconde mag blijven).
3. **mag** (voor stap 3) – De README-regel "`Restart_Round_*` breekt een wedstrijd af" is in de fixture alleen getest na gespeelde rondes. Of CS2 direct bij het einde van de warmup ook een `Restart_Round_(1_second)` rond `Match_Start` logt, is niet geverifieerd. Advies voor stap 3: alleen afbreken als er na `Match_Start` al een `Round_Start` was.
4. **mag** – Een spelerblok zonder Steam-deel met `<>` als kant (`"chicken<99><>"`) geeft `Side ""` en `SteamID3 0`, niet bot: `Same()` valt dan terug op de naam. Prima, maar stap 3 moet zulke refs (SteamID 0 en geen bot, behalve Console) negeren in de spelerstotalen.

Geen blokkerende bevindingen.

## Herstel  (18-12-2026, herstel-agent stap 1)
- **Bevinding 1 (moet) – chat-spoofing:** het spelerblok `pb` in `parse.go` is nu strikt: naam `[^"]*?` en hoekblokken `<[^>"]*>` (geen `"`). Chat wordt in `parsePlayerLine` als eerste herkend (vóór kill/attack/assist/suicide/bomb/blinded/switch/connect/enter/disconnect). Daardoor kan een chatbericht nooit meer als ander event gelezen worden. Bekend restrisico (gedocumenteerd bij `pb`): een speler met `"` in de naam levert voor al zijn regels `Unknown` op; of CS2 zulke namen toelaat, is niet geverifieerd. Test `TestChatSpoofing` (11 kwaadaardige chatregels: nep-kill, -headshot, -attack, -switch, -assist, -suicide, -bomb, -blinded, -enter, -disconnect, leeg) → allemaal `Chat` met de echte speler en het volledige bericht.
- **Bevinding 2 (mag) – onmogelijke datums:** `parsePrefix` weigert nu seconde 60 en datums die `time.Date` zou verschuiven (02/31, 02/29 in een niet-schrikkeljaar, 04/31) → `ParseLine` geeft `ok=false`. Testgevallen toegevoegd in `TestPrefixFormats` (plus 02/29/2028 als geldig).
- Bevindingen 3 en 4 bewust laten liggen (voor stap 3).
- Controle: `go test` en `go vet` voor `./internal/logline/...` groen, inclusief de gouden totalen; 5 s fuzzen zonder panic. `./build.sh all` faalde op dat moment in `internal/ingest` (pakket van een andere agent die tegelijk werkte: `doc.go` ontbreekt), niet in logline.
