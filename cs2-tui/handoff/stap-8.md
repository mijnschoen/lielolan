# Stap 8 – afronding  (18-12-2026, bouwagent stap 8)

## Gebouwd
- **A. Herstel stap 7 (moet)** – `internal/stats/manual.go`: `Manual.Entry` (sleutel `n="..."` in `LIELO_MANUAL result`, alleen geschreven als niet leeg), `(Manual).ResultID(t) string` (= `map@tijd`, plus `#n` als er een token is) en `NewEntryToken() string` (UnixNano base 36 + procesteller). `build.go` `addManual` gebruikt `ResultID`. `ui/live.go` `AddManualResult` geeft elke invoer een nieuw token. Gevolg: intrekken + opnieuw invoeren met dezelfde map en tijd werkt; twee echte uitslagen op dezelfde map/minuut hebben elk een eigen ID. Oude regels zonder `n` houden hun oude ID (`map@tijd`), dus al opgeslagen cancel-regels blijven gelden.
- **A (mag)** – `vote/runner.go`: mislukt de stemwissel, dan `say Wissel mislukt, de host regelt het.`
- **B** – `server/start.go`: `ErrBadPassword`; `StartServer` weigert een wachtwoord met `"`, `;` of regeleinde (zelfde regel als de UI). `server/firewall.go`: `Get-NetConnectionProfile -ErrorAction SilentlyContinue | Set-NetConnectionProfile ...`; `psQuote` verdubbelt ook U+2018–U+201B.
- **C. .bat** (`lielolan/LieLoLan-CS2.bat`, ASCII + CRLF gecontroleerd): [H] start nu met `+log on +sv_logfile 1 +mp_logdetail 3`; ini lezen met `Get-Content -Encoding UTF8`, schrijven met `Set-Content -Encoding UTF8` (PS 5.1: met BOM); firewall [F] ook met `Get-NetConnectionProfile -ErrorAction SilentlyContinue`. `internal/config` negeerde een BOM al (`Parse`); test `TestLoadBOM` toegevoegd (BOM + `Zoë's`/`Café`, Format schrijft zonder BOM). `go generate ./...` gaf geen wijziging in `presets_gen.go`; presets-synctest groen. `lielolan/index.html` opnieuw gebouwd volgens CLAUDE.md stap 2; `node --check` op het hoofdscript ok. **Artifact niet bijgewerkt** (stap 10).
- **D. TUI** – `ui/clip.go` (`Version`, `ErrNoClipboard`, `clipInput` = UTF-16LE met BOM, `(*App).CopySummary()`), `clip_windows.go` (stdin naar `clip.exe`, CRLF), `clip_other.go` (melding "niet beschikbaar"). F3 Statistieken: **C** = samenvatting kopiëren; onder de tabel (ook als er nog niets is) staat zichtbaar "E = exporteren (CSV + samenvatting.txt naar <datamap>\export)   C = samenvatting kopiëren (klembord)". Versie: `--version` toont `lielolan-cs2 <versie>`; statusbalk eindigt met `versie <v>` als het past; Info (I) heeft de regel "Versie van lielolan-cs2: <v>". `main` zet `ui.Version`.
- **E** – `cs2-tui/LEESMIJ.txt` (UTF-8 met BOM, CRLF): wat, starten + SmartScreen, eerste keer instellen (ini, rol stats/bediening, host vs andere pc, firewall F), schermen en toetsen, stemming + pakketbestand, statistieken/export/kopiëren/handmatige uitslag, "test thuis", thuistest tegen een echte CS2-server, .bat als terugval.
- **F** – `build.sh`: doel `zip` (ook in `all`; bouwt de exe opnieuw) maakt `dist/lielolan-cs2.zip` (lielolan-cs2.exe + LEESMIJ.txt, python3 zipfile). Versie = `<jjjjmmdd>-<git describe --always --dirty>` (of `VERSION=...` van buiten).

## Testen
- `cd cs2-tui && ./build.sh all` slaagt (vet, tests, exe 10,1 MB, zip 4,1 MB). `go test -race -count=1 ./...` groen; `GOOS=windows go vet ./...` ok.
- Nieuw: `stats.TestManualCorrection` (oud ID blijft werken; intrekken + opnieuw invoeren zelfde map/tijd zichtbaar; tweelingen; rondreis `n=`), `ui.TestManualResult` uitgebreid (correctie via het scherm), `vote.TestRunnerSwitchFailedSays`, `server.TestPSQuote`, wachtwoordcheck in `TestStartArgs`, firewallregel in `TestFirewallScript`, `config.TestLoadBOM`, `ui.TestClipInput`, `ui.TestCopyAndExportVisible`.

## Beslissingen en afwijkingen
- Token per invoer i.p.v. score in het ID: ook twee identieke uitslagen (zelfde map, minuut en score) zijn apart in te trekken. Een opnieuw opgeslagen identieke invoer is daardoor niet meer idempotent (elke invoer is nieuw; bewust).
- Wachtwoord: spaties blijven toegestaan (zoals de UI); alleen `"`, `;` en regeleinden geweigerd.
- Kopiëren alleen via `clip.exe` (geen PowerShell-terugval); faalt het, dan staat de fout in de flash/Log.
- Versie in de statusbalk alleen als de regel nog in de vensterbreedte past.

## Niet geverifieerd / aannames (test thuis)
- `clip.exe` met UTF-16LE + BOM op stdin (emoji/diakrieten) – niet op Windows gedraaid.
- .bat: `Get-Content -Encoding UTF8` op een oude ASCII-ini en het BOM-schrijven in PS 5.1; de .bat zelf leest zijn eigen BOM-ini ook goed (Get-Content met UTF8 slaat de BOM over) – niet gedraaid.
- [H] met `+log on` als startparameter (PLAN §4).

## Open punten
- Stap 10: zip als download in het handboek; LEESMIJ-tekst kan ook in de pagina.
- Stap-7 mag-punten 2 (`say "..."` met aanhalingstekens), 3, 4, 6 niet gedaan.
- DIRECTOR.md voortgangstabel niet bijgewerkt (buiten mijn grenzen).

## Controle
Controle-agent stap 8, 18-12-2026, op commit d58060d. Er is geen code gewijzigd.

**Uitgevoerd**
- `./build.sh all` slaagt (vet, tests, exe 10,1 MB, zip 4,1 MB, versie `20261218-d58060d`). `go test -race -count=1 ./...` is volledig groen.
- Zip bevat precies `lielolan-cs2.exe` en `LEESMIJ.txt`. De LEESMIJ in de zip is byte-gelijk aan de bron: UTF-8 met BOM, geen losse LF (alles CRLF) en de diakrieten kloppen.
- `.bat`: alleen ASCII, 0 losse LF, 0 losse CR, eindigt op CRLF. Het python-blok uit CLAUDE.md is in een tijdelijke map opnieuw gedraaid: `index.html` en `.bat` zijn byte-voor-byte gelijk aan de repo. `node --check` op het hoofdscript (het enige `<script>`-blok dat met `{` begint) is ok.
- De .bat-diff is regel voor regel nagelopen (4 regels):
  - `Get-Content -LiteralPath $Ini -Encoding UTF8` en `Set-Content -LiteralPath $Ini -Encoding UTF8` zijn geldige PS 5.1-syntaxis. Bij het lezen haalt Get-Content (StreamReader) de BOM weg, dus de eerste regel komt binnen als `Server=...`, zonder U+FEFF. Ter vergelijking: zou de BOM wél in de regel blijven staan, dan matcht `^\s*(\w+)` de regel helemaal niet (U+FEFF is geen `\s` en geen `\w`). Er zou dan geen sleutel "﻿Server" ontstaan; de eerste regel zou alleen stil worden overgeslagen. Dat risico is er dus niet.
  - Oude ASCII-ini's en ini's van de TUI (UTF-8 zonder BOM) worden goed gelezen. `config.Parse` negeert de BOM (`TestLoadBOM`).
  - RCON gebruikt al `UTF8.GetBytes`, dus teamnamen met diakrieten gaan heel naar de server. Vóór stap 8 maakte `-Encoding ASCII` er `?` van; dat is nu opgelost.
  - [H]: `+log on +sv_logfile 1 +mp_logdetail 3` staat aan het eind van de bestaande `$argLine`-string, binnen de dubbele aanhalingstekens. Er is geen nieuwe quoting nodig en `Start-Process -ArgumentList $argLine` is ongewijzigd. De cvars staan in docs/ONDERZOEK.md.
  - [F]: `-ErrorAction SilentlyContinue` staat bij `Get-NetConnectionProfile` (vóór de pipe), binnen de dubbel-gequote `$ps`. Er staan geen `$`-variabelen of aanhalingstekens in die PowerShell expandeert of die botsen. De opdracht wordt als `-EncodedCommand` (UTF-16LE base64) doorgegeven, dus zonder escapingproblemen.
- Go-diff:
  - **Handmatige uitslag:** oude regels zonder `n` houden hun ID `map@tijd`, dus bestaande cancel-regels blijven werken (`TestManualCorrection`). Het token is base36 en bevat alleen tekens `[0-9a-z]`.
  - **Klembord:** `clip.exe` krijgt de tekst via stdin (`exec.Command` zonder shell, dus geen escaping), als UTF-16LE met BOM en CRLF. De actie loopt via `m.run` (een tea.Cmd), dus blokkeert de UI niet. `Rebuild` is beveiligd met `buildMu`/`mu`. De C-toets staat alleen in `statsKey`; de C (eigen commando) in Bediening wordt niet geraakt.
  - **Wachtwoord:** de check (`"`, `;`, CR/LF) en `psQuote` (U+2018–U+201B) zijn correct.
- LEESMIJ is vergeleken met de code (`model.go`, `votescreen.go`, `views.go`). Alle genoemde toetsen en schermnamen bestaan: Bediening (H F I V 1–8 O W P U R S B A C L), Statistieken (T S/Shift+S O M X C), Spelers (A B X N/Enter + D 1/2), Instellingen (L), Log (I L), Stemming (K, spatie, M H N R X D G/Enter, + - Enter X), dialoog (J/Y/Enter, N, Esc), statusbalk "RCON: ok"/"Logstroom: laatste regel …". `stempakketten.txt` en "Wissel mislukt, de host regelt het." staan ook in de code.

**Bevindingen**
- *Blokkerend:* geen.
- *Moet:* geen.
- *Mag:*
  1. Een ini die met de hand in ANSI/cp1252 is opgeslagen (oud Kladblok) met é erin leest de .bat nu als U+FFFD. Dat is zeldzaam: Kladblok slaat sinds Win10 1903 standaard op als UTF-8. Hooguit een zin in de LEESMIJ.
  2. `Save-Cfg` van de .bat herschrijft alleen `sleutel=waarde`-regels. Commentaar of lege regels die de TUI in de ini zet, verdwijnen na [V]/[H] in de .bat. Dat was al zo en is onschadelijk: de sleutels van de TUI blijven staan.
  3. Of `clip.exe` een BOM op stdin als Unicode herkent (en de BOM zelf niet meeplakt), is niet op Windows getest. Dit staat al bij "test thuis" en in stap 7 van de thuistest.
  4. Of `+log on` als startparameter werkt, blijft "test thuis". De TUI stuurt de logsetup toch via RCON; de .bat zonder TUI is hier afhankelijk van.
