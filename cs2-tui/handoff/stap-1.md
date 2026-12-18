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
