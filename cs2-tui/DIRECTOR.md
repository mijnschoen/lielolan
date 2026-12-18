# Director: werkwijze en voortgang van de bouw

De hoofdsessie is de **director**. Hij programmeert zelf niet, maar zet per stap een bouwagent met een schone context aan het werk (Agent-tool, `general-purpose`). Daarna laat hij het werk controleren door een aparte controle-agent, werkt hij de voortgang hieronder bij en gaat hij door naar de volgende stap. Architectuur en stappen: `PLAN.md`. Onderzoek: `docs/ONDERZOEK.md`.

## Contextbewaking (wens gebruiker)
- Doel: de director blijft onder ~200k tokens, met een harde grens van ~300k. Bouwagents en controle-agents blijven elk onder ~200k.
- De director leest **geen** broncode of testuitvoer zelf. Hij leest alleen de overdrachten (`handoff/stap-N.md`, kort) en de eindrapporten van de agents.
- Na elke stap:
  1. Werk de voortgangstabel bij (inclusief `subagent_tokens` uit het Agent-resultaat).
  2. Werk `STATUS.md` in de projectroot bij.
  3. Meld de gebruiker in 3–5 regels: stap klaar, testresultaat, tokens van de agent, wat de volgende stap is.
  4. Vraag de gebruiker na mijlpaal A, of eerder als de director veel heeft moeten lezen, om `/context` te controleren. Wordt de director te groot, dan stopt hij na een afgeronde stap. Alle staat staat dan in dit bestand en in de overdrachten, en een nieuwe sessie kan met dezelfde startprompt verder.
- Krijgt een agent zijn taak niet af binnen zijn budget, dan schrijft hij toch een overdracht met wat af is en wat niet. De director splitst de rest in een nieuwe opdracht.

## Git
Bouwagents committen lokaal (niet pushen). De director pusht naar `origin` (privé repo `mijnschoen/lielolan`) na elke stap die de controle heeft doorstaan.

## Opdracht aan een bouwagent (sjabloon)
```
Je bent bouwagent voor stap N van de LieLoLan CS2-TUI (Go). Werk zelfstandig; vraag niets terug.
Lees eerst: /home/msc/Projects/check_specs_for_lan/CLAUDE.md, cs2-tui/PLAN.md (§1, §3 en de rij van stap N),
cs2-tui/docs/ONDERZOEK.md <alleen de genoemde §>, en de overdrachten cs2-tui/handoff/stap-<deps>.md.
Code: cs2-tui/src (module lielolan/cs2tui). Go via `mise exec -- go ...` (zie mise.toml). Testen: `cd cs2-tui && ./build.sh test`.
Opdracht: <afgebakende opdracht uit de lijst hieronder>.
Grenzen: alleen de pakketten <...> wijzigen; geen nieuwe modules downloaden (toegestaan: de standaardbibliotheek
en wat al in go.mod staat); de .bat en lielolan/ niet wijzigen (behalve als de opdracht dat zegt); UI-tekst in het
Nederlands met diakrieten, code/identifiers in het Engels.
Klaar = `./build.sh all` slaagt (vet + tests + windows-exe) en je hebt cs2-tui/handoff/stap-N.md geschreven volgens
het sjabloon in cs2-tui/DIRECTOR.md. Commit daarna in git: `git add -A && git commit -m "stap N: <samenvatting>"`
(vanuit de projectroot; niet pushen). Houd je context klein: lees alleen wat je nodig hebt, lees grote bestanden in delen.
Je eindrapport aan de director: max. 15 regels (wat af is, testresultaat, afwijkingen, open punten).
```

## Sjabloon overdracht (`handoff/stap-N.md`)
```
# Stap N – <titel>  (datum, agent)
## Gebouwd
- pakket/bestand: wat het doet; belangrijkste publieke types/functies met signatuur
## Testen
- commando's, aantal tests, welke fixtures (paden)
## Beslissingen en afwijkingen van PLAN.md
## Niet geverifieerd / aannames
## Open punten en aanwijzingen voor de volgende stap
```

## Opdracht aan een controle-agent (sjabloon)
```
Je bent controle-agent voor stap N. Wijzig geen code (alleen een rapport). Lees PLAN.md (stap N), handoff/stap-N.md
en de code in de genoemde pakketten. Draai `cd cs2-tui && ./build.sh all`. Controleer: doet de code wat de opdracht
vraagt; dekken de tests de eisen (in het bijzonder de ontdubbeling en de idempotentie); zitten er fouten in de randgevallen;
klopt de overdracht met de code. Schrijf de bevindingen onder "## Controle" onderaan handoff/stap-N.md
(ernst: blokkerend / moet / mag). Eindrapport max. 10 regels.
```
Zijn er blokkerende bevindingen, dan zet de director een herstel-agent aan het werk met alleen die bevindingen als opdracht, en daarna opnieuw een korte controle.

## Stapopdrachten (afgebakend)
**Stap 1 – logline** (pakket `internal/logline`; ONDERZOEK §3, §4)
Parser voor beide prefixformaten (bestand `L MM/DD/YYYY - HH:MM:SS: ` en HTTP `MM/DD/YYYY - HH:MM:SS.mmm - `).
- `ParseLine(raw string) (Line, bool)`. `Line{Time time.Time (lokaal, met ms indien aanwezig), Text string (zonder prefix), Event}`.
- Event-typen volgens PLAN.md §3, stap 1, met `PlayerRef`. Zet de SteamID3 om naar uint32. Kant: CT/T/Spectator/Unassigned/"".
- Een stateful `RoundStatsAssembler` voor de meerregelige JSON (parse op de kolomnamen in "fields", tolereer floats).
- Onbekende regels → `Unknown` (nooit een fout).
- Fixtures in `internal/logline/testdata/`: `match1.log` (bestandsformaat) en `match1.http.txt` (dezelfde regels in HTTP-formaat, als 3 POST-bodies, gescheiden door een regel `--- POST ---`). Inhoud: een warmup met een kill, Match_Start op de_inferno, mp_maxrounds 4 met halftime na ronde 2 (switch-regels), 2v2 + 1 bot, kills/headshots/assists/attacks (incl. overkill-schade), een teamkill, een zelfmoord, chat met `!1`/`!2`, round_stats-blokken bij elke Freeze period, en Game Over. Daarna een `Restart_Round` plus een tweede, afgebroken wedstrijd. Voeg ook een `README.md` in testdata toe met de verwachte totalen per speler; die gebruikt stap 3 als gouden uitvoer.

**Stap 2 – store + ingest** (pakketten `internal/store`, `internal/ingest`; PLAN §1 "Gegevensstroom")
Normalisatie en sleutels exact zoals in PLAN §1, punten 1–5.
- `store.Open(dir)`, `Append(lines []RawLine) (added int)`, `All()`.
- Herstel bij een afgebroken laatste regel. `fsync` per batch. Thread-safe.
- `ingest.ImportFile/ImportDir`: bestanden gesorteerd op naam; ook `.log`-bestanden die nog groeien.
- `ingest.HTTPHandler(secret)`: pad `/log/<secret>`, altijd 200, ontdubbeling binnen de HTTP-stroom, een callback/kanaal voor nieuwe regels.
- Tests (verplicht): HTTP en daarna het bestand inlezen geeft hetzelfde aantal als alleen het bestand; andersom ook; dezelfde POST twee keer; twee keer opnieuw importeren; twee identieke regels in dezelfde seconde blijven er twee; afgebroken laatste regel.

**Stap 3 – stats + export** (pakketten `internal/stats`, `internal/export`; PLAN §1 "Afleiding", "Export")
- `stats.Build(lines, players PlayerDirectory, opts) *Model` met wedstrijden → rondes → per-speler-records.
- Queries per scope (ronde, wedstrijd, serie, dag (06:00–06:00), weekend) × speler/team.
- Teams volgens PLAN.md. Handmatige uitslag (`LIELO_MANUAL`-regel; formaat zelf vastleggen).
- `export`: CSV's en `samenvatting.txt`.
- Gouden tests tegen `logline/testdata/README.md`; ook: warmup telt niet, de afgebroken wedstrijd telt niet, halftime, een teamkill.

**Stap 4 – rcon + presets + control + config** (pakketten `internal/rcon`, `internal/presets`, `internal/control`, `internal/config`)
- RCON-client zoals in de .bat, plus `rcon/rcontest`: een nep-server die commando's vastlegt en antwoorden kan scripten.
- `presets/gen`: parse `$Reset`, `$Base`, `$AntiGhost`, `$Uneven`, `$Fun`, `$Workshop`, de maplijsten, en de bodies van `Get-CompRules`/`Get-WingRules`/`Get-RetakeRules` (de PowerShell-interpolatie omzetten naar Go-functies met parameters) uit `../../lielolan/LieLoLan-CS2.bat`. Voeg `//go:generate` toe, plus een test die faalt als het gegenereerde bestand niet meer overeenkomt met de .bat.
- `control`: alle menu-acties van de .bat als functies (SwitchMode stap 1 → wachten (status-poll) → stap 2, inclusief logsetup, `lielo_wait`, de A-herhaling met Extra).
- `config`: `lielo-cs2.ini`, compatibel met de .bat (sleutels Server, Port, Password, Team1, Team2), plus nieuwe sleutels (Role, ListenPort, ListenHost, Secret, Demo, DataDir).

**Stap 5 – server (Windows)** (pakket `internal/server`)
Zie PLAN-rij 5. Windows-specifieke code in `*_windows.go`, stubs in `*_other.go`. `server.StartArgs(cfg)` is testbaar. De firewallregel voor zowel cs2.exe als de luisterpoort van de tool loopt via een elevated PowerShell, zoals in de .bat.

**Stap 6 – TUI basis** (pakket `internal/ui`, `cmd/lielolan-cs2`)
Schermen volgens PLAN-rij 6. Gebruik Bubble Tea **v2** (`charm.land/bubbletea/v2`: `View() tea.View`, `tea.NewView`, `tea.KeyPressMsg`), Lip Gloss v2 en Bubbles v2 (tabel, tekstinvoer, lijst). Volg de huisstijl van het handboek: kobaltblauw `#2340d8`, accent `#ff5a36`. Bij de start: config laden, store openen, de HTTP-listener starten (als Role=stats), de logsetup via RCON sturen, en de stats elke seconde opnieuw opbouwen als er nieuwe regels zijn. Langlopende RCON-acties lopen in een `tea.Cmd`, nooit blokkerend. Test de Update-logica zonder terminal.

**Mijlpaal A**: controle-agent + een korte end-to-end-test: de linux-build tegen de nep-RCON, met fixtures via HTTP gepost, levert het juiste scorebord.

**Stap 7 – vote + handmatig + demo** (PLAN §1 "Map-vote", "Demo"; `internal/vote`, uitbreiding van `ui`).
**Stap 8 – afronding**: zie PLAN-rij 8; plus open 'mag'-punten uit controles: .bat ini lezen/schrijven met `-Encoding UTF8` (diakrieten in teamnamen), server: wachtwoord met `"`/`;` weigeren, `Get-NetConnectionProfile -ErrorAction SilentlyContinue`, psQuote ook U+2018–U+201B; daarbij de .bat-wijziging bij [H] en een rebuild van `lielolan/index.html` volgens CLAUDE.md.
**Stap 9 – onafhankelijke controle**: een agent zonder voorkennis toetst het geheel aan `prompts/2-tui-statistieken.md` en PLAN.md en schrijft `handoff/stap-9-review.md`.
**Stap 10 – handboek** (director zelf of een agent): download + handleiding in `page.src.html`, het artifact bijwerken volgens CLAUDE.md (zip als base64-databestand naast index.html), STATUS/OVERDRACHT bijwerken.

## Voortgang
| stap | status | agent-tokens | controle | opmerking |
|---|---|---|---|---|
| 0 setup | ✅ 18-12 | – (director) | build linux+windows ok | Go 1.27.5 (mise), bubbletea v2.4.1, lipgloss v2.1.1, bubbles v2.2.2; exe 4,6 MB |
| 1 logline | ✅ 18-12 | 118k bouw + 93k controle + herstel | ok, 0 blokkerend; 1 moet (chat-spoofing) → herstel-agent | 15 tests; gouden totalen nagerekend in Python |
| 2 store+ingest | ✅ 18-12 | 81k bouw + 76k controle + herstel | ok, 0 blokkerend; 1 moet (schrijffout) + 2 mag → herstel-agent | ontdubbeling extra nagelopen (200 random POST-reeksen, herstart tool) |
| 3 stats+export | ✅ 18-12 | 184k bouw + 108k controle + herstel | ok; 2 moet (halftime+ini, cache-race) + 2 mag hersteld | 18+ tests; 101k regels < 0,7 s |
| 4 rcon+presets+control+config | ✅ 18-12 | 151k bouw + 102k controle + 64k herstel | ok; 2 moet (rcon-id, blokkerend Close) hersteld | 27+ tests; sync-test .bat bewezen; gemerged in main |
| 5 server | ✅ 18-12 | 103k bouw + 68k controle | ok; moet go.mod tidy (director gedaan) | gemerged in main; Windows-delen test thuis |
| 6 TUI basis | ✅ 18-12 | 181k bouw | ok, 0 blokkerend; 3 moet (logsetup na instellingwijziging, lockbestand datamap, teamnamen uit één bron) → herstel na stap 7 | exe 9,9 MB; eigen lijst/invoer (bubbles niet in go.mod) |
| A mijlpaal | ✅ 18-12 | controle+e2e (zie stap-6.md) | e2e echte linux-binary + fakercon: gouden totalen, 222 regels, herstart+import idempotent, TUI rendert | `cmd/fakercon` toegevoegd |
| 7 vote+handmatig+demo | ✅ 18-12 | 176k bouw | ok, 0 blokkerend; 1 moet (handmatige uitslag corrigeren) → herstel | stemming F7, M/X handmatig, demo (test thuis) |
| B mijlpaal | ✅ 18-12 | controle+e2e (zie stap-7.md) | e2e tegen fakercon (serverklok −27 u): telling, say, wissel+demo, ErrActive/ErrBusy | |
| 8 afronding | ✅ 18-12 | 125k bouw + controle | ok, 0 blokkerend, 0 moet, 4 mag | .bat: +log bij [H], ini UTF-8; zip in dist/; herstel stap-7-moet; index.html herbouwd (artifact nog niet) |
| 9 review | ✅ 18-12 | 132k review + 192k herstel + controle | R1 (stille verdubbeling) + R2–R5 hersteld; controle herstel: 0 blokkerend | kruisbron-vangnet ±2 s, streamwatch, rol-default; thuistest punt 4 blijft verplicht |
| 10 handboek | ✅ 18-12 | 109k bouw | artifact bijgewerkt (versie 1797608253-c221), downloads-capability aanwezig | downloadknop in artifact nog door gebruiker te testen |

Parallel mogelijk: stap 4 en 5 zijn onafhankelijk van 1–3 en kunnen tegelijk met stap 1–3 lopen (andere pakketten). Laat in dat geval geen twee agents tegelijk committen, maar commit na afloop zelf, of geef elke agent een eigen worktree.
