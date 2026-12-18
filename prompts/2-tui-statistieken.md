Lees CLAUDE.md, OVERDRACHT.md en STATUS.md. Werk punt 5 t/m 8 uit STATUS.md af: een mooiere TUI-versie van de LieLoLan CS2-tool met live statistieken.

Wensen:
- Alles wat LieLoLan-CS2.bat nu kan (server starten op de host, bedienen via RCON vanaf elke pc, presets, fun-rondes), maar dan als een prettige terminal-interface. Gebruik de presets zoals ze dan in de .bat staan; die kunnen intussen door een andere sessie zijn bijgewerkt (anti-ghosting, einde wedstrijd).
- Live statistieken (kills, deaths, assists, ADR/headshots als dat haalbaar is, gewonnen rondes):
  - per ronde, per wedstrijd (één map, inclusief halftime), over meerdere wedstrijden, per dag en over het hele weekend;
  - een overzicht per speler en per team (onze teams zijn grotendeels vast, één per ruimte).
- Map-vote vanuit de tool, in twee soorten: (a) stemmen op een nieuwe map binnen de huidige spelmodus, en (b) stemmen op een andere spelmodus + map. Na de stemming voert de tool de winnende keuze uit, inclusief de regels. Zie OVERDRACHT.md ('Map-vote') voor de opties; een stemming die de tool zelf via de chat organiseert, is vermoedelijk de beste route.
- Serverlogs als bron voor de statistieken: live via de logstroom, en achteraf of als terugvaloptie door de logbestanden (opnieuw) in te lezen. Ontdubbelen is een harde eis: als live data en logdata allebei (per ongeluk) worden ingelezen, mag niets dubbel tellen. Opnieuw inlezen moet dus idempotent zijn. Zie OVERDRACHT.md ('Statistieken').
- Demo-opname (GOTV) om acties terug te kijken alleen als optie die standaard uit staat, zodat de host-pc niet extra belast wordt.
- Spelers herkennen op Steam-ID, niet op naam (namen kunnen wijzigen).
- De statistieken blijven bewaard op schijf, zodat een herstart of crash niets kwijtmaakt. Maak een export, bijv. CSV of een samenvatting die ik in het handboek of de groepsapp kan plakken.
- Zo weinig mogelijk installeren op de Windows-pc's: liefst één bestand dat je downloadt en start. Ontwikkelen gebeurt hier op Linux.

Werkwijze:
1. Onderzoek eerst hoe je zonder server-plug-ins live data uit een CS2-server haalt (bijv. logaddress_add_http, serverlogs met mp_logdetail, Game State Integration, rcon status). Controleer commando's en cvars in de CS2-dump en noem wat niet geverifieerd is.
   Zoek in elk geval uit welke serverlogs CS2 bijhoudt (welke cvars, waar de bestanden staan, welke gebeurtenissen erin staan en in welk formaat), en of dezelfde regels live via HTTP te ontvangen zijn. Onderzoek ook hoe een map-vote kan werken (ingebouwde stemming aan het einde van een wedstrijd, callvote, of een stemming via de chat die de tool zelf organiseert).
   Terugvalopties, in deze volgorde: logbestanden opnieuw inlezen, daarna de score met de hand invoeren. Demo-opname alleen als optionele extra.
2. Stel een architectuur en een technologiekeuze voor (bijv. één cross-compiled .exe in Go met Bubble Tea, of iets anders), met voor- en nadelen: Windows SmartScreen bij een niet-ondertekende .exe, firewall voor een HTTP-listener, en of de tool op de host moet draaien of ook op een andere pc kan.
   Let op: de scope van de TUI is alleen CS2; een weekendklassement over álle spellen bijhouden is dus expliciet BUITEN scope. 
   Houdt er ook rekening mee dat ik tijdens het bouwen niet wil dat de context window van de agent te groot wordt; idealiter niet veel groter dan 200k, met een maximum van ~300k. Maak daarom een bouwplan dat opsgeplitsts is in meerdere stappen, zodat meerdere agents deze sequentueel op kunenen pakken. Vraag mijn akkoord voordat je gaat bouwen.
3. Bouw het, met automatische tests (bijv. tegen vastgelegde voorbeeld-logregels en een nagebootste RCON-server), en cross-compileer voor Windows. Download geen tools van internet zonder dit eerst aan mij te vragen. Zorg dat er een agent is die als leider telkens een implementatiestap laat uitvoeren in een agent met een schone context-window. De director controleert of de benodigde context voor de agent beschikbaar is, zet deze aan het werk met een duidelijke en afgekaderde taak, houdt de voortgang bij, laat het werk controleren zodra de agent klaar is en zet, indien nodig, een volgende agent aan het werk met de vervolgstap. Elke agent moet daarbij ook zorgen voor een goede overdracht terug naar de director zodra de agent klaar is met zijn taak.
4. Zodra het bouwen klaar is, controleer dan, middels een losse agent, of hetgeen gebouwd is ook correct is en volgens de wensen. Koppel eventuele afwijkingen duidelijk terug.
5. Neem de tool op in het handboek (download en korte handleiding), werk het artifact bij volgens CLAUDE.md, en werk STATUS.md en OVERDRACHT.md bij.

Houd er rekening mee dat het LAN-weekend morgen begint: lever eerst een werkende basis (bediening, en de score per wedstrijd en per speler uit de logs, ontdubbeld opgeslagen op schijf), dan de map-vote, en breid daarna uit. De huidige .bat blijft de terugvaloptie en moet blijven werken.
