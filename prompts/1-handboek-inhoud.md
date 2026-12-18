Lees CLAUDE.md, OVERDRACHT.md en STATUS.md. Werk de open punten 1 t/m 4 uit STATUS.md af in het LieLoLan-handboek en de CS2-tool, plus de aanvullingen onder punt 5:

1. Anti-ghosting voor CS2: zorg dat spelers die dood zijn of een ronde niet meedoen hun team niet kunnen helpen. Denk aan deadtalk, met wie je mag meekijken na je dood, death cam/freeze cam, toeschouwers en GOTV-vertraging. Controleer elke cvar in de actuele CS2-dump van SteamDatabase. Pas de presets aan in zowel LieLoLan-CS2.bat als page.src.html. Voeg in het handboek een korte uitleg toe, plus huisregels voor onze situatie: we zitten in 2 ruimtes, en een team zit waarschijnlijk samen in één ruimte.

2. Mapadvies per spelmodus:
   - CS2: per modus (4v4 competitive, fun/casual, deathmatch, Arms Race, Wingman/Retakes, Workshop-tips).
   - CoH2: per formaat (2v2 t/m 4v4, tegen AI en tegen elkaar).
   - Geef bij elke map waarom hij geschikt is. Gebruik betrouwbare bronnen en controleer welke CS2-maps echt in het spel zitten.
   - Verwerk het mapadvies ook in de map-dropdown van de commandobouwer, bijvoorbeeld als aanbevolen maps per modus.
   - Voeg een eenvoudige ban/pick-procedure toe voor de mapkeuze tussen twee vaste teams.

3. Een sectie "Met minder spelers": tips en aanraders per spel voor als iemand even weg is of niet meedoet. Bijvoorbeeld:
   - CS2: Wingman tot 4 spelers, Retakes tot 7, en hoe je een oneven 4v3 eerlijk maakt (bijv. met extra geld voor het kleinere team).
   - Among Us, Rocket League, CoH2/AoE2 met AI, Knight Squad 2 met bots, Meccha Chameleon.
   - Voeg waar zinvol een preset toe aan de commandobouwer en de tool.

4. Twee ruimtes: we zitten verdeeld over 2 ruimtes en willen bij CS2 de teams grotendeels gelijk houden. Voeg aan de teamverdeler een optie toe voor vaste teams per ruimte (eventueel met de ruimtenaam als teamnaam) en neem dit mee in de LAN-tips. Er is op de locatie internet: pas de tekst aan waar het handboek daar nog onzeker over is.

5. Aanvullingen:
   a. Einde van een wedstrijd: zorg dat de regels niet stilletjes verdwijnen en de bots niet terugkomen als CS2 na de laatste ronde zelf een map laadt. Controleer de cvars (bijv. mp_match_end_changelevel, mp_match_end_restart, mp_endmatch_votenextmap) in de dump, en werk de presets en de uitleg bij. Schakel de stemming over de volgende map niet zomaar definitief uit: een map-vote via de tool wordt in een vervolgsessie uitgewerkt (zie OVERDRACHT.md, 'Map-vote'). Kies nu een veilige standaard en leg die keuze vast in OVERDRACHT.md.
   b. Thuistest-checklist: een korte sectie (en de stappen in LEESMIJ.txt in de zip) waarmee de host in 10 minuten controleert dat de tool werkt: server starten, zelf joinen, een tweede pc laten verbinden via [V], een preset sturen, en kijken of bots weg zijn en de warmup blijft staan. Met per stap wat je moet zien en wat te doen als het misgaat.
   c. Bekijk de pagina visueel als de browserextensie beschikbaar is (desktop en smal scherm) en los opmaakproblemen op.

6. Workshop-aanraders: voeg een sectie toe met aanbevolen CS2 Workshop-maps voor onze groep: 8 oude vrienden van wisselend niveau, verdeeld over 2 ruimtes met grotendeels vaste 4v4-teams, plus af en toe een fun-ronde. Baseer de keuze op wat in communities wordt aangeraden (Steam Workshop-populariteit en -beoordelingen, Reddit, CS2-servergidsen), en geef per map:
   - de naam en een link naar de Workshop-pagina;
   - het Workshop-ID (controleer het op de Workshop-pagina zelf);
   - waarom hij bij ons past;
   - de aanbevolen spelmodus en eventuele extra cvars;
   - of hij in CS2 werkt zonder server-plug-ins. We gebruiken geen plug-ins. Maps die afhankelijk zijn van plug-ins (prop hunt, multi-1v1-arena's, surf-timers e.d.) noem je hoogstens apart als "werkt niet zonder plug-ins".
   Denk aan categorieën als aim/duel-maps voor 4v4, AWP- en fun-maps, minigame-maps met eigen maplogica, en klassieke CS-maps die opnieuw zijn gemaakt voor 4v4. Neem de beste aanraders ook op als keuzes in de commandobouwer (Workshop-ID plus de bijbehorende modus) en, als dat eenvoudig kan, in de tool. Vermeld dat iedereen de maps thuis al kan downloaden, of controleer dat clients ze automatisch van de server krijgen, en zeg eerlijk wat niet getest is.

Bouw daarna index.html, controleer de JS, werk het artifact bij volgens CLAUDE.md, en werk STATUS.md en OVERDRACHT.md bij. Stel gerichte vragen als iets echt mijn keuze is. Het LAN-weekend begint morgen: doe het belangrijkste eerst (1, 5a, 5b, dan 3, 4, 2, 6).
