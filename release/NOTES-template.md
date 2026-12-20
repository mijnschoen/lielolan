## LieLoLan-pakket @@VERSIE@@

Eén zip voor de LieLoLan (19–20 december 2026). Uitpakken, en klaar: niets installeren.

### Inhoud van `LieLoLan-@@VERSIE@@.zip`
- `LieLoLan/lielolan-cs2.exe` – de CS2-tool (aanbevolen): server starten en bedienen, live scorebord, statistieken per wedstrijd/ronde/serie/dag/weekend, export en mapstemming via de chat.
- `LieLoLan/LieLoLan-CS2.bat` – de terugvaloptie: dezelfde bediening, zonder statistieken.
- `LieLoLan/Handboek.html` – het LieLoLan-handboek offline (de downloadknoppen werken offline niet; de tools zitten al in de zip).
- `LieLoLan/LEESMIJ.txt` – snel starten, de vier regels voor de LAN, handleiding van beide tools en de thuistest.

### Opgelost in v0.1.1
- **Map wisselen werkte niet** (gewone maps, Workshop-maps en de wissel na een mapstemming). CS2 voert van een RCON-regel maar 511 tekens uit en laat de rest stil vallen. Stap 1 (reset + modus + `changelevel`/`host_workshop_map`) was langer, dus de mapwissel aan het eind kwam nooit aan. Ook van de regels (stap 2) viel het einde weg, bijv. de teamnamen, de anti-ghosting-instellingen en `mp_warmup_start`.
- Exe en .bat sturen een lange regel nu in delen van hooguit 480 tekens, alleen gesplitst tussen commando's.
- De meldingen `Unknown command 'sv'` / `'cash_t'` kwamen van die afgekapte regels en verdwijnen daarmee. `Unknown command 'mp_weapons_glow_on_ground'` en `'sv_gameinstructor_enable'` komen uit Valve's eigen `gamemode_competitive.cfg`; die zijn onschuldig.
- Handboek, commandobouwer: lange regels voor de console of rcon staan nu in genummerde delen die je één voor één plakt.

### Eerder (v0.1.0)
- Alles in één pakket: exe, .bat, handboek en één gecombineerde LEESMIJ.
- De exe toont deze versie (`lielolan-cs2.exe --version` en in de statusbalk).

### Test thuis
Niets is op Windows of tegen een echte CS2-server gedraaid. De host doet vóór de LAN de thuistest uit `LEESMIJ.txt` (ca. 30 minuten, liefst met een tweede pc). Lukt iets niet: gebruik `LieLoLan-CS2.bat`.

Windows SmartScreen waarschuwt bij de exe en de .bat: *Meer info* → *Toch uitvoeren*.
