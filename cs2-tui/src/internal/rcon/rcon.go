// Package rcon is een Source-RCON-client voor de CS2-server, met hetzelfde
// gedrag als de RCON-functies in lielolan/LieLoLan-CS2.bat:
// auth (type 3), een leeg type-0-pakket vóór het auth-antwoord (type 2),
// commando's als type 2 en antwoorden die over meerdere pakketten verdeeld
// kunnen zijn (lezen tot een korte stilte).
//
// De client houdt één TCP-verbinding open en verbindt opnieuw na een fout.
// Alle methoden zijn veilig voor gelijktijdig gebruik: Exec-aanroepen lopen
// na elkaar; Connected en Close blokkeren nooit op een lopende Exec.
package rcon

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Pakkettypen van het Source-RCON-protocol.
const (
	TypeResponseValue = 0 // SERVERDATA_RESPONSE_VALUE
	TypeExecCommand   = 2 // SERVERDATA_EXECCOMMAND
	TypeAuthResponse  = 2 // SERVERDATA_AUTH_RESPONSE
	TypeAuth          = 3 // SERVERDATA_AUTH
)

// MaxPacket is de grootste pakketlengte die de client accepteert (zoals de .bat).
const MaxPacket = 1 << 20

var (
	// ErrAuth: de server wees het RCON-wachtwoord af (auth-id -1).
	ErrAuth = errors.New("RCON-wachtwoord klopt niet")
	// ErrClosed: de verbinding is door de server gesloten.
	ErrClosed = errors.New("verbinding gesloten door de server")
	// ErrClientClosed: Close werd aangeroepen terwijl Exec liep.
	ErrClientClosed = errors.New("RCON-verbinding gesloten (Close)")
)

// Packet is één RCON-pakket.
type Packet struct {
	ID   int32
	Type int32
	Body string
}

// Encode maakt de bytes van een pakket: lengte, id, type, body, 0, 0 (little endian).
func (p Packet) Encode() []byte {
	b := make([]byte, 14+len(p.Body))
	binary.LittleEndian.PutUint32(b[0:], uint32(10+len(p.Body)))
	binary.LittleEndian.PutUint32(b[4:], uint32(p.ID))
	binary.LittleEndian.PutUint32(b[8:], uint32(p.Type))
	copy(b[12:], p.Body)
	return b
}

// ReadPacket leest één pakket. Ook gebruikt door de nep-server (rcontest).
func ReadPacket(r io.Reader) (Packet, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Packet{}, err
	}
	return readPacketBody(r, hdr)
}

func readPacketBody(r io.Reader, hdr [4]byte) (Packet, error) {
	n := int32(binary.LittleEndian.Uint32(hdr[:]))
	if n < 10 || n > MaxPacket {
		return Packet{}, fmt.Errorf("ongeldig RCON-pakket (%d bytes)", n)
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return Packet{}, err
	}
	return Packet{
		ID:   int32(binary.LittleEndian.Uint32(data[0:])),
		Type: int32(binary.LittleEndian.Uint32(data[4:])),
		Body: string(data[8 : n-2]),
	}, nil
}

// Client is een RCON-client. Velden na New aanpassen mag, maar niet tijdens een Exec.
type Client struct {
	Addr     string // host:poort
	Password string

	DialTimeout  time.Duration // verbinden (standaard 3 s, zoals de .bat)
	AuthTimeout  time.Duration // wachten op het auth-antwoord (standaard 5 s)
	FirstTimeout time.Duration // wachten op het eerste antwoordpakket (standaard 2,5 s)
	MoreTimeout  time.Duration // stilte die het einde van een antwoord markeert (standaard 400 ms)

	mu     sync.Mutex // houdt Exec-aanroepen na elkaar
	nextID int32      // onder mu
	// Id-vangnet (onder mu, per verbinding): idsOK = de server stuurde een
	// antwoord met ons id terug; pending = een eerder commando kreeg nog geen
	// antwoord (een laat antwoord kan nog komen).
	idsOK, pending bool

	cmu       sync.Mutex // korte sloten: conn en abort (ook voor Close)
	conn      net.Conn
	abort     context.CancelCauseFunc // breekt de lopende Exec af
	connected atomic.Bool
}

// New maakt een client; er wordt pas verbonden bij de eerste Exec.
func New(addr, password string) *Client {
	return &Client{
		Addr: addr, Password: password,
		DialTimeout: 3 * time.Second, AuthTimeout: 5 * time.Second,
		FirstTimeout: 2500 * time.Millisecond, MoreTimeout: 400 * time.Millisecond,
	}
}

// Close sluit de verbinding direct (een volgende Exec verbindt opnieuw).
// Een lopende Exec komt snel terug met ErrClientClosed. Close wacht niet op
// een lopende Exec.
func (c *Client) Close() error {
	c.cmu.Lock()
	defer c.cmu.Unlock()
	if c.abort != nil {
		c.abort(ErrClientClosed)
	}
	return c.dropConn()
}

// closeLocked sluit de verbinding vanuit Exec (onder mu).
func (c *Client) closeLocked() error {
	c.cmu.Lock()
	defer c.cmu.Unlock()
	return c.dropConn()
}

// dropConn sluit de verbinding; onder cmu.
func (c *Client) dropConn() error {
	c.connected.Store(false)
	if c.conn == nil {
		return nil
	}
	err := c.conn.Close()
	c.conn = nil
	return err
}

func (c *Client) curConn() net.Conn {
	c.cmu.Lock()
	defer c.cmu.Unlock()
	return c.conn
}

// Connected meldt of er nu een (geauthenticeerde) verbinding open staat.
// Blokkeert nooit, ook niet tijdens een Exec.
func (c *Client) Connected() bool { return c.connected.Load() }

// Exec stuurt één commando (meerdere commando's gescheiden door ';' mag) en
// geeft de uitvoer terug (alle antwoordpakketten aan elkaar, getrimd).
// Net als in de .bat is het géén fout als er binnen FirstTimeout geen
// antwoord komt of als de server de verbinding na het commando sluit (bij
// een mapwissel): de uitvoer is dan (gedeeltelijk) leeg. Fouten zijn er bij
// verbinden, aanmelden (ErrAuth) en versturen. Een verbinding die
// intussen door de server gesloten is, wordt vóór het versturen vervangen,
// zodat een commando nooit twee keer gaat.
//
// Een commando langer dan MaxCommand bytes wordt op de ';' tussen de
// commando's in delen gesplitst (zie SplitCommand), want CS2 kapt een
// RCON-regel stil af op 511 tekens: de rest (bijv. de changelevel aan het
// eind) zou dan nooit uitgevoerd worden. De delen gaan na elkaar, elk als
// eigen pakket; de uitvoer is die van alle delen samen.
func (c *Client) Exec(parent context.Context, command string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	parts := SplitCommand(command, MaxCommand)
	if len(parts) <= 1 {
		return c.execLocked(parent, command)
	}
	var outs []string
	for _, part := range parts {
		out, err := c.execLocked(parent, part)
		if out != "" {
			outs = append(outs, out)
		}
		if err != nil {
			return strings.Join(outs, "\n"), err
		}
	}
	return strings.Join(outs, "\n"), nil
}

// MaxCommand is de grootste lengte (in bytes) van één RCON-commandoregel die
// de client in één pakket stuurt. CS2 kapt af op 511 tekens (gezien in het
// serverlog van 20-12-2026); 480 laat wat marge.
const MaxCommand = 480

// SplitCommand deelt een regel met commando's (gescheiden door ';') op in
// stukken van hooguit max bytes. Er wordt alleen gesplitst op een ';' buiten
// aanhalingstekens, zodat elk commando heel blijft en de volgorde gelijk
// blijft. Eén commando dat zelf langer is dan max blijft een eigen (te lang)
// stuk. Lege commando's vallen weg. Past alles, dan één stuk: de regel zelf.
func SplitCommand(line string, max int) []string {
	if len(line) <= max {
		return []string{line}
	}
	var out []string
	cur := ""
	for _, cmd := range Statements(line) {
		switch {
		case cur == "":
			cur = cmd
		case len(cur)+2+len(cmd) <= max:
			cur += "; " + cmd
		default:
			out = append(out, cur)
			cur = cmd
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

// Statements deelt een regel op in losse commando's: gesplitst op ';' buiten
// aanhalingstekens, getrimd, zonder lege.
func Statements(line string) []string {
	var out []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	inQuote, start := false, 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuote = !inQuote
		case ';':
			if !inQuote {
				add(line[start:i])
				start = i + 1
			}
		}
	}
	add(line[start:])
	return out
}

// execLocked stuurt één commandoregel als één pakket (onder mu).
func (c *Client) execLocked(parent context.Context, command string) (string, error) {
	if err := parent.Err(); err != nil {
		return "", err
	}
	// Eigen context zodat Close een lopende Exec kan afbreken.
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	c.cmu.Lock()
	c.abort = cancel
	c.cmu.Unlock()
	defer func() {
		c.cmu.Lock()
		c.abort = nil
		c.cmu.Unlock()
	}()

	conn := c.curConn()
	if conn != nil {
		alive, drained := c.aliveLocked(conn)
		if !alive {
			c.closeLocked()
			conn = nil
		} else if drained {
			// Het late antwoord op het open commando is binnen en weggegooid.
			c.pending = false
		}
	}
	if conn == nil {
		var err error
		if conn, err = c.connectLocked(ctx); err != nil {
			return "", err
		}
	}
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	defer stop()

	c.nextID++
	if c.nextID < 10 {
		c.nextID = 10
	}
	id := c.nextID
	conn.SetWriteDeadline(time.Now().Add(c.dialTimeout()))
	if _, err := conn.Write(Packet{ID: id, Type: TypeExecCommand, Body: command}.Encode()); err != nil {
		c.closeLocked()
		return "", c.wrap(ctx, fmt.Errorf("versturen mislukt: %w", err))
	}
	var buf []byte
	got, seen := false, false
	timeout := c.FirstTimeout
	// Vangnet: de .bat kijkt niet naar het id. Stuurt de server een ander id
	// terug, dan tellen type-0-pakketten toch mee, maar alleen zolang de
	// server nog nooit ons id terugstuurde en er geen eerder commando
	// openstaat (anders kan het een laat antwoord daarop zijn).
	loose := !c.idsOK && !c.pending
	defer func() {
		// Iets ontvangen (ook weggegooid) = eventuele eerdere antwoorden zijn
		// binnen; niets ontvangen = dit commando staat nog open.
		c.pending = !got && !seen
	}()
	for {
		if errors.Is(context.Cause(ctx), ErrClientClosed) {
			c.closeLocked()
			return "", ErrClientClosed
		}
		p, ok, err := c.readWithTimeout(conn, timeout)
		if err != nil {
			// Verbinding weg na het versturen (bijv. mapwissel): geen fout.
			c.closeLocked()
			if errors.Is(context.Cause(ctx), ErrClientClosed) {
				return "", ErrClientClosed
			}
			if ctx.Err() != nil && !got {
				return "", context.Cause(ctx)
			}
			return trim(buf), nil
		}
		if !ok { // stilte: einde van het antwoord
			if ctx.Err() != nil && !got {
				return "", context.Cause(ctx)
			}
			return trim(buf), nil
		}
		switch {
		case p.ID == id:
			c.idsOK = true
		case loose && p.Type == TypeResponseValue:
			// Afwijkend id, via het vangnet geaccepteerd.
		default: // laat antwoord op een eerder commando: negeren
			seen = true
			continue
		}
		got = true
		buf = append(buf, p.Body...)
		timeout = c.MoreTimeout
	}
}

// aliveLocked kijkt of de open verbinding nog werkt en gooit late
// antwoorden weg (drained). alive=false: gesloten of in de war, opnieuw verbinden.
func (c *Client) aliveLocked(conn net.Conn) (alive, drained bool) {
	for i := 0; i < 64; i++ {
		_, ok, err := c.readWithTimeout(conn, 5*time.Millisecond)
		if err != nil {
			return false, drained
		}
		if !ok {
			return true, drained
		}
		drained = true
	}
	return false, drained
}

// readWithTimeout leest een pakket. ok=false zonder fout betekent: er kwam
// binnen de tijd geen enkel byte (de verbinding is nog in orde).
func (c *Client) readWithTimeout(conn net.Conn, d time.Duration) (Packet, bool, error) {
	conn.SetReadDeadline(time.Now().Add(d))
	var hdr [4]byte
	n, err := io.ReadFull(conn, hdr[:])
	if err != nil {
		if n == 0 && errors.Is(err, os.ErrDeadlineExceeded) {
			return Packet{}, false, nil
		}
		return Packet{}, false, err
	}
	// Rest van het pakket: ruimer de tijd geven.
	conn.SetReadDeadline(time.Now().Add(c.AuthTimeout))
	p, err := readPacketBody(conn, hdr)
	if err != nil {
		return Packet{}, false, err
	}
	return p, true, nil
}

func (c *Client) connectLocked(ctx context.Context) (net.Conn, error) {
	d := net.Dialer{Timeout: c.dialTimeout()}
	conn, err := d.DialContext(ctx, "tcp", c.Addr)
	if err != nil {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		return nil, fmt.Errorf("geen verbinding met %s (draait de server, klopt het IP en staat de firewall open?): %w", c.Addr, err)
	}
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	defer stop()
	conn.SetDeadline(time.Now().Add(c.AuthTimeout))
	if _, err := conn.Write(Packet{ID: 1, Type: TypeAuth, Body: c.Password}.Encode()); err != nil {
		conn.Close()
		return nil, c.wrap(ctx, err)
	}
	// Eerst komt meestal een leeg type-0-pakket, daarna het auth-antwoord (type 2).
	for i := 0; i < 4; i++ {
		p, err := ReadPacket(conn)
		if err != nil {
			conn.Close()
			if errors.Is(err, io.EOF) || isReset(err) {
				// Sommige servers sluiten direct bij een fout wachtwoord.
				return nil, c.wrap(ctx, ErrClosed)
			}
			return nil, c.wrap(ctx, err)
		}
		if p.Type != TypeAuthResponse {
			continue
		}
		if p.ID == -1 {
			conn.Close()
			return nil, ErrAuth
		}
		conn.SetDeadline(time.Time{})
		c.cmu.Lock()
		defer c.cmu.Unlock()
		if ctx.Err() != nil { // Close of annulering tijdens het aanmelden
			conn.Close()
			return nil, context.Cause(ctx)
		}
		c.conn = conn
		c.connected.Store(true)
		c.idsOK, c.pending = false, false
		return conn, nil
	}
	conn.Close()
	return nil, errors.New("geen auth-antwoord van de server")
}

func (c *Client) dialTimeout() time.Duration {
	if c.DialTimeout <= 0 {
		return 3 * time.Second
	}
	return c.DialTimeout
}

// wrap geeft de contextfout terug als die de oorzaak is.
func (c *Client) wrap(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

func isReset(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && !op.Timeout()
}

func trim(b []byte) string {
	// Zoals .Trim() in de .bat: witruimte aan beide kanten weg.
	s := string(b)
	i, j := 0, len(s)
	for i < j && isSpace(s[i]) {
		i++
	}
	for j > i && isSpace(s[j-1]) {
		j--
	}
	return s[i:j]
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == 0 }
