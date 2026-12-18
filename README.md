# LieLoLan – LAN-toolkit

Toolkit voor de **LieLoLan**, een LAN-party van 8 oude vrienden (weekend 19–20 december 2026, twee ruimtes, iedereen op een Windows-pc met een eigen Steam-account). Het doel: spelinstellingen, vooral voor Counter-Strike 2, snel goed hebben, zonder te hoeven zoeken.

Het project bestaat uit drie delen:

| Onderdeel | Wat |
|---|---|
| **Handboek** ([artifact](https://claude.ai/artifact/83RPGR9iqYzjRQZDeujPGr), privé tot de eigenaar het deelt) | Voorbereiding, thuistest, CS2-commandobouwer en -handleiding, mapadvies, Workshop-aanraders, teamverdeler (team = ruimte), uitleg per spel (CS2, CoH2, Among Us, Rocket League, MECCHA CHAMELEON, Knight Squad 2, AoE2: DE), ook met minder spelers, en LAN-tips. |
| **`LieLoLan-CS2.bat`** | Batch/PowerShell-hybride: CS2-server starten, firewall, RCON-bediening, presets en fun-rondes. Niets installeren. De terugvaloptie. |
| **`lielolan-cs2.exe`** (CS2-TUI) | Eén programma (Go) dat hetzelfde doet als de .bat, met daarbij een live scorebord, statistieken (per ronde, wedstrijd, serie, dag en weekend), export en een mapstemming via de chat. |

![Handboeksectie CS2-tool met live statistieken](docs/screenshots/handboek-cs2-stats.png)

## Mappenstructuur

```
CLAUDE.md, OVERDRACHT.md, STATUS.md   werkafspraken, onderzoek en ontwerpkeuzes, voortgang
mise.toml                             Go 1.27 via mise
lielolan/
  page.src.html                       bron van het handboek (HTML + CSS + JS, één bestand)
  LieLoLan-CS2.bat                    de .bat-tool (ASCII, CRLF)
  index.html                          gegenereerd: page.src.html + .bat (niet met de hand bewerken)
cs2-tui/
  LEESMIJ.txt                         handleiding voor spelers (zit ook in de zip)
  PLAN.md, DIRECTOR.md                architectuur en bouwplan, werkwijze en voortgang
  docs/ONDERZOEK.md                   logformaten, cvars, stemming, demo
  handoff/stap-N.md                   overdracht per bouwstap
  src/                                Go-module lielolan/cs2tui (cmd/lielolan-cs2, cmd/fakercon, internal/...)
  build.sh, make-b64.sh               bouwen en het artifactbestand maken
  tools/screenshots/                  scripts voor de screenshots in deze README
  dist/                               build-uitvoer (niet in git)
docs/screenshots/                     screenshots voor deze README
prompts/                              de oorspronkelijke opdrachten per sessie
```

## Handleiding CS2-TUI (`lielolan-cs2.exe`)

De volledige handleiding staat in [`cs2-tui/LEESMIJ.txt`](cs2-tui/LEESMIJ.txt) en in de handboeksectie "CS2-stats (nieuw)". Hieronder de kern.

### Downloaden en starten
1. **Downloaden** via de knop *Download lielolan-cs2.zip* in het handboek (sectie "CS2-stats (nieuw)"), of zelf bouwen (zie [Voor ontwikkelaars](#voor-ontwikkelaars)). De zip bevat `lielolan-cs2.exe` en `LEESMIJ.txt`.
2. **Uitpakken** in een eigen map, het liefst naast `LieLoLan-CS2.bat`; dan delen ze `lielo-cs2.ini`.
3. **Starten**: dubbelklik op de exe en maximaliseer het venster (minstens 80 tekens breed, 120 of meer is het mooist).
4. **SmartScreen** ("Windows heeft uw pc beschermd"): *Meer info* → *Toch uitvoeren*, één keer per pc. Of vooraf: rechtsklik → Eigenschappen → "Blokkering opheffen". Blokkeert de virusscanner de exe, gebruik dan de .bat.
5. **Afsluiten** met `Q` (of Ctrl+C). De CS2-server blijft gewoon draaien.

### Eerste keer instellen (F5 Instellingen)
Alles staat in `lielo-cs2.ini` naast de exe en wordt direct opgeslagen; de gegevens komen in `lielolan-data` naast de ini.

- **Host** (de pc waar de CS2-server draait): **Rol = stats**. Start de server met `H` in F1 Bediening. Druk één keer `F` (firewall, vraagt om beheerdersrechten), zodat de anderen kunnen verbinden. Voor de logregels zelf is geen firewallregel nodig: die gaan via 127.0.0.1.
- **Elke andere pc**: **Rol = bediening**, Server = het IP van de host (de host ziet het bij `I` in F1), en het juiste RCON-wachtwoord.
- **Statistieken op een andere pc dan de host** (bijv. een laptop): daar Rol = stats, op de host Rol = bediening. Die pc heeft een firewallregel voor de luisterpoort nodig (standaard 27080): `F` op die pc, of "Privé netwerk" kiezen als Windows erom vraagt.
- **Team1 / Team2**: teamnamen (team A begint als CT), liever zonder diakrieten en emoji.

![F5 Instellingen](docs/screenshots/tui-instellingen.png)

### De vier regels voor de LAN
1. **Alleen de host gebruikt Rol = stats.** Elke andere pc: Rol = bediening, anders "steelt" die pc de live logregels.
2. **Competitive: druk na het kiezen van de map `W`** (warmup stoppen). Pas daarna tellen de rondes.
3. **Deathmatch, Arms Race en Workshop-aim leveren geen statistieken op.**
4. **Map of modus gewisseld buiten de tool** (.bat, console, in-game stemming)? Druk `L` (logsetup opnieuw). Vergeet je het, dan doet de tool het zelf na 90 s stilte (als er spelers op de server zijn).

### Schermen en toetsen
Overal: `Tab` / `Shift+Tab` of `F1`–`F7` = ander scherm, `E` = exporteren, `Q` = afsluiten. In een dialoog: pijltjes + `Enter`, `Esc` = terug, bevestigen met `J`/`Enter`, `N` = nee.

| Scherm | Wat | Belangrijkste toetsen |
|---|---|---|
| **F1 Bediening** | dezelfde letters als de .bat | `H` server starten, `F` firewall, `I` IP en wachtwoord, `1`–`4`, `6` modus → map, `5` fun-ronde, `7` Retakes, `8` Workshop-map, `O` oneven teams, `W` warmup stoppen, `P`/`U` pauze/verder, `R` herstart, `S` teams wisselen, `B` bots eruit, `A` regels opnieuw, `C` eigen commando, `L` logsetup opnieuw |
| **F2 Live** | scorebord van de lopende (of laatste) wedstrijd | – |
| **F3 Statistieken** | per wedstrijd, ronde, serie, dag, weekend | links/rechts = soort, op/neer = welke, `T` spelers/teams, `S`/`Shift+S` sorteren, `O` volgorde, `M` handmatige uitslag, `X` intrekken, `E` exporteren, `C` samenvatting kopiëren |
| **F4 Spelers** | Steam-ID's met naam en vast team | `A`/`B` vast team, `X` geen vast team, `N`/`Enter` naam, `+` toevoegen, `D` verwijderen, `1`/`2` teamnaam |
| **F5 Instellingen** | server, wachtwoord, teams, rol, demo | op/neer, `Enter` wijzigen, `L` logsetup opnieuw |
| **F6 Log** | meldingen, RCON-antwoorden, laatste logregels | `I` logbestanden opnieuw inlezen, `L` logsetup opnieuw |
| **F7 Stemming** | mapstemming via de chat | zie hieronder |

De statusbalk onderaan toont of RCON werkt, hoe vers de logstroom is, het aantal opgeslagen regels en de versie.

![F1 Bediening](docs/screenshots/tui-bediening.png)

![F2 Live-scorebord](docs/screenshots/tui-live.png)

### Mapstemming (F7)
`K` wisselt de soort:
- **a: nieuwe map in de huidige modus.** `Spatie` = optie aan/uit (2 tot 5), `M` = andere modus, `H` = terug naar huidige modus en map.
- **b: modus + map ("pakketten").** `N` = nieuw, `R` = bewerken, `X` = verwijderen. De lijst staat in `lielolan-data\stempakketten.txt`, één pakket per regel: `naam | modus (1-7) | map | extra`, bijv. `Messen op Office | 5 | cs_office | 1`.

`D` = duur (standaard 30 s), `G` of `Enter` = starten. Spelers typen `!1`, `!2`, … in de chat (de laatste stem telt). Halverwege komt de tussenstand, aan het eind de uitslag en na 5 s de wissel. Op het scherm: `+`/`-` = stem met de hand erbij/eraf, `Enter` = optie direct kiezen, `X` = afbreken. Bij gelijkspel of geen stemmen blijft de huidige map als die meedoet, anders beslist het lot.

![F7 Stemming](docs/screenshots/tui-stemming.png)

### Statistieken en export (F3)
- Wat telt: rondes met een winnaar in comp, wingman, retakes, fun-rondes en casual, vanaf `Match_Start` (comp: na `W`).
- `E` schrijft CSV-bestanden (spelers, teams, wedstrijden, rondes) en `samenvatting.txt` naar `lielolan-data\export`. `C` zet de samenvatting op het klembord, om te plakken in de groepsapp.
- `M` = handmatige uitslag voor een wedstrijd zonder logregels, bijv. `de_dust2 13 9` of `de_dust2 13 9 21:30`.
- Geen live logregels? De tool leest bij de start (en met `I` in F6) de logbestanden van een CS2-server op deze pc in. Dubbele regels uit live-stroom én bestand worden ontdubbeld; lukt dat niet, dan staat "mogelijke verdubbeling" in de statusbalk (zie LEESMIJ voor wat je dan doet).

![F3 Statistieken, heel weekend](docs/screenshots/tui-statistieken.png)

*De screenshots zijn gemaakt op Linux met de echte TUI, een nagebootste server (`cmd/fakercon`) en de testwedstrijd uit `internal/logline/testdata`; zie [`cs2-tui/tools/screenshots/`](cs2-tui/tools/screenshots/).*

## Terugvaloptie: `LieLoLan-CS2.bat`
Doet de exe het niet (SmartScreen, virusscanner, rare weergave), gebruik dan de .bat. Die gebruikt hetzelfde `lielo-cs2.ini` en dezelfde spelregels, maar houdt geen statistieken bij (de tool kan de serverlogs achteraf inlezen met `I`). Download via het handboek (als zip). Belangrijkste menutoetsen: `H` server starten, `F` firewall, `I` info, `V` verbinding instellen, `1`–`8` modi (comp 24/16, Arms Race, Deathmatch, fun-rondes, Wingman, Retakes, Workshop), `O` oneven teams, `W` warmup stoppen, `P`/`U` pauze/verder, `R` herstart, `S` teams wisselen, `B` bots eruit, `A` regels opnieuw, `C` eigen commando (met `lielo_wait N` tussen twee stappen).

## Voor ontwikkelaars
- **Go 1.27 via mise** (`mise.toml`); gebruik `mise exec -- go ...`. Modules: Bubble Tea v2, Lip Gloss v2, Bubbles v2 (`charm.land/...`).
- **Bouwen**: `cd cs2-tui && ./build.sh all` – vet, tests, `dist/lielolan-cs2.exe` (windows), `dist/lielolan-cs2-linux` en `dist/lielolan-cs2.zip` (exe + LEESMIJ). Ook `./build.sh test|windows|linux|zip`.
- **Artifactbestand**: `./make-b64.sh` zet de zip om naar `lielolan/lielolan-cs2.zip.b64` (niet in git); dat bestand komt naast `index.html` in het artifact.
- **Handboek bouwen** (`page.src.html` + `.bat` → `index.html`) en bijwerken: zie de stappen in [`CLAUDE.md`](CLAUDE.md). De presets (`RESET`, `BASE`, comp-regels, fun-rondes) staan in de .bat én in `page.src.html`; de TUI haalt ze met `go generate` uit de .bat, en een test bewaakt de synchroniteit.
- **Testen zonder server**: `cmd/fakercon` is een nep-CS2-RCON (`go run ./cmd/fakercon -port 27015 -password <wachtwoord>`, vanuit `cs2-tui/src`); elk ontvangen commando gaat naar stdout. Logregels kun je naar de logontvanger posten (formaat: `internal/logline/testdata/match1.http.txt`), of inlezen met `--import <map>`. Handig: `--headless` en `--print-stats`.
- **Screenshots opnieuw maken**: `python3 cs2-tui/tools/screenshots/capture.py --work <tijdelijke map> --out docs/screenshots`.
- **Documentatie**: [`cs2-tui/PLAN.md`](cs2-tui/PLAN.md) (architectuur, ontdubbeling, bouwplan), [`cs2-tui/DIRECTOR.md`](cs2-tui/DIRECTOR.md) (werkwijze en voortgang), [`cs2-tui/docs/ONDERZOEK.md`](cs2-tui/docs/ONDERZOEK.md) (logformaten, cvars, stemming), [`cs2-tui/handoff/`](cs2-tui/handoff/) (overdracht per stap), [`OVERDRACHT.md`](OVERDRACHT.md) en [`STATUS.md`](STATUS.md).

## Pakket en releases
Eén downloadpakket voor de LAN: `dist/LieLoLan-<versie>.zip` met de map `LieLoLan/` (`lielolan-cs2.exe`, `LieLoLan-CS2.bat`, `Handboek.html` = het handboek offline, en `LEESMIJ.txt` = snel starten, de vier regels, handleiding van beide tools en de thuistest).

- **Bouwen**: `release/build-release.sh v2026.12.19` (zonder versie: `v<datum van vandaag>`). Het script draait `cs2-tui/build.sh all` met die versie (vet, tests, exe), bouwt `lielolan/index.html` met `lielolan/build-page.py` (incl. `node --check`), stelt de map samen en controleert .bat (ASCII + CRLF), LEESMIJ (UTF-8 met BOM + CRLF), de versie in de exe en de zip-inhoud. Uitvoer: `dist/LieLoLan-<versie>.zip` en `dist/NOTES-<versie>.md` (niet in git).
- **Bronnen**: `release/LEESMIJ.txt` en `release/NOTES-template.md` (`@@VERSIE@@` wordt ingevuld).
- **Publiceren**: `release/build-release.sh v2026.12.19 --publish` bouwt en maakt daarna met `gh release create` een GitHub-release met de zip en de release-notes.
- Offline werken de downloadknoppen van het handboek niet (geen claude.ai-runtime); de pagina meldt dan "Download niet beschikbaar hier" en de rest werkt gewoon. De tools zitten al in het pakket.

## Status en beperkingen
- De TUI is af (stap 0–10) en getest op **Linux** tegen een nagebootste server. **Niets is op Windows of tegen een echte CS2-server gedraaid**, en ook de .bat is nooit op echte Windows/CS2 gedraaid.
- **Thuistest verplicht** vóór de LAN (ca. 30 minuten, 12 punten): zie "THUISTEST" in [`cs2-tui/LEESMIJ.txt`](cs2-tui/LEESMIJ.txt). Vooral dubbel tellen (punt 4) en de logstroom (punt 2) zijn cruciaal.
- Belangrijkste "test thuis"-punten:
  - weergave in het Windows-consolevenster (kaders, kleuren, F-toetsen, Shift+Tab, plakken);
  - server starten (`H`) en firewall (`F`) vanuit de tool;
  - of de CS2-server de live logregels naar de tool stuurt (`logaddress_add_http` naar 127.0.0.1 met `sv_lan 1`);
  - dubbel tellen als tijdstempels of tekst van bestand en live-stroom verschillen;
  - of CS2 na Game Over/herstart weer `Match_Start` logt; de logstroom na een wissel buiten de tool;
  - chatberichten (`say`) met `:` en `'`; kopiëren naar het klembord; demo's (standaard uit).
- Op de LAN geldt: lukt iets niet, val dan terug op `LieLoLan-CS2.bat`.
