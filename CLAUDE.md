# LieLoLan – LAN-party toolkit

Project voor de **LieLoLan**: een LAN-party van 8 oude vrienden (weekend 19–20 december 2026). Doel: een handboek + tooling zodat spelinstellingen (vooral CS2) snel en zonder zoekwerk goed staan.

Lees bij start ook `OVERDRACHT.md` (onderzoeksresultaten, ontwerpbeslissingen) en `STATUS.md` (wat af is, wat open staat). Voor de CS2-TUI (in aanbouw): `cs2-tui/DIRECTOR.md` (werkwijze + voortgang) en `cs2-tui/PLAN.md`.

## Taal en toon
- Alles naar de gebruiker en in de deliverables in **Nederlands**, met correcte diakrieten (é, ë, ï …).
- Uitzondering: `LieLoLan-CS2.bat` is **alleen ASCII** (cmd/PowerShell-console geeft anders rare tekens). Schrijf daar dus "Prive" i.p.v. "Privé", of herformuleer.

## Context gebruiker
- Gebruiker speelt op een Dell-laptop (GTX 960M) met dual boot; op de LAN draait hij **Windows**. Ontwikkelen gebeurt hier op Linux (Omarchy), zonder PowerShell en zonder Windows: Windows-code kan hier niet echt worden gedraaid.
- Alle 8 spelers gebruiken Windows-pc's met eigen Steam-accounts. De CS2-host is meestal de vriend met de sterkste pc, niet de gebruiker.
- Op de locatie is internet (redelijk snel). De groep zit verdeeld over **2 ruimtes**; bij CS2 blijven teams liefst grotendeels gelijk (team ≈ ruimte).
- Spellen: Counter-Strike 2, Company of Heroes 2, Among Us, Rocket League, MECCHA CHAMELEON, Knight Squad 2, Age of Empires II: DE.
- Eerder advies (Windows vs Omarchy, laptop-tweaks): Claude Doc https://claude.ai/artifact/SdZyvKDuvZtxYHmocSN55T (lees via de Claude Docs-connector, niet web-fetchen).

## Bestanden
- `lielolan/page.src.html` – **bron** van het handboek (HTML + CSS + JS, één bestand). Bevat de placeholder `@@BAT@@`.
- `lielolan/LieLoLan-CS2.bat` – batch/PowerShell-hybride CS2-tool (server starten + RCON-client + menu). **CRLF-regeleinden, ASCII.**
- `lielolan/index.html` – **gegenereerd**: page.src.html met de .bat-inhoud op `@@BAT@@`. Nooit met de hand bewerken.
- `cs2-tui/` – de nieuwe TUI-tool `lielolan-cs2.exe` (Go): `PLAN.md` (architectuur + stappen), `DIRECTOR.md` (bouwwerkwijze, voortgang), `docs/ONDERZOEK.md` (logformaten, cvars, vote), `handoff/stap-N.md` (overdracht per stap), `src/` (Go-module `lielolan/cs2tui`), `dist/` (build-uitvoer, niet in git), `build.sh`.
- `prompts/` – de oorspronkelijke opdrachten van de gebruiker per sessie.

## Git en tooling
- Git-repo in de projectroot, **publiek** op GitHub (sinds 18-12-2026): `mijnschoen/lielolan`. Commit-e-mail = GitHub-noreply-adres (lokaal ingesteld); nooit het privé-adres gebruiken. Releases: `release/build-release.sh <versie> --publish`; het handboek linkt naar `releases/latest` (remote `origin`, branch `main`). Commit per afgeronde stap; push alleen als de gebruiker dat wil of als de werkwijze in `cs2-tui/DIRECTOR.md` dat zegt.
- Go 1.27 via mise (`mise.toml`); gebruik `mise exec -- go ...`. Goedgekeurde modules: Bubble Tea v2, Lip Gloss v2, Bubbles v2 (`charm.land/...`). Andere modules of tools alleen na akkoord van de gebruiker.
- `.gitattributes` houdt de CRLF van de .bat intact.

## Build en publiceren
1. Bewerk `page.src.html` en/of `LieLoLan-CS2.bat`.
2. Bouw (normaliseert de .bat naar CRLF, controleert ASCII, injecteert):
   ```bash
   cd lielolan && python3 - <<'EOF'
   s=open('LieLoLan-CS2.bat',newline='').read().replace('\r\n','\n')
   assert all(ord(c)<128 for c in s), 'bat moet ASCII zijn'
   assert '</script' not in s.lower() and '<!--' not in s
   open('LieLoLan-CS2.bat','w',newline='').write(s.replace('\n','\r\n'))
   open('index.html','w').write(open('page.src.html').read().replace('@@BAT@@','\n'+s))
   EOF
   ```
3. Check de JS-syntaxis: haal het hoofdscript (het `<script>`-blok dat met `{` begint) uit `page.src.html` en draai `node --check`.
4. Werk het artifact bij met `publish_files` (`as: index.html`), slug `39067c3a-858b-49eb-977c-836df657189f`, `base_version` = de live versie (eerst `get_artifact`). URL: https://claude.ai/artifact/83RPGR9iqYzjRQZDeujPGr. Het artifact heeft de capability `downloads` (de pagina bouwt in de browser een .zip met de .bat, want .bat mag niet als download). Controleer na het bijwerken met `read_declaration` dat `downloads` er nog staat.
5. Zeg tegen de gebruiker "bijgewerkt", niet "gepubliceerd" (artifact is privé tot hij het zelf deelt).

## Regels
- **Presets synchroon houden:** de strings `RESET`, `BASE`, de competitive-regels en de fun-rondes staan zowel in de JS van `page.src.html` als in de .bat (`$Reset`, `$Base`, `Get-CompRules`, `$Fun`). Wijzig ze altijd op beide plekken.
- CS2-cvars alleen gebruiken als ze bestaan in de actuele dump: `https://raw.githubusercontent.com/SteamDatabase/GameTracking-CS2/master/DumpSource2/convars.txt` (en `commands.txt`). De Valve Developer Wiki blokkeert automatische fetches (403).
- Wat niet geverifieerd is, krijgt op de pagina "niet geverifieerd" of "test thuis".
- Downloads van internet in de shell zijn eerder geblokkeerd (portable pwsh); probeer dat niet opnieuw zonder de gebruiker te vragen.
- Paginaregels: lees eerst `guide(topic="pages")` en `guide(topic="design")` van de claude-artifacts-server. Bestaande look behouden (Saira/Inter/JetBrains Mono, kobaltblauw `#2340d8`, accent `#ff5a36`).
