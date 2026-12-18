# Stap 10 – handboek: sectie CS2-tool + download (18-12-2026)

## Gedaan
- `lielolan/page.src.html`:
  - nieuwe sectie `#cs2-stats` "CS2-tool met live statistieken (nieuw)" direct na `#cs2` (CS2-handleiding), vóór `#maps`. Inhoud: wat het is, "niet geverifieerd"-blok, download-knop, installatie (uitpakken, SmartScreen Meer info → Toch uitvoeren), eerste keer instellen (host = stats + F, andere pc's = bediening), de vier LAN-regels uit de LEESMIJ, tabel schermen/toetsen F1–F7, mapstemming, statistieken en export, "Test thuis" (7 punten uit de 12 van de LEESMIJ/review), .bat als terugval;
  - navigatie-item "CS2-stats (nieuw)"; de band/alt-afwisseling van de secties erna is omgedraaid zodat de kleuren blijven afwisselen;
  - verwijzingen: hint bij de .bat-download en de zin over stemmen in "Na de laatste ronde" wijzen nu naar de nieuwe sectie;
  - CSS: `nav a{flex:none}`. De navigatielinks overlapten al vóór deze stap (zichtbaar in headless Chromium op 1280 px); nu scrollt de balk horizontaal;
  - JS (na de bestaande `cpbat`-handler): `loadExeZip()` haalt bij een klik `lielolan-cs2.zip.b64` relatief op, decodeert het, controleert de `PK`-kop en leest de DOS-datum uit de eerste local header. Daarna `downloads.save({filename:'lielolan-cs2.zip', data: Blob})`, met hetzelfde `downloads`-object als de .bat-zip. Na het ophalen toont de hint grootte en bouwdatum ("3,9 MB, gebouwd 18-12-2026 16:32"). Faalt het ophalen, dan verschijnt er een nette melding onder de knop.
- `cs2-tui/make-b64.sh`: `dist/lielolan-cs2.zip` → `lielolan/lielolan-cs2.zip.b64` (`base64 -w0`, één regel, zonder downloads).
- `.gitignore`: `lielolan/lielolan-cs2.zip.b64`.
- `index.html` gebouwd volgens CLAUDE.md; `node --check` van het hoofdscript is ok. De .bat is ongewijzigd.
- `STATUS.md` (punten 5–8 op [x], met de stand) en `OVERDRACHT.md` (CS2-TUI: stand, bouwen/publiceren, open risico's) zijn bijgewerkt.

## Getest
- De download-JS draaide in node met een nep-`fetch`/`downloads`. Goed pad: er wordt een Blob van 4 099 014 bytes opgeslagen als `lielolan-cs2.zip`. Bij een 404 verschijnt de melding en een toast.
- `base64 -d lielolan-cs2.zip.b64` is byte-gelijk aan `dist/lielolan-cs2.zip`. Exeversie `20261218-49baa25` (= HEAD vóór deze stap), LEESMIJ in de zip = `cs2-tui/LEESMIJ.txt`.
- Headless Chromium op 1280 en 400 px: de sectie is netjes, de tabel stapelt op mobiel en de navigatie overlapt niet meer.
- Niet getest: de relatieve fetch binnen het echte artifact (dat kan alleen na publiceren).

## Voor de director: publiceren
1. `get_artifact` slug `39067c3a-858b-49eb-977c-836df657189f`, en `list_files`.
2. `publish_files` met `base_version` = live versie, mode patch:
   - `{as: "index.html", path: "/home/msc/Projects/check_specs_for_lan/lielolan/index.html"}`
   - `{as: "lielolan-cs2.zip.b64", path: "/home/msc/Projects/check_specs_for_lan/lielolan/lielolan-cs2.zip.b64"}` (5,47 MB tekst)
3. `read_declaration`: `downloads` moet er nog staan.
4. Klik in het artifact op "Download lielolan-cs2.zip". Onder de knop moet "3,9 MB, gebouwd 18-12-2026 16:32" verschijnen. Krijg je de foutmelding, dan werkt de relatieve fetch niet in de sandbox; probeer dan `new URL('lielolan-cs2.zip.b64', location.href)` of vraag na hoe het artifact bijbestanden serveert.
5. Bij een nieuwe exe: `cd cs2-tui && ./build.sh all && ./make-b64.sh`, en alleen de .b64 opnieuw publiceren.
