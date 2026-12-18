# Fixtures voor logline (en gouden uitvoer voor stap 3)

- `match1.log` – bestandsformaat (`L MM/DD/YYYY - HH:MM:SS: …`), 222 regels.
- `match1.http.txt` – precies dezelfde 222 regels in HTTP-formaat (`MM/DD/YYYY - HH:MM:SS.mmm - …`), verdeeld over
  **3 POST-bodies**, gescheiden door een regel `--- POST ---`. De eerste grens ligt vóór `Match_Start`; de tweede ligt
  **midden in** het round_stats-blok van ronde 3 (de assembler moet over POST-grenzen heen werken). Milliseconden lopen
  binnen een seconde op (`.017`, `.054`, `.091`, …); afgekapt op hele seconden is de tijd gelijk aan die in het bestand.
- Zelf samengesteld uit de echte regelformaten van `docs/ONDERZOEK.md` §3 (de inhoud is fictief).
- **Identieke regels in dezelfde seconde** (voor de ontdubbelingstest van stap 2): `20:06:45` twee keer
  `"Piet<5><[U:1:1004]><CT>" say "!1"`. Die zijn allebei echt en moeten in de store allebei blijven.
- Bewust `Unknown`: `rcon from …` (3×) en `triggered "Planted_The_Bomb"`.

## Spelers

| naam | userid | SteamID3 | team | kant ronde 1–2 | kant ronde 3–4 |
|---|---|---|---|---|---|
| Martijn | 2 | 1001 | A | CT | T |
| Henk | 3 | 1002 | A | CT | T |
| Klaas | 4 | 1003 | B | T | CT |
| Piet | 5 | 1004 | B | T | CT |
| Bert (bot) | 6 | – (`<BOT>`, accountid 0) | B | T | CT |

Datum: 19-12-2026 (lokale tijd). Map: de_inferno, `mp_maxrounds 4` (halftime na ronde 2).

## Verloop
1. `20:00:00` Loading map, connect/entered/switch van alle spelers, `Game_Commencing`.
2. **Warmup** `20:01:00`: Klaas doodt Martijn (ak47, headshot, 112 schade). **Telt niet** (vóór `Match_Start`).
3. **Wedstrijd 1** `20:02:00` `World triggered "Match_Start" on "de_inferno"` … `20:06:32` `Game Over: competitive mg_active de_inferno score 1:3 after 5 min`.

| ronde | winnaar (kant) | team | notice | (CT, T) na de ronde |
|---|---|---|---|---|
| 1 | CT | A | SFUI_Notice_CTs_Win | 1, 0 |
| 2 | T | B | SFUI_Notice_Terrorists_Win | 1, 1 |
| — | halftime: alle 5 spelers `switched from team` (20:04:08) | | | |
| 3 | T | A | SFUI_Notice_Terrorists_Win | 1, 2 |
| 4 | T | A | SFUI_Notice_Target_Bombed | 1, 3 |

   Per ronde:
   - R1: Martijn 30 → Klaas; Henk 140 (head, overkill → 70) en doodt Klaas (HS), Martijn assist. Piet 27 → Henk.
     Martijn 118 (head → 100) doodt Piet (HS). Bert 36 → Henk. Henk 112 (head → 100) doodt Bert (HS).
   - R2: Klaas 27 + 27 + 111 (head → 46) → Martijn en doodt hem (HS). **Teamkill**: Piet doodt Klaas met een hegrenade
     (100 schade aan een teamgenoot, telt niet). Bert 30 → Henk; Henk 33 → Piet; Piet 109 (head → 70) doodt Henk (HS), Bert assist.
   - Halftime. R3: Henk wordt geflitst door Klaas (`blinded`), daarna pleegt Klaas **zelfmoord** (`world`). Martijn 40 + 143 (→ 60)
     doodt Piet (HS, `headshot penetrated`). Bert 23 → Martijn. Henk 27 + 27 + 27 → Bert; Martijn 36 (→ 19) doodt Bert (geen HS), Henk assist.
   - R4: Klaas 25 + 104 (→ 75) doodt Henk (HS). Martijn 36 + 36 + 36 (→ 28) doodt Klaas; Martijn 111 (→ 100) doodt Bert (HS).
     Martijn plant de bom; Piet `was killed by the bomb.` T wint (Target_Bombed).
4. Na de wedstrijd chat (map-vote): Console `say "Stem: !1 = de_dust2, !2 = de_mirage"`, Piet 2× `say "!1"` (zelfde seconde),
   Klaas `say_team "!2"`, Martijn `say "!2"`.
5. **Wedstrijd 2 (afgebroken)**: `20:07:00` rcon `mp_restartgame 1` + `Restart_Round_(1_second)`; `20:07:01` `Match_Start`
   op de_inferno; ronde 1 (Klaas doodt Henk, Piet doodt Martijn, CT wint 1:0); ronde 2 begint, Martijn 50 → Klaas; `20:08:10`
   opnieuw `mp_restartgame 1` + `Restart_Round_(1_second)`; `20:08:20` `Loading map "de_dust2"`. Geen `Game Over` → **telt niet**.
6. round_stats-blokken: bij elke `Starting Freeze period` (6×: rondes 1–4 van wedstrijd 1, rondes 1–2 van wedstrijd 2).
   Het blok van ronde 4 gebruikt floats (`3.000000`). Waarden = wedstrijdtotaal tot dan (kills CS-stijl: teamkill −1).
   Na de laatste ronde komt er geen blok (zoals vermoed in ONDERZOEK).

## Regels voor de afleiding (PLAN §1 "Afleiding", vastgelegd)
- Wedstrijd = `Match_Start` … `Game Over` (of tot de volgende `Match_Start`/`Loading map`/`Restart_Round`). Alleen een
  wedstrijd die met `Game Over` eindigt, telt in de totalen. Een wedstrijd die door `Restart_Round_*` of een nieuwe
  `Loading map` wordt onderbroken, is **afgebroken** en telt niet. Warmup (alles vóór `Match_Start`) telt niet.
- Ronde = `Round_Start` … `Team "X" triggered "SFUI_Notice_*" (CT "a") (T "b")`; winnaar = kant X, rondenummer = a+b.
- Rondes worden aan een **team** toegekend (halftime): team = de spelers aan de winnende kant op dat moment. Kant van
  een speler: uit zijn teamblok in kill/attack-regels en uit `switched from team`. Zonder spelers.ini: kant in ronde 1 = team
  (CT in ronde 1 = team A).
- **K** = kills op vijanden − teamkills (zoals het CS-scorebord). **Vijandkills** apart vermeld. Zelfmoord en bomdood:
  D+1, K ongewijzigd. Zelfmoord ook in de kolom S. Een teamkill geeft het slachtoffer D+1.
- **A** = `assisted killing` op een vijand (flash-assists niet meegeteld).
- **HS** = headshot-kills op vijanden; HS% = HS / vijandkills.
- **Schade** = alleen aan vijanden, per treffer begrensd op de resterende HP van het slachtoffer in die ronde (start 100,
  reset bij `Round_Start`): effectief = min(damage, HP vóór de treffer). **ADR** = schade / gespeelde rondes.
- Rondes gespeeld = rondes waarin de speler aan CT- of T-kant stond; gewonnen = rondes die zijn kant won.
- Bots tellen onder "BOT" (hier Bert) en staan buiten de spelerstotalen (instelbaar).

## Gouden uitvoer: wedstrijd 1 (de_inferno, 19-12-2026 20:02)

| speler | team | K | vijandkills | D | A | TK | S | HS | HS% | schade | ADR | rondes | gewonnen |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| Martijn (1001) | A | 5 | 5 | 1 | 1 | 0 | 0 | 3 | 60 % | 449 | 112,25 | 4 | 3 |
| Henk (1002) | A | 2 | 2 | 2 | 1 | 0 | 0 | 2 | 100 % | 284 | 71,00 | 4 | 3 |
| Klaas (1003) | B | 2 | 2 | 4 | 0 | 0 | 1 | 2 | 100 % | 200 | 50,00 | 4 | 1 |
| Piet (1004) | B | 0 | 1 | 3 | 0 | 1 | 0 | 1 | 100 % | 97 | 24,25 | 4 | 1 |
| BOT Bert | B | 0 | 0 | 3 | 1 | 0 | 0 | 0 | – | 89 | 22,25 | 4 | 1 |

Schade per ronde (nagerekend): Martijn 130 + 0 + 119 + 200; Henk 170 + 33 + 81 + 0; Klaas 0 + 100 + 0 + 100;
Piet 27 + 70 + 0 + 0 (plus 100 teamschade, niet geteld); Bert 36 + 30 + 23 + 0.
Controle: 10 vijandkills = 10 doden door vijanden; plus 1 teamkill, 1 zelfmoord, 1 bomdood = 13 doden totaal.

**Eindstand: team A 3 – 1 team B, winnaar team A** (Martijn, Henk). Gewonnen wedstrijden: Martijn 1, Henk 1, overige 0.
In de log: `Game Over … score 1:3` (volgorde CT:T, niet geverifieerd) – team A stond toen aan T-kant.

Teamtotalen (zonder bot): A: K 7, D 3, A 2, schade 733. B: K 2 (vijandkills 3), D 7, TK 1, S 1, schade 297.
Met bot erbij voor B: D 10, A 1, schade 386.

MVP's volgens de round_stats-blokken (alleen aanvulling): R1 Henk, R2 Klaas, R3 Martijn (R4 niet gelogd).

## Wedstrijd 2 (afgebroken) en warmup
Telt niet in de totalen. Wel bewaren als "afgebroken": de_inferno, gestart 20:07:01, 1 ronde gespeeld (CT = team B wint),
Klaas en Piet elk 1 kill (HS), Henk en Martijn elk 1 dood. De warmup-kill (Klaas → Martijn, 20:01:00) telt nergens.

De test `TestFixtureGoldenTotals` in `../fixture_test.go` rekent deze tabel na met een minimale afleiding; houd beide gelijk.
