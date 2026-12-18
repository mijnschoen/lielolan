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
