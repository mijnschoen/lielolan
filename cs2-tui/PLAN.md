# LieLoLan CS2-TUI: architectuur en bouwplan

Werknaam: **`lielolan-cs2.exe`**, één Windows-bestand.

## 0. Mapindeling (projectroot `check_specs_for_lan/`)
```
mise.toml                 Go 1.27 via mise (`mise exec -- go ...`)
lielolan/                 handboek (page.src.html, index.html) + LieLoLan-CS2.bat (terugvaloptie)
cs2-tui/
  PLAN.md                 dit plan (architectuur + stappen)
  DIRECTOR.md             werkwijze director, stapopdrachten, voortgang
  docs/ONDERZOEK.md       onderzoek: cvars, logformaten, HTTP, vote, demo
  handoff/stap-N.md       overdracht per stap (geschreven door de bouwagent)
  build.sh                ./build.sh [test|windows|linux|all]
  src/                    Go-module `lielolan/cs2tui`
    cmd/lielolan-cs2/     main
    internal/<pakket>/    logline, store, ingest, stats, rcon, presets (+gen/), control, server, vote, export, ui, config
    testdata/             (per pakket: internal/<pakket>/testdata/)
  dist/                   build-uitvoer (exe, zip); niet in git
```

## 1. Architectuur

```
            CS2 dedicated server (host-pc)
   RCON (TCP 27015) ▲        │ logaddress_add_http (HTTP POST, live)
                    │        ▼                      game\csgo\logs\*.log (achteraf)
 ┌──────────────────┴────────────────────────────────────────┐
 │ lielolan-cs2.exe                                          │
 │  rcon/      Source-RCON-client                            │
 │  server/    CS2 vinden, starten, firewall, logsetup       │
 │  presets/   RESET/BASE/... (gegenereerd uit de .bat)      │
 │  control/   modus wisselen (stap 1 → wachten → stap 2)    │
 │  logline/   parser: bestand- én HTTP-formaat → Event      │
 │  ingest/    HTTP-listener + bestandsimport → store        │
 │  store/     append-only events.jsonl, ontdubbeld          │
 │  stats/     wedstrijden/rondes afleiden, aggregaties      │
 │  vote/      chatstemming                                   │
 │  export/    CSV + tekstsamenvatting                       │
 │  ui/        Bubble Tea-schermen                           │
 └───────────────────────────────────────────────────────────┘
   lielolan-data\ naast de exe: events.jsonl, spelers.ini, export\
```

### Gegevensstroom en ontdubbeling (harde eis)
1. Elke logregel wordt genormaliseerd: de tijdstempel wordt afgekapt op hele seconden (het bestand heeft geen ms, HTTP wel) en de prefix (`L ` / `.mmm - `) gaat eraf. Over blijven `ts` (seconde) en `tekst`.
2. **Binnen de HTTP-stroom** worden exacte duplicaten eerst weggefilterd op de tijdstempel met ms plus de tekst. Dat vangt een opnieuw verzonden batch op.
3. **Sleutel** = `sha1(serverID | ts | tekst | n)`. Daarin is `n` het volgnummer van dezelfde (ts, tekst) binnen die seconde in de bronvolgorde. Zo hebben twee echt verschillende identieke regels in dezelfde seconde (bijv. 2× `Round_End`) elk een eigen sleutel, en krijgen live en bestand dezelfde sleutels. `serverID` = de host-naam uit de config, standaard "lielolan".
4. `store` bewaart alleen regels met een nieuwe sleutel (in-memory set, geladen bij de start). Opnieuw inlezen is daarmee idempotent. Opslag: `events.jsonl` (append-only, `fsync` per batch; een afgebroken laatste regel wordt bij het laden genegeerd en weggeknipt).
5. De statistieken worden altijd **afgeleid** uit de opgeslagen regels, gesorteerd op (ts, aankomstvolgorde). Er worden geen tellers los bewaard, dus dubbel tellen is onmogelijk zodra de regels uniek zijn.
6. Restrisico (gedocumenteerd): begint de HTTP-stroom midden in een seconde waarin twee identieke regels staan, dan kan `n` verschillen. Dat is zeer zeldzaam, en de regel krijgt in dat geval hooguit één keer een dubbele `Round_End`, wat de afleiding negeert (een ronde eindigt één keer).

Waarom geen SQLite: dat kan in pure Go alleen met een grote extra afhankelijkheid (modernc). Een weekend levert hooguit ~100k regels; dat past ruim in het geheugen en is in < 1 s opnieuw afgeleid.

### Afleiding (stats)
- **Wedstrijd** = van `World triggered "Match_Start" on "<map>"` (of de eerste `Round_Start` na `Game_Commencing`/`Loading map`) tot `Game Over:` of de volgende Match_Start/Loading map. Wedstrijd-ID = map + starttijd. Warmup telt niet mee: rondes tellen pas na Match_Start. `mp_restartgame` (`Restart_Round`) start de wedstrijd opnieuw; de afgebroken poging wordt als "afgebroken" bewaard en telt niet in de totalen.
- **Ronde**: Round_Start … `Team "X" triggered "SFUI_Notice_*" (CT "a") (T "b")`. De winnaar is de kant X. Rondenummer = a+b.
- **Halftime**: rondes worden aan een **team** toegekend, niet aan een kant. Team = de set Steam-ID's die in die ronde aan de winnende kant stond. De kant van een speler blijkt uit zijn teamblok in kill/attack/switch-regels.
- **Vaste teams** (één per ruimte): `spelers.ini` koppelt Steam-ID → naam en team (A/B). Spelers zonder vaste koppeling krijgen per wedstrijd het team van de meerderheid aan hun kant. Bij een onbekende teamindeling gelden "kant in ronde 1 = team 1".
- Per speler: K, D, A, teamkills, zelfmoorden, HS%, schade, ADR (schade begrensd op de resterende HP van het slachtoffer, alleen schade aan vijanden, gedeeld door de gespeelde rondes), rondes gespeeld, gewonnen rondes en gewonnen wedstrijden. MVP, 3k/4k/5k en utility-schade komen uit `round_stats` als die er zijn.
- Scopes: **ronde, wedstrijd, serie** (aaneengesloten wedstrijden van dezelfde twee teams; een handmatig gestart "serie"-label in de tool, standaard per dag), **dag** (een dag loopt van 06:00 tot 06:00, voor de nachtsessies) en **weekend** (alles). Elk scope-overzicht is er per speler en per team.
- Bots: geteld onder "BOT", buiten de spelerstotalen gehouden (instelbaar).
- **Handmatige invoer** (laatste terugval): wedstrijduitslag (map, team A-score, team B-score). Wordt opgeslagen als synthetische regel `LIELO_MANUAL ...` met een eigen sleutel; heeft voorrang op niets en verschijnt alleen bij wedstrijden zonder logdata.

### Bediening (overgenomen uit de .bat)
Alle functies van het menu in `LieLoLan-CS2.bat`: H server starten, F firewall, I info, V verbinding, 1–8 modi (comp 24/16, AR, DM, fun-rondes, Wingman, Retakes, Workshop), O oneven teams, W warmup beëindigen, P/U pauze, R restart, S swapteams, B bots weg, A regels opnieuw, C eigen commando (+ `lielo_wait N`). Configuratie in `lielo-cs2.ini` (zelfde sleutels als de .bat, plus nieuwe).
**Presets**: `internal/presets/presets_gen.go` wordt door `go generate` (een klein Go-programma in `internal/presets/gen/`) uit `lielolan/LieLoLan-CS2.bat` (vanuit `src/`: `../../lielolan/LieLoLan-CS2.bat`) gehaald (`$Reset`, `$Base`, `$AntiGhost`, `$Uneven`, `$Fun`, `Get-CompRules`, `Get-WingRules`, `Get-RetakeRules`, `$Workshop`, maplijsten). Een test faalt als het gegenereerde bestand niet meer overeenkomt met de .bat. Zo blijven .bat, pagina en TUI synchroon.
Na elke modus- of mapwissel (stap 2) stuurt de tool ook de **logsetup** (`log on; sv_logfile 1; mp_logdetail 3; logaddress_delall_http; logaddress_add_http "..."`). Dit staat apart van de presets, zodat de .bat/pagina-presets ongewijzigd blijven.

### Map-vote (chat)
- Soort a: de tool kiest 3–5 maps uit de lijst van de huidige modus (de aanraders eerst, de huidige map optioneel). Soort b: 3–5 pakketten "modus + map" uit een vaste lijst (bijv. "4v4 comp Inferno", "Arms Race Baggage", "Messen op Office"), bewerkbaar in de tool.
- Verloop: de tool zet via `say` de opties in de chat ("Typ !1 ... !N"), wacht N seconden (standaard 30), meldt halverwege de tussenstand en telt de chatregels `say`/`say_team` met `!<nr>` per Steam-ID (de laatste stem telt; bots tellen niet). Bij gelijkspel beslist het lot, of houdt de tool de huidige map als die meedoet. Daarna maakt de tool de uitslag bekend en voert hij na 5 s de winnaar uit via dezelfde twee stappen als de bediening, inclusief regels en logsetup.
- Werkt alleen met de live HTTP-logstroom. Zonder stroom toont de tool een melding en kan de host de stemmen met de hand invoeren.
- De ingebouwde einde-wedstrijd-stemming blijft uit (BASE).

### Demo (optioneel, standaard uit)
Schakelaar in Instellingen. Aan: de tool zet `tv_enable 1; tv_delay 0` bij de volgende modus- of mapwissel (stap 1, vóór `changelevel`), stuurt bij `Match_Start` `tv_record lielolan_<map>_<datum-tijd>` en bij `Game Over` `tv_stoprecord`. Uit: `tv_enable 0` bij de volgende wissel. Gemarkeerd als "test thuis".

### Export
`lielolan-data\export\`: `spelers_<scope>.csv`, `wedstrijden.csv`, `rondes.csv` en `samenvatting.txt` (groepsapp-tekst met *vet* en emoji, top 3 per categorie per dag/weekend). Ook een knop "kopieer samenvatting" (via `clip.exe` op Windows).

### Waar draait de tool?
| rol | waar | wat werkt |
|---|---|---|
| **Statistiek-pc** (aanbevolen: de host zelf) | host | alles; `logaddress_add_http "http://127.0.0.1:PORT/..."` gaat via localhost, dus geen firewallregel nodig; logbestanden lokaal opnieuw inlezen |
| **Statistiek-pc op een andere pc** (bijv. de laptop van de gebruiker) | elke pc | alles behalve het lokaal inlezen van de logbestanden (kopieer de logmap of deel hem); vereist een inkomende firewallregel voor de luisterpoort (Windows vraagt dat bij de eerste start; kies "Privé"). De tool kan de regel ook aanmaken (knop F, als beheerder) |
| **Alleen bediening** | elke pc | RCON-bediening, presets; stats uit (`stats=uit` in de ini). Meerdere tegelijk mogelijk |
Er kan maar één statistiek-pc tegelijk zijn: bij het registreren van zichzelf doet de tool `logaddress_delall_http`. De tool toont daarom welke luisteraar er actief is (`logaddress_list_http`).

## 2. Technologiekeuze
**Go 1.27 + Bubble Tea/Lip Gloss/Bubbles (Charm)**, cross-compiled met `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w"`.

Voordelen: één statisch exe-bestand van ca. 5–8 MB zonder runtime; cross-compileren werkt zonder Windows-SDK of mingw; Bubble Tea werkt in Windows Terminal en in conhost (Win10+); de standaardbibliotheek heeft `net/http` (listener) en TCP (RCON); unit-tests draaien hier op Linux, omdat de enige Windows-specifieke code (registry, firewall, `start`) achter een interface zit.

Nadelen en maatregelen:
- **SmartScreen**: een niet-ondertekende, gedownloade exe geeft "Windows heeft uw pc beschermd" → *Meer info → Toch uitvoeren* (één keer per pc). De handleiding vermeldt dit met een schermtekst. Alternatief: Bestand → Eigenschappen → "Blokkering opheffen". Defender-fout-positieven op Go-binaries komen soms voor; de .bat blijft dan de terugvaloptie.
- **Firewall**: alleen nodig als de statistiek-pc niet de host is (zie tabel). RCON en het spel gebruiken de bestaande regels van de .bat ([F]).
- **Distributie via het handboek**: `.exe` en `.bat` kunnen niet rechtstreeks als download. De zip (exe + LEESMIJ) wordt hier vooraf gebouwd en als base64-databestand naast `index.html` in het artifact gezet; de pagina geeft hem via de bestaande `downloads`-capability als `.zip`.
- Alternatieven, afgewogen: een **PowerShell-TUI in de .bat** heeft geen installatie en geen SmartScreen, maar is hier niet te testen, traag bij het afleiden en `HttpListener` op een LAN-adres vereist admin. **.NET single-file** werkt niet: hier is alleen de runtime aanwezig, geen SDK. **Python/Node + bundler** levert grote binaries, en de Windows-runtime moet gedownload worden.

**Benodigde downloads (akkoord gebruiker nodig):**
1. Go-toolchain: `mise install go@1.27` (gebruikersniveau, geen sudo; ~70 MB) of `sudo pacman -S go`.
2. Go-modules via proxy.golang.org: `github.com/charmbracelet/bubbletea`, `lipgloss`, `bubbles` (+ hun afhankelijkheden, enkele MB). Zonder akkoord voor 2 kan het ook met alleen de standaardbibliotheek (eigen mini-TUI via ANSI), maar dat kost meer bouwtijd en levert minder fraaie resultaten op.

## 3. Bouwplan (stappen voor losse agents)
Werkwijze (details in `DIRECTOR.md`): de hoofdsessie is de **director**. Per stap start de director een nieuwe agent (schone context) met: dit plan, `docs/ONDERZOEK.md`, de overdracht(en) van de vorige stap(pen) en een afgebakende opdracht. Elke agent schrijft na afloop `handoff/stap-N.md`: wat gebouwd is (pakketten, publieke functies), hoe te testen (`go test ./...`), wat afwijkt of open staat, en de aanwijzingen voor de volgende stap. Daarna laat de director het werk controleren door een **aparte controle-agent** (tests draaien, de code tegen de opdracht houden) en zet hij de volgende stap uit. Contextbudget per agent: < 200k tokens. Elke stap is daarom klein en noemt precies welke bestanden de agent leest.

Regels voor alle agents: Go-code en identifiers in het Engels, alle UI-tekst in het Nederlands met diakrieten (Bubble Tea toont UTF-8), commentaar kort. Geen downloads buiten de goedgekeurde modules. `go vet` en `go test ./...` moeten slagen. De .bat niet wijzigen, behalve in stap 8.

| stap | inhoud | invoer | tests |
|---|---|---|---|
| **0** (director) ✅ | toolchain installeren, `go mod init`, afhankelijkheden ophalen, skelet + `build.sh` (test + windows-build) | – | `go build` linux + windows |
| **1** logline | parser voor beide prefixformaten → typed `Event` (Kill, Attack, Assist, FlashAssist, Suicide, BombDeath, Blinded, Connect, Enter, Disconnect, SwitchTeam, Chat, TeamWin, TeamScored, MatchStatus, WorldTrigger, FreezeStart, GameOver, LoadingMap, RoundStatsJSON (meerregelig, met een stateful assembler), Unknown); `PlayerRef{Name, UserID, SteamID3 uint32, IsBot, Side}` | ONDERZOEK §3 | fixtures `testdata/*.log` + `*.http.txt` (zelfde wedstrijd in beide formaten, zelf samengesteld uit de echte regels: 1 wedstrijd mp_maxrounds 4 met halftime, teamkill, bot, chat, restart) |
| **2** store + ingest | normalisatie, sleutels, `events.jsonl`, laden/herstel, `ImportFile/ImportDir`, HTTP-handler (geheim pad, altijd 200, ontdubbeling binnen de HTTP-stroom) | stap 1 | live+bestand dubbel inlezen = gelijk aantal; dubbele HTTP-batch; afgebroken laatste regel; idempotent opnieuw importeren |
| **3** stats | wedstrijd/ronde-afleiding, halftime, teams via spelers.ini/meerderheid, scopes, round_stats-aanvulling, handmatige uitslag; export CSV + samenvatting | 1, 2 | gouden uitvoer voor de fixture-wedstrijd (handmatig nagerekend), restart, warmup-kills tellen niet, dagscheiding 06:00 |
| **4** rcon + presets + control | RCON-client (auth, leeg type-0-pakket, multi-packet), nep-RCON-server voor tests, `presets/gen` uit de .bat, `control.SwitchMode`, `lielo_wait`, logsetup, ini lezen/schrijven (compatibel met de .bat) | .bat | nep-server: auth goed/fout, commandovolgorde stap 1 → stap 2, presets == .bat |
| **5** server (Windows) | CS2 vinden (registry + libraryfolders.vdf), server starten (zelfde argumenten als de .bat + `+log on +sv_logfile 1 +mp_logdetail 3`), firewall (netsh/PowerShell, elevated), LAN-IP's tonen; Windows-code achter build tags, de logica (vdf-parse, argumentregel) getest op Linux | .bat | vdf-fixture, argumentregel |
| **6** TUI basis | schermen: **Bediening** (alle menufuncties), **Live** (scorebord van de huidige wedstrijd: teams, score, K/D/A/ADR/HS%, rondetijdlijn), **Statistieken** (scope × speler/team, sorteerbaar), **Spelers** (Steam-ID ↔ naam ↔ team A/B toewijzen), **Instellingen** (verbinding, rol, poort, demo), **Log** (laatste RCON-uitvoer en logregels); statusbalk (RCON ok?, logstroom ok? laatste regel x s geleden) | 2–5 | model-tests met `teatest` of directe Update-aanroepen; gebruik zonder echte server tegen de nep-RCON |
| **→ mijlpaal A** | **werkende basis**: bediening + live score per wedstrijd/speler, ontdubbeld op schijf; windows-exe gebouwd | | controle-agent |
| **7** map-vote + handmatige invoer + demo | `vote` (beide soorten, timer, één stem per Steam-ID, gelijkspel), scherm **Stemming**, handmatige uitslag invoeren, demoschakelaar | 3, 4, 6 | nep-RCON + gesimuleerde chatregels via de HTTP-handler; de winnaar wordt uitgevoerd met de juiste commando's |
| **→ mijlpaal B** | map-vote | | controle-agent |
| **8** afronding | export-knoppen, kopiëren, `LEESMIJ.txt`, zip bouwen, versie-info; kleine .bat-wijziging: `+log on +sv_logfile 1 +mp_logdetail 3` bij [H], zodat er ook zonder de TUI logbestanden zijn om later in te lezen | alles | build-script maakt `cs2-tui/dist/lielolan-cs2.zip` |
| **9** onafhankelijke controle | een losse agent toetst alles aan de wensen van de gebruiker (prompt) en dit plan; rapporteert afwijkingen | alles | – |
| **10** handboek (director) | sectie + download in `page.src.html`, artifact bijwerken volgens CLAUDE.md, STATUS/OVERDRACHT bijwerken | – | node --check, headless screenshot |

Prioriteit bij tijdgebrek (LAN begint 19-12): A gaat vóór B, en B vóór 8-extra's. De .bat blijft in alle gevallen werken als terugvaloptie.

## 4. Niet geverifieerd (thuis/LAN testen; komt in de handleiding)
`logaddress_add_http` naar 127.0.0.1 op een sv_lan-server; één logbestand per map-load; `+log on` als startparameter; `status_json`-uitvoer; de notice-namen voor een defuse of een ontplofte bom; het escapen van chatberichten; het `round_stats`-blok na de laatste ronde; de weergave en kleuren van `say` in CS2; `tv_enable` zonder map-load; de demolocatie. Ook: het hele programma is hier niet op Windows gedraaid.
