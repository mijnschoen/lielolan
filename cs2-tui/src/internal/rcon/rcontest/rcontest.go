// Package rcontest is een nep-RCON-server voor tests: hij legt de ontvangen
// commando's vast en geeft gescripte antwoorden. Hij gedraagt zich als een
// Source-server: na de auth eerst een leeg type-0-pakket, dan het
// auth-antwoord (id -1 bij een fout wachtwoord).
package rcontest

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"lielolan/cs2tui/internal/rcon"
)

// Reply is één gescript antwoord op een commando.
type Reply struct {
	Packets []string      // antwoordpakketten (meerdere = multi-packet); nil = één leeg pakket
	Drop    bool          // verbinding sluiten zonder antwoord (server laadt een map)
	Silent  bool          // geen antwoord sturen, verbinding open laten
	Delay   time.Duration // wachten vóór het antwoord
}

// Text is een antwoord met één pakket.
func Text(s string) Reply { return Reply{Packets: []string{s}} }

// Multi is een antwoord verdeeld over meerdere pakketten.
func Multi(parts ...string) Reply { return Reply{Packets: parts} }

// Drop sluit de verbinding zonder antwoord.
var Drop = Reply{Drop: true}

// Silent stuurt niets terug.
var Silent = Reply{Silent: true}

// StatusText is het standaardantwoord op "status".
const StatusText = "hostname: LieLoLan\nversion : 1.0.0.0\nmap     : de_dust2\nplayers : 0 humans, 0 bots (12 max)"

// Server is de nep-server.
type Server struct {
	Password string

	ln       net.Listener
	mu       sync.Mutex
	cmds     []string
	scripts  map[string][]Reply
	auths    int
	authFail int
	conns    map[net.Conn]struct{}
	wg       sync.WaitGroup
	fixedID  *int32
	status   string
	maxLine  int
}

// MaxLine is hoeveel tekens van een commandoregel een echte CS2-server
// uitvoert; de rest valt stil weg (gezien in het serverlog van 20-12-2026).
// De nep-server doet hetzelfde, tenzij SetMaxLine iets anders zet.
const MaxLine = 511

// SetMaxLine zet de afkaplengte van commandoregels (0 = MaxLine, <0 = nooit).
func (s *Server) SetMaxLine(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maxLine = n
}

// SetStatus vervangt het standaardantwoord op "status" (leeg = StatusText).
func (s *Server) SetStatus(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = text
}

// SetReplyID laat de server alle commando-antwoorden met dit vaste id sturen
// in plaats van het id van het commando (zoals een afwijkende server).
func (s *Server) SetReplyID(id int32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fixedID = &id
}

func (s *Server) replyID(id int32) int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fixedID != nil {
		return *s.fixedID
	}
	return id
}

// Start start een server op 127.0.0.1 met een willekeurige poort.
func Start(password string) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{Password: password, ln: ln, scripts: map[string][]Reply{}, conns: map[net.Conn]struct{}{}}
	s.wg.Add(1)
	go s.accept()
	return s, nil
}

// Addr is host:poort van de server.
func (s *Server) Addr() string { return s.ln.Addr().String() }

// Close stopt de server en sluit alle verbindingen.
func (s *Server) Close() {
	s.ln.Close()
	s.DropAll()
	s.wg.Wait()
}

// DropAll sluit alle open verbindingen (bijv. een herstart van de server).
func (s *Server) DropAll() {
	s.mu.Lock()
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
}

// On zet antwoorden klaar voor een exact commando; ze worden op volgorde
// gebruikt. Daarna geldt weer het standaardantwoord.
func (s *Server) On(command string, replies ...Reply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scripts[command] = append(s.scripts[command], replies...)
}

// Commands geeft alle ontvangen commando's in volgorde (ook die zonder antwoord).
func (s *Server) Commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.cmds...)
}

// CommandsExcept geeft de commando's zonder de opgegeven (bijv. "status").
func (s *Server) CommandsExcept(skip ...string) []string {
	var out []string
	for _, c := range s.Commands() {
		keep := true
		for _, k := range skip {
			if c == k {
				keep = false
			}
		}
		if keep {
			out = append(out, c)
		}
	}
	return out
}

// Auths geeft het aantal geslaagde en mislukte aanmeldingen.
func (s *Server) Auths() (ok, failed int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.auths, s.authFail
}

func (s *Server) accept() {
	defer s.wg.Done()
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns[c] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go s.serve(c)
	}
}

func (s *Server) serve(c net.Conn) {
	defer s.wg.Done()
	defer func() {
		c.Close()
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
	}()
	authed := false
	for {
		p, err := rcon.ReadPacket(c)
		if err != nil {
			return
		}
		switch {
		case p.Type == rcon.TypeAuth:
			// Echte Source-servers sturen eerst een leeg type-0-pakket.
			c.Write(rcon.Packet{ID: p.ID, Type: rcon.TypeResponseValue}.Encode())
			s.mu.Lock()
			if p.Body == s.Password {
				authed = true
				s.auths++
			} else {
				s.authFail++
			}
			s.mu.Unlock()
			id := p.ID
			if !authed {
				id = -1
			}
			c.Write(rcon.Packet{ID: id, Type: rcon.TypeAuthResponse}.Encode())
		case p.Type == rcon.TypeExecCommand && authed:
			r := s.next(p.Body)
			if r.Delay > 0 {
				time.Sleep(r.Delay)
			}
			if r.Drop {
				return
			}
			if r.Silent {
				continue
			}
			pk := r.Packets
			if pk == nil {
				pk = []string{""}
			}
			rid := s.replyID(p.ID)
			for _, b := range pk {
				c.Write(rcon.Packet{ID: rid, Type: rcon.TypeResponseValue, Body: b}.Encode())
			}
		default:
			return
		}
	}
}

func (s *Server) next(cmd string) Reply {
	s.mu.Lock()
	defer s.mu.Unlock()
	if max := s.maxLine; max >= 0 {
		if max == 0 {
			max = MaxLine
		}
		if len(cmd) > max {
			cmd = cmd[:max]
		}
	}
	s.cmds = append(s.cmds, cmd)
	if q := s.scripts[cmd]; len(q) > 0 {
		s.scripts[cmd] = q[1:]
		return q[0]
	}
	if cmd == "status" {
		if s.status != "" {
			return Text(s.status)
		}
		return Text(StatusText)
	}
	if strings.HasPrefix(cmd, "echo ") {
		return Text(strings.TrimPrefix(cmd, "echo "))
	}
	return Reply{}
}

// String is handig in testmeldingen.
func (s *Server) String() string { return fmt.Sprintf("rcontest(%s)", s.Addr()) }

// Flatten zet commandoregels om in losse commando's (zie rcon.Statements),
// zodat tests niet afhangen van hoe de client lange regels in pakketten deelt.
func Flatten(cmds ...[]string) []string {
	var out []string
	for _, list := range cmds {
		for _, c := range list {
			out = append(out, rcon.Statements(c)...)
		}
	}
	return out
}
