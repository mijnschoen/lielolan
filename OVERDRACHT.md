# Overdracht: onderzoek en ontwerpkeuzes (stand 18-12-2026, na sessie 3)

Samenvatting van het onderzoek uit sessie 1. Bronnen staan ook onderaan het handboek.

## CS2 – hosten
- **Dedicated server uit de normale clientinstallatie** (app 730, geen SteamCMD nodig): `...\steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe -dedicated -console -usercon -port 27015 -maxplayers 12 +sv_lan 1 +game_type 0 +game_mode 1 +map de_mirage +rcon_password X`. Volgens meerdere gidsen kan de host daarnaast gewoon CS2 starten en `connect localhost:27015` doen (niet officieel gedocumenteerd).
- Geen GSLT nodig bij `sv_lan 1`. **Internet is wél nodig**: CS2 haalt ook voor LAN/localhost een SDR-certificaat bij Valve op ("Don't have network config"). Steam Offline Mode helpt niet.
- Poorten: 27015 UDP (spel), 27015 TCP (RCON), 27020 UDP (GOTV). Firewall: cs2.exe toestaan, netwerkprofiel Privé.
- **RCON:** `rcon_address/rcon_password/rcon` bestaan in de client, maar werken **niet terwijl je met die server verbonden bent** (bron: kus/cs2-modded-server README, DatHost). Daarom heeft de tool een eigen TCP-RCON-client (Source RCON-protocol: auth type 3, exec type 2; CS2 stuurt eerst een leeg type-0-pakket vóór de auth-response).
- **Spelmodi** (`gamemodes.txt`): casual 0/0 (max 20), competitive 0/1 (max 10), wingman 0/2 (max 4), weapons expert 0/3, retakes 0/5 (max 7; 3T/4CT), arms race 1/0 (max 16), demolition 1/1 (maps zitten niet meer in de game), deathmatch 1/2 (max 16), custom 3/0. Gebruik numerieke `game_type`/`game_mode`.
- **Meegeleverde maps:** ar_baggage, ar_pool_day, ar_shoots, ar_shoots_night, cs_italy, cs_office, de_ancient, de_ancient_night, de_anubis, de_cache, de_cbble, de_debris, de_dust2, de_eldorado, de_inferno, de_mirage, de_nuke, de_overpass, de_poseidon, de_train, de_vertigo, rush_001. Wingman-maps: de_cbble, de_inferno, de_nuke, de_overpass, de_vertigo, de_debris, de_eldorado, de_poseidon.
- **Volgorde:** bij elke map-load draait `gamemode_<mode>.cfg` (+ `_server.cfg`) en overschrijft eerdere mp_-instellingen (bots komen terug: AR/DM-cfg zet `bot_quota 10`). Daarom: stap 1 = reset + game_type/mode + `changelevel`, wachten, stap 2 = regels. `mp_endwarmup_player_count` 0 → warmup wacht op 10 spelers → wij gebruiken `mp_warmup_pausetimer 1` + handmatig `mp_warmup_end`.
- **Teams:** vrije keuze met M (`teammenu`). Geen vanilla-commando om een specifieke speler te verplaatsen (alleen `mp_swapteams`, `mp_scrambleteams`). `jointeam` niet geverifieerd.
- **Fun-cvars** (geen cheats nodig): `mp_*_default_secondary/primary/melee`, `mp_buy_allow_guns` (bitmask: pistolen 1, smg 2, rifles 4, shotguns 8, snipers 16, heavy 32), `mp_buy_allow_grenades`, `mp_weapons_allow_zeus`, `mp_items_prohibited`, `mp_damage_headshot_only`, `sv_gravity`, `sv_enablebunnyhopping`/`sv_autobunnyhopping`, `mp_free_armor`, `mp_teammates_are_enemies`, `mp_dm_teammode`. Wel cheats: `sv_infinite_ammo`, `god`, `noclip`. "One in the chamber" kan niet vanilla.
- **Workshop (onderzocht 18-12-2026):** 12 aanraders in het handboek, in de bouwer (`WORKSHOP`) en de tool (`$Workshop`, [8]); ID's gecontroleerd via de Workshop-pagina én de Steam Web API (`GetPublishedFileDetails`). Commands `host_workshop_map`, `host_workshop_collection`, `ds_workshop_listmaps`, `ds_workshop_changelevel` bestaan; cvar `sv_workshop_allow_other_maps`, client `cl_workshop_map_download_timeout 120`. Clients downloaden volgens DatHost automatisch (van Steam); volgens kus/cs2-modded-server is voor Workshop-downloads op de server mogelijk een Steam Web API-sleutel nodig (niet getest). Elke CS2-Workshoppagina toont "incompatible"; negeren. cs_script-maps (Prophunt Mirage/Office, aim_multigame, Lego Multigames) draaien zonder plug-in volgens de makers; spelmodus niet vermeld → casual geprobeerd. Afgevallen (plug-ins): 1v1-multi-arena (Redline 3139172262), surf/bhop/KZ, oude prophunt, deathrun, jailbreak, ZE. Oude ID's 3070253400 en 3706720942 uit sessie 1 zijn vervangen door 3199551320 (aim_redline) en 3367343580 (awp_lego_2).
- **Logging/stats (onderzocht in sessie 3):** zie `cs2-tui/docs/ONDERZOEK.md`. Kern: `log on; sv_logfile 1; mp_logdetail 3` (logging staat standaard uit), bestanden in `game\csgo\logs\JJJJ_MM_DD_UUMMSS.log`, live via `logaddress_add_http "http://ip:poort/pad"` (zelfde regels, tijdstempel met ms, geen `L`); UDP-`logaddress_add` bestaat niet meer; `sv_log_roundstats` (standaard 1) geeft per ronde een JSON-blok met wedstrijdtotalen; GSI en `status` (geen Steam-ID's meer) zijn onbruikbaar als bron.

## Map-vote (onderzocht in sessie 3: gekozen route = chatstemming door de tool, zie `cs2-tui/PLAN.md`)
De gebruiker wil vanuit de tool een stemming kunnen starten, in twee soorten:
1. **Nieuwe map binnen de huidige modus**.
2. **Andere modus + map** (bijv. "4v4 Inferno" tegen "Arms Race Baggage" tegen "Messen op Office").

Te onderzoeken (verifieer alles tegen de dump):
- **Ingebouwd in CS2:** de stemming aan het einde van een wedstrijd (`mp_endmatch_votenextmap`, aantal opties, mapgroup/`host_workshop_collection`). Werkt alleen binnen de huidige modus en alleen na afloop van een wedstrijd. Na de mapwissel moeten de regels van de tool opnieuw worden toegepast.
- **Het stemsysteem van spelers** (`callvote`, `sv_allow_votes`, `sv_vote_issue_*`): bestaat het nog in CS2 en kun je het via rcon starten? Niet geverifieerd.
- **Stemming door de tool zelf (vermoedelijk de beste route):** de tool zet de opties in de chat met `say` (bijv. "typ !1, !2 of !3"), leest de chat-regels uit de serverlog/HTTP-logstroom, telt per Steam-ID één stem en voert daarna het winnende modus+map-pakket uit via de bestaande twee stappen. Dit werkt voor beide soorten stemming, ook midden in een sessie.

## Statistieken: bronnen en ontdubbeling (uitgewerkt in `cs2-tui/PLAN.md` §1; de sleutel is sha1(server|seconde|tekst|volgnummer))
- **Serverlogs** zijn de logische basis: CS2 schrijft gebeurtenissen (kills, assists, rondes, chat, teamwissels) naar logregels. Te verifiëren: `log on`, `sv_logfile`, `mp_logdetail`, `sv_logecho`, waar de logbestanden staan (waarschijnlijk `game\csgo\logs`), en `logaddress_add_http` (dezelfde regels live via HTTP naar de tool). Dan zijn "live" en "achteraf" dezelfde soort data via twee routes: live via HTTP en achteraf door de logbestanden opnieuw in te lezen.
- **Ontdubbeling is een harde eis:** live en log kunnen per ongeluk allebei worden ingelezen. Geef elke gebeurtenis een deterministische sleutel, bijv. de hash van server, wedstrijd-ID (map + starttijd), rondenummer, tijdstempel van de logregel, soort gebeurtenis, en Steam-ID's van dader en slachtoffer. Sla op met een uniek-constraint (bijv. SQLite `INSERT OR IGNORE`), zodat opnieuw inlezen idempotent is. Let op twee legitieme gebeurtenissen met dezelfde tijdstempel (bijv. twee kills in dezelfde seconde): neem daarom een volgnummer of de ruwe regel mee in de sleutel.
- **Demo-opname (GOTV, `.dem`):** optioneel en standaard uit. Bedoeld om acties terug te kijken; het kost de host wat CPU en schijfruimte. Niet nodig voor de scores.
- **Handmatige invoer:** de laatste terugvaloptie.

## Anti-ghosting (verwerkt 18-12-2026)
Alle cvars gecontroleerd in de volledige dump (convars.txt + commands.txt, gelezen 18-12-2026). In presets als `$AntiGhost` / `ANTIGHOST` (comp, fun/casual, Wingman, Retakes; niet DM/AR):
`sv_deadtalk 0; sv_talk_after_dying_time 0; sv_alltalk 0; sv_full_alltalk 0; sv_talk_enemy_dead 0; sv_talk_enemy_living 0; sv_spec_hear 0; mp_forcecamera 1`
- `mp_forcecamera` staat standaard op **0** (vrij meekijken, ook bij tegenstanders): expliciet 1 zetten is dus echt nodig.
- `sv_spec_hear` (0 = toeschouwers horen alleen toeschouwers; standaard 3 = alleen zichzelf).
- Bestaan **niet** in CS2: `mp_radar_showall`, `mp_forcechasecam`, `cl_disablefreezecam`, `spec_freeze_panel_extended_time`, `mp_spec_swapplayersides`.
- Death/freeze cam: `spec_freeze_time 3`, `mp_deathcam_skippable 1` (standaard gelaten). `spec_replay_enable` standaard 0 en vereist GOTV.
- GOTV: `tv_enable` standaard 0, `tv_delay` standaard 120, `tv_port 27020`. Niet gebruikt.
- `mp_spectators_max` standaard 2; wij zetten 4 in BASE.
- `sv_auto_full_alltalk_during_warmup_half_end 1` (standaard): alltalk in warmup/rust/einde. Gelaten.
- Huisregels (dood is stil, team = ruimte, toeschouwers kiezen geen kant) staan in het handboek.

## Einde wedstrijd (5a, beslissing 18-12-2026)
Probleem: na de laatste ronde stemt CS2 standaard over de volgende map (`mp_endmatch_votenextmap` standaard **1**) en laadt die; bij de map-load draait `gamemode_*.cfg` → regels weg, bots terug.
**Gekozen veilige standaard** (in BASE, dus in elke preset): `mp_match_end_restart 1; mp_match_end_changelevel 0; mp_endmatch_votenextmap 0`.
- `mp_match_end_restart`: "At the end of the match, perform a restart instead of loading a new map" → dezelfde map herstart, geen cfg-run (aanname: een restart voert de gamemode-cfg niet opnieuw uit; **niet getest**, zie thuistest stap 8).
- `mp_match_restart_delay` standaard 25 s (eindscorebord). `mp_endmatch_votenextleveltime` 20, `mp_endmatch_votenextmap_keepcurrent` 1, `nextlevel` (convar) bestaan ook.
- De stemming staat dus uit **in de presets**, niet definitief: het is gewoon een cvar in BASE. Voor de map-vote (sessie 2) twee routes:
  1. Ingebouwde stemming weer aan (`mp_endmatch_votenextmap 1`, `mp_match_end_restart 0`) en de tool detecteert de mapwissel (bijv. via `status`-polling of de serverlog) en stuurt daarna automatisch de regels opnieuw. Werkt alleen binnen de huidige modus en alleen na afloop.
  2. **Voorkeur:** stemming door de tool zelf (chat → serverlog), daarna de bestaande twee stappen. Dan kan de ingebouwde stemming uit blijven.
- `callvote` (command) en `sv_allow_votes` (standaard 1) bestaan; of je via rcon een stemming kunt starten is niet onderzocht.

## Oneven teams / minder spelers (verwerkt 18-12-2026)
- `cash_team_bonus_shorthanded` bestaat (standaard 0, **geen helptekst**), samen met `mp_shorthanded_cash_bonus_round_delay` (2) en `mp_shorthanded_cash_bonus_ignore_kicked` (1). Preset "extra geld" zet 1000; werking niet getest.
- Bot-aanvulling: `bot_quota_mode fill; bot_quota 8; bot_join_team any; bot_difficulty 1` (alle geverifieerd). Aanname: de bot kiest het kleinere team en verdwijnt als de 8e speler joint (fill-modus).
- Er is geen per-team geld-cvar; wel per kant: `mp_ct/t_default_grenades/primary/secondary/melee`, `mp_damage_scale_ct/t_body/head` (wisselen mee met de kant, dus onhandig bij halftime).
- Retakes: `mp_retake_t_count` (3) en `mp_retake_ct_count` (4) bestaan; de tool/pagina verdeelt naar 4–8 spelers. 8 is niet getest (gamemodes.txt zegt maxplayers 7).
- Wingman 0/2, Retakes 0/5 als modus toegevoegd. In tool: [6], [7], [O]; [A] stuurt de oneven-instelling opnieuw mee, een mapwissel zet hem uit.

## Mappen (gecontroleerd 18-12-2026 in SteamTracking/GameTracking-CS2-manifests)
- De 22 maps hierboven kloppen exact. de_dust heeft alleen een icoon, geen .vpk.
- Competitive-template: de_cbble, de_inferno, de_mirage, de_dust2, de_anubis, de_nuke, de_cache, de_vertigo, de_ancient, de_train, de_overpass, cs_office, cs_italy. Casual: idem met de_ancient_night.
- Retake-spawnbestanden (`<map>_retake.txt`): ancient, ancient_night, anubis, cache, cbble, dust2, inferno, mirage, nuke, overpass, train, vertigo.
- Nieuwe community-maps (Golden, Palacio, Agency, Brewery …) zitten **niet** als bestand in het spel (alleen Workshop).
- Premier-pool dec. 2026 (nieuwssites): Ancient, Anubis, Cache, Dust II, Inferno, Mirage, Nuke.
- 4v4-aanraders zijn eigen inschatting (geen communitybron voor 4v4 gevonden). CoH2-advies uit coh2.org-automatchstatistieken 2017–2022; huidige pool niet geverifieerd.

## Visuele controle
De browserextensie was niet verbonden; de pagina is met lokale headless Chromium (`/usr/bin/chromium --headless=new --screenshot`) bekeken op 1280 en 400 px.

## Andere spellen (kern)
- **CoH2:** alleen online (Relic-servers), max 4v4. AI: Hard = resourcebonus en negeert fog; Expert = nog meer bonus en ziet camo. Facties: basis Sovjets/Ostheer, OKW/USF via Western Front Armies, Britten via British Forces; je kunt tegen alle facties spelen. Populaire 4v4-maps (community): Red Ball Express, Steppes, Lienne Forest, General Mud, La Gleize. Huidige 4v4-automatchpool niet geverifieerd. Replay: `Documents\My Games\Company of Heroes 2\playback\temp.rec`.
- **AoE2 DE:** max 8; ook "Use Local LAN Server" vereist een online login en heeft een zichtbaarheidsbug (fix: `Disable-NetAdapterBinding -Name "vEthernet (Default Switch)" -ComponentID ms_tcpip`). Handicap tot 200%, alleen bonussen; bug bij gelijke kleur. Geen geverifieerde treaty-optie.
- **Among Us:** 4–15 spelers, Local werkt zonder internet. Voor 8 spelers: 2 impostors.
- **Rocket League:** max 4v4; LAN-lobby (Host Local Lobby) zonder EAC; online private match vereist EAC (sinds april 2026).
- **Meccha Chameleon** (app 4704690, 2026): iedereen een eigen exemplaar, online via EOS, joincode van 5 tekens; aanbevolen 2–10 spelers; modi Normal (2–4), Infection (6–10), Double (4–8), Team Battle, Reverse Chicken Race.
- **Knight Squad 2** (Chainsawesome, studio gesloten in 2023): 1 koper + 7× gratis Trials (app 1529560); tot 8 spelers online of lokaal (optie "Allow 8 local players"); bots vullen lege plekken.

## Ontwerpkeuzes
- De tool is een **.bat met ingebedde PowerShell** (`<# : ... #>`-truc, `Invoke-Expression` van het eigen bestand), zodat er niets geïnstalleerd hoeft te worden. Configuratie in `lielo-cs2.ini` naast het bestand.
- De pagina kan geen .bat downloaden (niet op de allowlist) → er wordt client-side een .zip gebouwd (eigen CRC32 en zip-writer, getest met de Python-module zipfile).
- Commando-separator voor de tool: `lielo_wait N` splitst een geplakte regel in stap 1, wachten, stap 2.

## CS2-TUI (sessie 3, 18-12-2026)
- Beslissingen (akkoord gebruiker): Go 1.27 + Bubble Tea v2/Lip Gloss v2/Bubbles v2, één `lielolan-cs2.exe` (cross-compiled, CGO uit). Opslag in een eigen append-only `events.jsonl` met deterministische sleutels (geen SQLite). Statistieken worden altijd afgeleid uit de opgeslagen regels. De presets worden met `go generate` uit de .bat gehaald, en een test bewaakt de synchroniteit. De logsetup wordt los van de presets gestuurd. Chatstemming via `say` + logstroom. Demo standaard uit. Bij voorkeur draait de tool op de host (logstroom via 127.0.0.1, geen firewallregel nodig).
- Werkwijze bouwen: de director (hoofdsessie) zet per stap een schone agent aan het werk, laat een aparte agent controleren, en houdt `cs2-tui/DIRECTOR.md` bij. De gebruiker wil de context van de director bewaken: na elke stap kort rapporteren; bij een te grote context een nieuwe sessie starten.
- Distributie: zip (exe + LEESMIJ) als base64-databestand naast index.html in het artifact; de pagina geeft hem via `downloads` als .zip. SmartScreen: "Meer info → Toch uitvoeren".
- **Stand na stap 10:** de tool is af (stap 0–9 gebouwd, gecontroleerd en hersteld; zie `cs2-tui/DIRECTOR.md` en `cs2-tui/handoff/`). Handleiding voor spelers: `cs2-tui/LEESMIJ.txt` (in de zip) en de handboeksectie `#cs2-stats` "CS2-tool met live statistieken (nieuw)".
- **Bouwen en publiceren:**
  1. `cd cs2-tui && ./build.sh all` (vet, tests, windows-exe, linux-binary, `dist/lielolan-cs2.zip`; versie `JJJJMMDD-<commit>`).
  2. `./make-b64.sh` → `lielolan/lielolan-cs2.zip.b64` (één regel base64, staat in .gitignore).
  3. Handboek bouwen zoals in CLAUDE.md (python-blok + `node --check`).
  4. `publish_files` met `index.html` én `lielolan-cs2.zip.b64` (`as` = dezelfde naam, naast index.html). De pagina haalt het .b64-bestand relatief op bij een klik, decodeert het en biedt het via `downloads` aan als `lielolan-cs2.zip`; mislukt het ophalen, dan staat er een melding onder de knop.
- **Open risico's (uit `cs2-tui/handoff/stap-9-review.md`), alleen thuis te toetsen:** dubbel tellen als de tijdstempels/tekst van bestand en HTTP-stroom verschillen (R1, vangnet + melding "mogelijke verdubbeling"); of CS2 na Game Over/herstart weer `Match_Start` logt (R4); logstroom na een wissel buiten de tool (R5, automatisch herstel na 90 s of L); Windows-weergave, [H], [F], klembord en SmartScreen (R7); `say` met `:` en `'` (R8); CPU op de host bij veel regels (R9); serielabel zonder UI, bots in de spelerstabellen (R11).
