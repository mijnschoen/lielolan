# Onderzoek: live data uit een vanilla CS2-server (18-12-2026)

Bronnen:
- "Dump": SteamDatabase GameTracking-CS2 `DumpSource2/convars.txt` + `commands.txt`, commit 980913a (17-12-2026), volledig gelezen.
- "Echte log": verbatim regels uit CS2-logs of testfixtures van onderhouden CS2-tools, zoals hjbdev/cs-log-parser-php `tests/CS2Test.php`, JensForstmann/tmt2, arieladasme/cs2-watch `testdata/log-samples.txt`, AlbertoLupatin/Povo-CS2 en rasmusbaeckstrom/CS2stats.
- "Niet geverifieerd": aanname of horen-zeggen. Thuis of op de LAN testen.

## 1. Loggen: cvars (dump)
| naam | soort | standaard | betekenis |
|---|---|---|---|
| `log` | command | – | `log on` zet loggen naar bestand/console aan. Standaard staat loggen **uit**. |
| `sv_logfile` | cvar | **0** | schrijf naar logbestand → zelf 1 zetten |
| `sv_logecho` | cvar | 1 | echo naar console |
| `sv_logflush` | cvar | 0 | flush per regel (traag), laten staan |
| `sv_logsdir` | cvar | `logs` | map binnen `game\csgo` |
| `sv_log_onefile` | cvar | 0 | alles in één bestand |
| `mp_logdetail` | cvar | 0 | aanvallen loggen: 0 uit, 1 vijand, 2 teamgenoot, 3 beide → **3** voor schade/ADR |
| `mp_logdetail_items` | cvar | 0 | item-regels (niet nodig) |
| `mp_logmoney` | cvar | 0 | geld (niet nodig) |
| `sv_log_roundstats` | cvar | **1** | JSON-blok `round_stats` (zie §3) |
| `logaddress_add_http "uri"` | command | – | live logregels via HTTP POST |
| `logaddress_del_http`, `logaddress_delall_http`, `logaddress_list_http`, `logaddress_add_http_delayed` | command | – | beheer |
| `logaddress_token_secret` | cvar | "" | ongedocumenteerd, niet gebruiken |
| `status`, `status_json` | command | – | status, ook in JSON (uitvoer niet geverifieerd) |
| `sv_hibernate_when_empty` | cvar | 1 | zetten wij op 0 (staat al in BASE) |

**Bestaan niet meer in CS2:** `logaddress_add` (UDP), `logaddress_list`, `logaddress_del`, `sv_logsecret`, `mp_logdetail_lifetime`, `mp_logloadouts`, `users`/`listid` (alleen voor ontwikkelaars). UDP-logstreaming is dus weg; live loggen kan alleen via HTTP.

Aanbevolen setup (zoals TMT2): `log on; sv_logfile 1; mp_logdetail 3; logaddress_delall_http; logaddress_add_http "http://IP:POORT/log/<geheim>"`.

## 2. Logbestanden
- Locatie: `...\Counter-Strike Global Offensive\game\csgo\logs\` (bevestigd door meerdere CS2-tools).
- Naam: `YYYY_MM_DD_HHMMSS.log`. Waarschijnlijk één bestand per map-load (niet geverifieerd).
- Regelformaat in het bestand: `L 10/27/2026 - 21:43:27: <gebeurtenis>`, zonder milliseconden. Er staan ook regels zonder `L`-prefix in (console); die negeren.
- Het bestand wordt pas geschreven na `log on` + `sv_logfile 1`. Of `+log on` als startparameter werkt, is niet geverifieerd; stuur het daarom ook via RCON na elke map-load.

## 3. Regelformaten (echte CS2-regels)
SteamID-formaat in de log: `[U:1:N]`; bots: `<BOT>`. `STEAM_1:` komt niet voor. Spelerblok: `"Naam<userid><[U:1:N]><TEAM>"`, met TEAM = `CT`, `TERRORIST`, `Unassigned`, `Spectator` of leeg.

```
L 10/01/2023 - 16:31:58: "GEO<0><[U:1:353168853]><CT>" [-884 537 -32] attacked "Elix<3><[U:1:302549372]><TERRORIST>" [-1035 564 -47] with "m4a1" (damage "90") (damage_armor "19") (health "10") (armor "81") (hitgroup "head")
L 10/01/2023 - 16:32:00: "GEO<0><[U:1:353168853]><CT>" [-835 525 -32] killed "Elix<3><[U:1:302549372]><TERRORIST>" [-762 615 -30] with "m4a1_silencer" (headshot)
L 10/01/2023 - 16:32:01: "Bluefish<2><BOT><TERRORIST>" [1 2 3] killed "Seal<3><BOT><CT>" [665 -811 -416] with "p90" (headshot attackerinair)
L 10/01/2023 - 16:32:02: "A<5><[U:1:111]><CT>" [1 2 3] killed "Sas<4><BOT><TERRORIST>" [2585 -344 -352] with "awp" (headshot penetrated)
L 10/01/2023 - 16:32:03: "A<5><[U:1:111]><CT>" [1 2 3] killed "Seal<3><BOT><TERRORIST>" [812 -1660 -416] with "ssg08" (noscope)
L 10/01/2023 - 16:32:04: "A<5><[U:1:111]><CT>" [1 2 3] killed other "prop_dynamic<436>" [448 -1403 -416] with "knife_t" (attackerinair)
L 10/01/2023 - 16:32:16: "Elix<3><[U:1:302549372]><TERRORIST>" assisted killing "GEO<0><[U:1:353168853]><CT>"
L 10/01/2023 - 16:32:17: "X<7><[U:1:222]><CT>" [287 -1299 -751] committed suicide with "world"
L 10/01/2023 - 16:32:18: "X<7><[U:1:222]><CT>" [287 -1299 -751] was killed by the bomb.
L 10/01/2023 - 16:32:19: "Kaph<6><[U:1:149882025]><CT>" blinded for 1.01 by "Scriib<8><[U:1:94156635]><CT>" from flashbang entindex 568
L 10/01/2023 - 16:32:46: "Scriib<8><[U:1:94156635]><>" connected, address "127.0.0.1:1234"
L 10/01/2023 - 16:31:24: "GEO<0><[U:1:353168853]><>" entered the game
L 10/01/2023 - 16:54:57: "GEO<0><[U:1:353168853]>" switched from team <CT> to <TERRORIST>
L 10/01/2023 - 17:18:54: "Elix<3><[U:1:302549372]><TERRORIST>" disconnected (reason "NETWORK_DISCONNECT_DISCONNECT_BY_USER")
L 10/01/2023 - 17:18:55: "Nickname<0><[U:1:12345678]><TERRORIST>" say "Hello there"
L 10/01/2023 - 17:18:56: "Nickname<0><[U:1:12345678]><TERRORIST>" say_team "!2"
L 10/01/2023 - 17:18:57: "Console<0>" say "HLSW-test"
L 10/01/2023 - 16:39:30: Team "TERRORIST" triggered "SFUI_Notice_Terrorists_Win" (CT "0") (T "2")
L 10/01/2023 - 16:55:44: Team "TERRORIST" scored "8" with "5" players
L 10/27/2026 - 21:43:22: MatchStatus: Score: 1:0 on map "de_mirage" RoundsPlayed: 1
L 10/01/2023 - 17:19:10: World triggered "Match_Start" on "de_inferno"
L 10/01/2023 - 17:19:11: World triggered "Round_Start"
L 10/01/2023 - 17:19:12: World triggered "Round_End"
L 10/01/2023 - 17:19:13: World triggered "Game_Commencing"
L 10/01/2023 - 17:19:14: World triggered "Restart_Round_(1_second)"
L 10/25/2026 - 02:39:10: Starting Freeze period
L 10/01/2023 - 17:18:40: Game Over: competitive mg_epic_bomb de_inferno score 15:15 after 42 min
L 07/17/2026 - 18:14:40: Loading map "ar_pool_day"
L 07/17/2026 - 18:14:24: rcon from "192.168.1.128:1280": command "say test"
L 07/17/2026 - 18:14:24: server_cvar: "mp_maxrounds" "15"
```
Opmerkingen:
- `switched from team` heeft geen teamblok achter de speler.
- Ronde-winst: `SFUI_Notice_CTs_Win`, `SFUI_Notice_Terrorists_Win` en `SFUI_Notice_Target_Saved` zijn echt. `SFUI_Notice_Bomb_Defused` en `SFUI_Notice_Target_Bombed` zijn naar analogie (niet geverifieerd). Leid de winnaar daarom af van het **team** (`Team "CT"`/`Team "TERRORIST"`) en de scores `(CT "x") (T "y")`, niet van de notice-naam. Teken: `SFUI_Notice_` gevolgd door één woord.
- Schade (`attacked`) verschijnt alleen bij `mp_logdetail` ≥ 1. `damage` kan hoger zijn dan de resterende HP (AWP-headshot 400+). Begrens dus voor ADR op de HP vóór de treffer: `health` is de HP ná de treffer, dus effectief = min(damage, health_voor), met health_voor = health + damage, begrensd op 100 per leven. Eenvoudiger: houd per slachtoffer per ronde de resterende HP bij (start 100).
- Chat: TMT2 parseert met `/^say(_team)? "(.*)"$/` (greedy). Hoe aanhalingstekens in een bericht worden ge-escaped, is niet geverifieerd.
- `flash-assisted killing`: niet geverifieerd (twee parsers verwachten het). Wel parsen, niet nodig.
- Niet gevonden voor CS2: `STEAM USERID validated`, `changed name to`, `Started map`, `ACCOLADE`. Ontbreken mag dus niet storen.
- Teamkills: dader en slachtoffer zitten aan dezelfde kant. Telt niet als kill (bij voorkeur -1, zoals in CS) en staat apart.

### round_stats-blok (echte CS2-logs)
```
L 07/03/2024 - 23:50:19: JSON_BEGIN{
L 07/03/2024 - 23:50:19: "name": "round_stats",
L 07/03/2024 - 23:50:19: "round_number" : "19",
L 07/03/2024 - 23:50:19: "score_t" : "12",
L 07/03/2024 - 23:50:19: "score_ct" : "6",
L 07/03/2024 - 23:50:19: "map" : "de_mirage",
L 07/03/2024 - 23:50:19: "server" : "LieLoLan",
L 07/03/2024 - 23:50:19: "fields" : "             accountid,   team,  money,  kills, deaths,assists,    dmg,    hsp,    kdr,    adr,    mvp,     ef,     ud,     3k,     4k,     5k,clutchk, firstk,pistolk,sniperk, blindk,  bombk,firedmg,uniquek,  dinks,chickenk"
L 07/03/2024 - 23:50:19: "players" : {
L 07/03/2024 - 23:50:19: "player_1" : "              610675,      2,   8550,     19,      9,      4,   1953,  42.11,   2.11,    108,      4,      5,     67,      1,      0,      0,      0,      2,      3,      0,      0,      1,     56,     11,      6,      1"
L 07/03/2024 - 23:50:19: "player_10" : "                   0,      0,    800,      0,      0,      0,      0,   0.00,   0.00,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0,      0"
L 07/03/2024 - 23:50:19: }}JSON_END
```
- De waarden zijn **wedstrijdtotalen tot nu toe**, niet per ronde (adr = dmg / gespeelde rondes).
- Het blok komt bij `Starting Freeze period`, dus aan het **begin** van een ronde. `round_number` is de ronde die begint. Na de laatste ronde komt er mogelijk geen blok (niet geverifieerd).
- team: 2 = T, 3 = CT, 0 = leeg. accountid = N uit `[U:1:N]`; bots = 0.
- Het formaat varieert (in 2026 soms floats als `0.000000`). Parse dus op de kolomnamen in "fields" en tolereer floats.
- Gebruik: als **controle/aanvulling** (hsp, mvp, ef, ud, 3k/4k/5k). De hoofdbron blijven de losse kill/attack-regels, omdat die ook de laatste ronde dekken.

## 4. Live via HTTP (`logaddress_add_http`)
Echte request (cs2-watch):
```
POST /log
X-LogBytes-BeginOffset: 118
X-LogBytes-EndOffset: 271
X-Tick-Start: 339
X-Tick-End: 340
X-SteamID: [A:1:2404786178:50561]
X-Server-Addr: 186.104.70.128:27015
X-Timestamp: 07/17/2026 - 18:14:24.392
X-Server-Instance-Token: 7be6ded70c65df71
X-Game-Map: ar_pool_day
X-Game-State: Warmup
X-Game-TeamCT: CT
X-Game-ScoreCT: 0
X-Game-TeamT: T
X-Game-ScoreT: 0
Content-Type: text/plain
User-Agent: Valve/Steam HTTP Client 1.0 (730)

07/17/2026 - 18:14:24.314 - rcon from "192.168.1.128:1280": command "say test"
07/17/2026 - 18:14:24.329 - "Console<0>" say "test"
```
- De body bestaat uit meerdere regels (LF). Het formaat is `MM/DD/YYYY - HH:MM:SS.mmm - <gebeurtenis>`: **met milliseconden en zonder `L`**. Verder zijn het dezelfde gebeurtenissen als in het bestand.
- Batches komen elke 0,1–1 s. De offsets beginnen na een map-load weer bij 0.
- Antwoord altijd 200. Mogelijk stuurt de server een batch opnieuw als hij geen 200 krijgt (horen-zeggen) → ook binnen de HTTP-stroom ontdubbelen.
- Een ontvanger op 127.0.0.1 werkt. Er is geen beperking door `sv_lan` gevonden. Na het registreren kan er een eerste burst komen.

## 5. Overige bronnen
- **Game State Integration**: alleen in de client. Een speler ziet alleen zichzelf; alleen een spectator ziet `allplayers`. De dedicated server levert geen GSI. **Niet bruikbaar** als statistiekbron.
- **`status`** (via RCON) toont **geen SteamID's** meer. Kolommen: `id time ping loss state rate adr 'naam'`; bots tonen `BOT`; de map staat in de regel `loaded spawngroup(...) : SV: [1: <map> | main lump | mapload]`. `status_json` bestaat (dump), de uitvoer is niet geverifieerd → in de tool optioneel proberen, met terugval op `status`.

## 6. Map-vote
- **Ingebouwd** (`mp_endmatch_votenextmap`): alleen aan het einde van een wedstrijd en alleen binnen de mapgroup/modus. Staat bij ons bewust uit (BASE). Afgewezen als hoofdroute.
- **`callvote`** bestaat, maar is `client_can_execute`. De bijbehorende `sv_vote_issue_changelevel_allowed`/`nextlevel_allowed` zijn *developmentonly*. Starten via RCON is niet geverifieerd en waarschijnlijk niet mogelijk. Afgewezen.
- **Chatstemming door de tool**: werkt. De chatregels bevatten `[U:1:N]`, dus de tool kan één stem per Steam-ID tellen. De tool stuurt via RCON `say`. Kleurcodes `\x01`–`\x10` werken in TMT2 (niet zelf getest). Strip `;` en `"` uit say-tekst. De maximale lengte is onbekend: houd regels kort (< 120 tekens) en zet elke optie op een eigen regel. **Gekozen route**; vereist de live HTTP-logstroom.

## 7. Demo's (GOTV)
`tv_enable` (standaard 0, notify), `tv_record <naam>`, `tv_stoprecord`, `tv_autorecord` (0), `tv_delay` (120), `tv_record_immediate` (0) bestaan allemaal (dump). `tv_enable 1` vereist waarschijnlijk een map-load voordat `tv_record` werkt (horen-zeggen). Het `.dem`-bestand komt waarschijnlijk in `game\csgo\` (niet geverifieerd). Kosten: enkele tientallen MB per wedstrijd en wat CPU. In de tool alleen als schakelaar die standaard **uit** staat.

## 8. RCON
- Vóór het auth-antwoord komt een leeg type-0-pakket. Auth-id -1 betekent een fout wachtwoord.
- Lange antwoorden kunnen over meerdere pakketten verdeeld zijn: lees tot een korte timeout (zoals de .bat) of gebruik de lege-commando-truc. Niet geverifieerd hoe CS2 dat precies doet.
- `rcon_password` kan niet worden opgevraagd (server_cannot_query).
