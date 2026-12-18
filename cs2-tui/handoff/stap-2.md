# Stap 2 – store + ingest  (18-12-2026, bouwagent stap 2)
## Gebouwd
- `src/internal/store/store.go`
  - `type RawLine struct { Time time.Time /* origineel, met ms indien aanwezig */; HasMillis bool; Text string /* zonder prefix */; N int; Source string }`. Bronnen: `SourceFile "file"`, `SourceHTTP "http"`, `SourceManual "manual"` (leeg → manual).
  - `type Record struct { Key; Seq int64 /* aankomstvolgorde, 1-based, loopt door na herladen */; Time; HasMillis; Text; N; Source; Server; Received time.Time }` + `Second() time.Time`. JSON-velden kort (`k, i, time, ms, t, n, src, srv, rcv`).
  - `Key(serverID, t, text, n) string` = sha1-hex van `serverID|<t afgekapt op s, wandklok "2006-01-02 15:04:05">|text|n`. Ms en bron tellen niet mee; de wandklok-notatie maakt de sleutel onafhankelijk van de tijdzone-offset.
  - `Open(dir)` (serverID "lielolan") / `OpenServer(dir, serverID)`; `Append([]RawLine) (added int, err error)`; `All() []Record` (kopie, gesorteerd op (seconde, Seq), gecachet tot de volgende Append); `Len()`, `Version() uint64`, `Changed() <-chan struct{}` (wordt gesloten bij de volgende Append die iets toevoegt; daarna opnieuw opvragen), `Recovered() (skippedLines int, trimmedBytes int64)`, `ServerID()`, `Path()`, `Close()`.
  - `type Sequencer` (zero value bruikbaar): `Next(t, text) int` geeft `n` voor één geordende stroom; vergeet seconden > 10 min ouder dan de nieuwste.
  - `events.jsonl`: append-only, één `Write` + `fsync` per batch, onder één mutex (thread-safe). Bij `Open`: een afgebroken laatste regel (geen `\n` of ongeldige JSON) wordt genegeerd en weggeknipt (`Truncate` + `Sync`); een kapotte regel middenin wordt overgeslagen en geteld.
- `src/internal/ingest/ingest.go`
  - `New(st) *Ingester`; veld `OnNew func(added int)` (aangeroepen buiten locks als er regels bij zijn gekomen).
  - `ImportFile(path) (int, error)`, `ImportDir(dir) (int, error)` (alle `*.log`, gesorteerd op naam, als één stroom). Leest het hele bestand elke keer opnieuw; een onafgemaakte laatste regel (zonder `\n`) wordt overgeslagen en bij de volgende import meegenomen. Regels zonder geldige prefix (console) vallen weg. Meerregelige round_stats-blokken worden gewoon als ruwe regels opgeslagen.
  - `HTTPHandler(secret) http.Handler`: alleen `POST /log/<secret>` (of `/log` bij een leeg geheim; een slash aan het eind mag). Antwoordt **altijd 200**; op een ander pad of met een andere methode wordt niets opgeslagen (`HTTPRejected++`). Body max. 16 MB.
  - `IngestHTTPBody(body []byte) (int, error)`: dezelfde verwerking zonder HTTP (voor tests en voor gesimuleerde chatregels in stap 7).
  - `Status() Status{HTTPLastAt, HTTPPosts, HTTPLines, HTTPAdded, HTTPRejected, HTTPErrors, FileLastAt, FileAdded, LastLineAt /* logtijd nieuwste regel */, LastError, LastErrorTime}` voor de statusbalk.

## Testen
- `cd cs2-tui && ./build.sh all` slaagt (vet, alle tests, windows-exe). Ook met `go test -race ./internal/store ./internal/ingest` groen.
- `internal/store` (6 tests): sleutel negeert ms/bron en verschilt op server/seconde/tekst/n; dedup binnen en tussen batches + persistentie + Seq na herladen; afgebroken laatste regel (zonder newline en met ongeldige JSON) wordt weggeknipt en daarna gaat Append goed; kapotte regel middenin; gelijktijdige Append (8 goroutines, gedeelde regels één keer); Sequencer incl. opschonen.
- `internal/ingest` (13 tests) met `internal/logline/testdata/match1.log` (222 regels) en `match1.http.txt` (3 POSTs): alleen bestand = 222; alleen HTTP = 222; HTTP → bestand voegt 0 toe (originelen met ms blijven); bestand → HTTP voegt 0 toe; dezelfde POST twee keer (en een oude POST later opnieuw) → 222 en de stroomontdubbeling vangt ze af; drie keer importeren en na heropenen → 0 nieuw; de twee identieke Piet-`say "!1"`-regels om 20:06:45 blijven er twee (bestand en HTTP); seconde 20:06:45 verdeeld over twee POSTs → zelfde `n` als het bestand; twee identieke regels met dezelfde ms in één batch = 2, opnieuw verzonden = 0; fout pad/GET → 200 en niets opgeslagen; groeiend bestand (in stukken van 997 bytes, regels half afgebroken, na elk stuk importeren) = 222; `ImportDir` met twee bestanden (CRLF, consoleruis, .txt genegeerd) = 222 en daarna idempotent; Changed/Version; gelijktijdige POSTs.

## Beslissingen en afwijkingen van PLAN.md
- **Volgnummer `n` (deterministisch per bronstroom)**: `n` wordt niet door de store bepaald, maar door de ingest per stroom met een `store.Sequencer` (teller per (seconde, tekst)):
  - **Bestand**: elke import leest het bestand vanaf het begin met een verse Sequencer; `ImportDir` gebruikt één Sequencer voor alle bestanden in naamvolgorde. Een groeiend bestand dat opnieuw wordt ingelezen geeft dus steeds dezelfde `n` voor dezelfde regels (een half geschreven laatste regel telt niet mee).
  - **HTTP**: één Sequencer voor de hele levensduur van de Ingester, over alle POSTs heen; een seconde die over twee POSTs is verdeeld, telt dus door. De stroomontdubbeling (tijd-met-ms + tekst) gebeurt **vóór** het tellen, zodat een opnieuw verzonden batch de teller niet ophoogt. Die ontdubbeling telt per (ms, tekst) het aantal in één batch: voorkomen *i* in een nieuwe batch is een herhaling als een eerdere batch er al meer dan *i* had. Zo blijven twee echte identieke regels met dezelfde ms in één batch er twee.
  - POSTs worden achter één mutex verwerkt (volgorde van de stroom).
- `Append` geeft ook een `error` terug (schijffout); bij een fout wordt niets in het geheugen opgenomen.
- `ingest` werkt met een `Ingester`-object (`New(st)`) i.p.v. losse functies, omdat de HTTP-stroomstatus en de Status gedeeld moeten worden.
- Synthetische regels (bijv. `LIELO_MANUAL` in stap 7): `store.Append` met `Source: store.SourceManual`, een eigen tijd en `N` (bijv. 0, of een eigen Sequencer), of via `IngestHTTPBody` in HTTP-formaat.

## Niet geverifieerd / aannames
- Restrisico's voor `n` (zeer zeldzaam, gevolg hooguit één dubbele regel): (1) de HTTP-stroom begint/herstart (tool herstart) midden in een seconde met identieke regels (PLAN §1.6); (2) identieke (seconde, tekst) verdeeld over twee logbestanden: `ImportFile` op één bestand telt anders dan `ImportDir`/HTTP; (3) POSTs die gelijktijdig en in omgekeerde volgorde binnenkomen terwijl dezelfde seconde+tekst over beide verdeeld is.
- Een logbestand waarvan de laatste regel nooit een `\n` krijgt, verliest die regel (CS2 sluit regels af met `\n`; niet geverifieerd).
- Of Windows het lezen toestaat van een `.log` dat CS2 nog open heeft (Go opent met FILE_SHARE_READ|WRITE; de share-modus van CS2 is onbekend). Test thuis.
- Stroomontdubbeling en Sequencer onthouden 10 min; een batch die later dan 10 min opnieuw wordt verzonden, wordt alleen nog door de sleutel van de store tegengehouden (wat bijna altijd genoeg is).

## Open punten en aanwijzingen voor de volgende stap
- Stap 3: lees `st.All()` (al gesorteerd op (seconde, Seq)); parse de tekst met `logline.ParseText(r.Text)`, tijd = `r.Time`. Voer JSON-fragmenten op volgorde aan één `RoundStatsAssembler`.
- Stap 6: `in := ingest.New(st)`; `http.Handle("/", in.HTTPHandler(secret))` (de handler controleert het pad zelf); wacht in een `tea.Cmd` op `st.Changed()` of poll `st.Version()` elke seconde; statusbalk uit `in.Status()` (`HTTPLastAt`) en `st.Recovered()` voor een melding na herstel.
- `gofmt -l` meldt `internal/logline/parse_test.go` (stap 1, niet door mij gewijzigd).

## Controle
(controle-agent stap 2, 18-12-2026; code niet gewijzigd)

**Uitgevoerd:** `./build.sh all` groen (vet, tests, windows-exe 4,6 MB); `go test -race ./internal/store/... ./internal/ingest/...` groen; `gofmt -l` op beide pakketten leeg. Daarnaast tijdelijke extra tests in een kopie van de module buiten de repo (inmiddels verwijderd):
- Tool start halverwege: HTTP vanaf regel 1/50/100/166/167/168/200 van de fixture (ook precies tussen de twee Piet-`say "!1"`-regels van 20:06:45), daarna 2× het bestand → steeds 222, Piet 2×. Het restrisico uit PLAN §1.6 valt in de praktijk mee: de HTTP-regel krijgt dan `n=0` en botst met de eerste bestandsregel, maar het bestand voegt de tweede (`n=1`) toe, dus het **aantal** klopt; alleen de bewaarde ms-tijd/bron van die ene regel is van de "verkeerde" kopie.
- 200 willekeurige reeksen gedeeltelijk overlappende POSTs (0–20 regels overlap, elke grens, ook midden in een seconde) → altijd 222, daarna bestand voegt 0 toe.
- Herstart van de tool (nieuwe Store+Ingester op dezelfde map) en CS2 stuurt opnieuw vanaf regels 100/120/166/167 → geen dubbelen; met het bestand erbij 222.
- Rommel: 2000 POSTs met willekeurige bytes (met en zonder geldige/ongeldige prefix) → altijd 200, geen panic, geen hang. Body > 16 MB → 200, wordt afgekapt.
- `events.jsonl` midden in een record afgeknipt → Open knipt 160 bytes weg, 221 regels over, opnieuw importeren voegt precies 1 toe.
- Concurrency: één mutex rond schrijven + `fsync`; `Changed()` wordt onder de lock gesloten en vervangen (geen lek, geen dubbele close); `OnNew` buiten locks; race-detector schoon.

**Oordeel: 0 blokkerend, 1 moet, 5 mag.** De harde eis (bestand en HTTP dezelfde sleutels, idempotent opnieuw inlezen, opnieuw verzonden/overlappende POSTs) is gehaald.

**Moet**
1. *Schrijffout laat een halve regel achter die de volgende batch beschadigt.* Bij een fout in `Append` (`Write`/`Sync`, bijv. schijf vol) blijft de bestandsoffset na de gedeeltelijk geschreven bytes staan. De volgende geslaagde `Append` schrijft er direct achter, zodat de halve regel en het eerste nieuwe record één ongeldige JSON-regel worden. Die wordt bij de volgende `Open` als "kapot middenin" overgeslagen: dat record is dan weg, terwijl het in het geheugen wel stond. Komt het alleen via HTTP binnen, dan is het definitief kwijt, ook omdat de stroomontdubbeling (`seen`) en de `Sequencer` al zijn bijgewerkt en een herzending dus wordt weggefilterd. Herstel (klein): onthoud de offset vóór het schrijven en doe bij een fout `Truncate(off)` + `Seek(off)`. Dit kan eventueel samen met punt 3 hieronder.

**Mag**
2. *Volgorde binnen de grensseconde.* Begint de HTTP-stroom midden in een seconde en wordt het bestand later ingelezen, dan geeft `All()` binnen die ene seconde eerst de HTTP-regels en daarna de eerdere bestandsregels (getest: bestand A,B,C; HTTP vanaf B → `[B A C]`). Dat geldt alleen voor die ene seconde en is voor stap 3 waarschijnlijk onschadelijk, maar stap 3 moet er niet van uitgaan dat de volgorde binnen een seconde altijd strikt klopt.
3. *Stroomstatus wordt bijgewerkt vóór het opslaan.* `seen`/`seq` veranderen ook als `st.Append` faalt. Gevolg: zie punt 1. Optioneel: bij een fout `seen` niet bijwerken.
4. *`ImportFile` per los bestand onderschat.* Twee logbestanden met dezelfde (seconde, tekst): `ImportDir` en HTTP geven 4 regels, `ImportFile(b)` + `ImportFile(a)` los geeft er 3 (eentje gaat verloren, er komt er geen bij). Dat staat als restrisico (2) beschreven. Aanwijzing voor stap 6: gebruik in de UI altijd `ImportDir`, niet `ImportFile` per bestand.
5. *Identieke regels met dezelfde ms, verdeeld over twee POSTs* (zonder herzending) worden als herzending gezien: 2 → 1. Bij echte CS2-data is dat onwaarschijnlijk, want regels in één frame hebben verschillende tekst (round_stats-regels zijn uniek per speler). Documenteren als restrisico is genoeg.
6. *Body > 16 MB*: de laatste regel wordt afgekapt opgeslagen (getest: 1 afgekapte regel). CS2-posts zijn klein, dus geen praktisch probleem. `splitParse` controleert `sc.Err()` niet; een regel > 16 MB in een bestand zou de rest van dat bestand stil overslaan (theoretisch).

Voor stap 6 (geen fout in stap 2): de `http.Server` moet zelf `ReadHeaderTimeout`/`ReadTimeout` krijgen. De handler leest de body tot 16 MB in het geheugen; gelijktijdige POSTs wachten op `httpMu`, wat bedoeld is.

## Herstel
(herstel-agent stap 2, 18-12-2026)

- **Moet 1 – schrijffout:** `Store` onthoudt de eindoffset van het laatste volledig opgeslagen record (`end`). Faalt `Write` of `Sync` in `Append`, dan `Truncate(end)` + `Seek(end)`; lukt dat niet, dan probeert de volgende `Append` het eerst opnieuw (en faalt anders zonder te schrijven). Sleutels, records en `Seq` worden pas na een geslaagde `Write`+`Sync` bijgewerkt, dus een nieuwe poging slaat de batch alsnog op. Test: `TestWriteErrorLeavesNoPartialLine` (nep-bestand dat half schrijft of `Sync` laat falen; daarna geen halve regel, herhaling slaat alles op, heropenen geeft 0 overgeslagen/0 geknipt).
- **Mag 2 – volgorde binnen de seconde:** nieuw veld `Record.Ord` (JSON `"o"`, float). Normaal `Ord = Seq`; een nieuwe regel die in de batch (bronvolgorde) vóór een al opgeslagen regel van dezelfde seconde staat, krijgt een `Ord` tussen zijn voorganger en die opvolger. `All()` sorteert op (seconde, `Ord`, `Seq`). Oude bestanden zonder `"o"` krijgen bij het laden `Ord = Seq`. Tests: `TestOrderWithinSecondFollowsSource` (store, ook na heropenen) en `TestOrderWhenStreamStartsMidSecond` (ingest: HTTP vanaf regel 1/3/50/100/166/167/168/200, daarna het bestand → `All()` gelijk aan de bestandsvolgorde). Stap 3 mag dus rekenen op (seconde, bronvolgorde), mits een bron haar regels in volgorde aanlevert.
- **Mag 3 – stroomstatus en body-limiet:** `seen`/`newest` worden pas na een geslaagde `Append` bijgewerkt; bij een fout worden de `Sequencer.Next`-aanroepen teruggedraaid (nieuw: `Sequencer.Undo`). Een herzending na een opslagfout komt dus alsnog binnen (`TestStoreErrorThenResendIsStored`). Body > 16 MB: alleen volledige regels tot de limiet worden opgeslagen, de afgekapte laatste regel niet; nog steeds 200 (`TestOversizedBodyKeepsOnlyCompleteLines`).
- Niet gedaan (bewust): mag 4, 5 en de rest van 6 (`sc.Err()` in `splitParse`). **Voor stap 6: de UI moet `ImportDir` gebruiken, niet losse `ImportFile` per bestand** (zie mag 4).
- `./build.sh all` groen; `go test -race` op store en ingest groen.
