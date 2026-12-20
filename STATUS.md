# Status (bijgewerkt 18-12-2026, sessie 3)

## Af
- [x] Onderzoek naar alle 7 spellen (zie OVERDRACHT.md)
- [x] Handboek-artifact (https://claude.ai/artifact/83RPGR9iqYzjRQZDeujPGr):
  - overzicht
  - voorbereiding
  - CS2-commandobouwer
  - CS2-handleiding
  - teamverdeler
  - een sectie per spel
  - LAN-tips
  - bronnen
- [x] `LieLoLan-CS2.bat`: server starten (H), firewall (F), RCON-bediening, presets, fun-rondes, plakken met `lielo_wait`
- [x] Zip-download via de `downloads`-capability; JS-logica getest met een nep-DOM in node

## Bekende beperkingen
- `LieLoLan-CS2.bat` is **nooit gedraaid op echte Windows/CS2** (geen pwsh hier). De gebruiker moet thuis testen.
- Browserextensie was niet verbonden; de pagina is met lokale headless Chromium bekeken (1280 en 400 px) en alle presets zijn daarin automatisch doorgeklikt.
- Niet getest op echte server: einde wedstrijd (`mp_match_end_restart`), `cash_team_bonus_shorthanded`, bot-aanvulling (`bot_quota_mode fill`), Retakes met 8, Retakes in combinatie met `mp_autoteambalance 0`/`mp_limitteams 0` uit BASE, Workshop-download door clients.

## Af in sessie 2 (18-12-2026)
- Anti-ghosting-cvars + huisregels; einde-wedstrijd-standaard (zie OVERDRACHT.md); thuistest (pagina + LEESMIJ.txt); Met minder spelers (+ presets 4v3 bot/geld, Wingman, Retakes; tool [6] [7] [O]); teamverdeler "Team = ruimte" + LAN-tips; mapadvies CS2/CoH2 + ban/pick, aanraders bovenaan in dropdown en tool; Workshop-aanraders (sectie, dropdown, tool [8]).

## Open (verzoek gebruiker 18-12-2026)
1. [x] **Anti-ghosting**: `sv_deadtalk 1` → 0 en verdere cvars (zie OVERDRACHT.md). Bijwerken in .bat én page.src.html, plus een uitlegblok in het handboek.
2. [x] **Mapadvies per spelmodus**: CS2 (per modus: 4v4 comp, casual/fun, DM, Arms Race, Wingman/Retakes, Workshop) en CoH2 (1v1 t/m 4v4, tegen AI vs PvP). Eventueel ook kort voor AoE2.
3. [x] **Sectie "Met minder spelers"**: als iemand even weg is of niet meedoet. CS2 Wingman (≤4), Retakes (≤7), 3v4 met handicap, Among Us met 1 impostor, RL 3v3/2v2, CoH2/AoE2 met AI-aanvulling, KS2 met bots, Meccha (2+).
4. [x] **Twee ruimtes**: verwerken in de teamverdeler (optie: team = ruimte / vaste teams) en in de LAN-tips.
5. [x] **TUI-versie van de CS2-tool met live statistieken**: per ronde, per wedstrijd (map; correcte term: een *match/wedstrijd* van rondes met een *halftime*-rollenwissel; meerdere maps = een *serie*), over meerdere wedstrijden, per dag en over het hele weekend.
6. [x] Na 5: de TUI opnemen in het handboek (download + uitleg). Stand: sectie `#cs2-stats` "CS2-tool met live statistieken (nieuw)" + download `lielolan-cs2.zip` (stap 10); bijwerken van het artifact door de director.
7. [x] **Map-vote via de tool** (sessie 2): twee soorten stemming starten: (a) een nieuwe map binnen de huidige spelmodus, (b) een andere spelmodus + map. Zie OVERDRACHT.md.
8. [x] **Statistieken uit serverlogs** als terugvaloptie (en mogelijk de hoofdbron), met **ontdubbeling** als live data en logdata allebei worden ingelezen. Demo-opname (GOTV) alleen als optie die standaard uit staat.
9. [x] **Workshop-aanraders** (sessie 1): een sectie met aanbevolen CS2 Workshop-maps voor 8 spelers (4v4 met vaste teams + fun), op basis van communitybronnen, met gecontroleerde ID's, modus en cvars, en of de map werkt zonder plug-ins. Ook als keuzes in de commandobouwer.

## Sessie 3 (18-12-2026): CS2-TUI, punten 5–8
- [x] Onderzoek logs/HTTP/vote/demo/RCON → `cs2-tui/docs/ONDERZOEK.md` (cvars gecontroleerd in de dump, commit 980913a van 17-12-2026)
- [x] Architectuur + technologiekeuze (Go + Bubble Tea v2, één exe) + bouwplan in 10 stappen → `cs2-tui/PLAN.md`; **akkoord gebruiker** 18-12-2026 (ook voor Go via mise en de Charm-modules)
- [x] Stap 0: Go 1.27.5 via mise, module + skelet, `cs2-tui/build.sh`, windows-exe bouwt; git-repo + privé GitHub-repo
- [x] Stap 1–10: bouwen als director volgens `cs2-tui/DIRECTOR.md` (voortgangstabel daar is leidend)

## Sessie 4 (18-12-2026): bouw CS2-TUI
- [x] Stap 1–6 gebouwd, gecontroleerd en hersteld; **mijlpaal A gehaald** (e2e met echte linux-binary tegen `cmd/fakercon`: gouden totalen, ontdubbeling, herstart). Niets op Windows gedraaid.
- [ ] Herstel 3 moet-punten stap 6; stap 7 (map-vote, mijlpaal B) loopt; daarna 8–10.
- Prioriteit (LAN begint 19-12): mijlpaal A (bediening + score per wedstrijd/speler, ontdubbeld op schijf) → B (map-vote) → rest. De .bat blijft de terugvaloptie.

## Stand CS2-TUI na stap 10 (18-12-2026)
- [x] Punt 5: `lielolan-cs2.exe` (Go, één exe): bediening zoals de .bat, live scorebord, statistieken per ronde/wedstrijd/serie/dag/weekend, export (CSV + samenvatting), klembord. DM en Arms Race geven geen statistieken.
- [x] Punt 7: chatstemming (F7), soort a (map) en b (modus + map, pakketten).
- [x] Punt 8: logbestanden inlezen (bij start en met I) met ontdubbeling live + bestand; demo optioneel, standaard uit.
- [x] Punt 6: handboeksectie + download (stap 10).
- **Niets hiervan is op Windows of tegen een echte CS2-server gedraaid.** De host moet de thuistest (12 punten, LEESMIJ) doen; vooral dubbel tellen (punt 4) en de logstroom (punt 2). De .bat blijft de terugvaloptie.

## v0.1.1 (20-12-2026): mapwissel hersteld
- Oorzaak (serverlog van de host): CS2 voert van een RCON-regel maar 511 tekens uit. Stap 1 (reset + modus + `changelevel`/`host_workshop_map`) en de meeste regels (stap 2) waren langer; de mapwissel aan het eind viel stil weg. `Unknown command 'sv'`/`'cash_t'` waren de afgekapte resten.
- Oplossing: `rcon.Exec` en `Invoke-Rcon` (.bat) splitsen lange regels op `;` (buiten aanhalingstekens) in delen van max. 480 tekens. `rcontest` kapt nu af op 511 zoals de echte server. Handboek: console-/rcon-regels in genummerde delen.
- Nog thuis/op de LAN testen: wissel naar gewone map, Workshop-map en via de stemming.
