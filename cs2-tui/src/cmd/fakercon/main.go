// fakercon is een nep-CS2-RCON-server om lielolan-cs2 thuis zonder CS2 te
// proberen. Hij gedraagt zich als internal/rcon/rcontest (leeg type-0-pakket
// vóór het auth-antwoord, id -1 bij een fout wachtwoord), maar luistert op een
// vaste poort en schrijft elk ontvangen commando naar stdout.
//
// Gebruik:
//
//	go run ./cmd/fakercon -port 27015 -password geheim [-status status.txt] [-drop changelevel]
//
// -status: bestand met de uitvoer van "status" (wordt bij elk commando opnieuw
// gelezen, dus je kunt het tijdens het draaien aanpassen; standaard de tekst
// van rcontest). -drop: verbinding sluiten na een commando dat met deze tekst
// begint (zoals een echte server die een map laadt).
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"lielolan/cs2tui/internal/rcon"
	"lielolan/cs2tui/internal/rcon/rcontest"
)

func main() {
	host := flag.String("host", "127.0.0.1", "adres om op te luisteren (0.0.0.0 = alle netwerkkaarten)")
	port := flag.Int("port", 27015, "RCON-poort")
	password := flag.String("password", "lielo1234", "RCON-wachtwoord")
	statusFile := flag.String("status", "", "bestand met de uitvoer van \"status\" (leeg = standaardtekst)")
	drop := flag.String("drop", "", "verbinding sluiten na een commando dat hiermee begint (bijv. changelevel)")
	flag.Parse()

	ln, err := net.Listen("tcp", net.JoinHostPort(*host, fmt.Sprint(*port)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakercon:", err)
		os.Exit(1)
	}
	logf("nep-RCON luistert op %s (wachtwoord %q)", ln.Addr(), *password)
	s := &fake{password: *password, statusFile: *statusFile, drop: *drop}
	for {
		c, err := ln.Accept()
		if err != nil {
			fmt.Fprintln(os.Stderr, "fakercon:", err)
			os.Exit(1)
		}
		go s.serve(c)
	}
}

var outMu sync.Mutex

func logf(format string, args ...any) {
	outMu.Lock()
	defer outMu.Unlock()
	fmt.Printf("%s %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

type fake struct {
	password, statusFile, drop string
}

func (s *fake) serve(c net.Conn) {
	defer c.Close()
	remote := c.RemoteAddr().String()
	logf("[%s] verbonden", remote)
	authed := false
	for {
		p, err := rcon.ReadPacket(c)
		if err != nil {
			logf("[%s] verbinding dicht", remote)
			return
		}
		switch {
		case p.Type == rcon.TypeAuth:
			c.Write(rcon.Packet{ID: p.ID, Type: rcon.TypeResponseValue}.Encode())
			id := p.ID
			authed = p.Body == s.password
			if authed {
				logf("[%s] aangemeld", remote)
			} else {
				id = -1
				logf("[%s] FOUT wachtwoord %q", remote, p.Body)
			}
			c.Write(rcon.Packet{ID: id, Type: rcon.TypeAuthResponse}.Encode())
		case p.Type == rcon.TypeExecCommand && authed:
			logf("CMD %s", p.Body)
			if s.drop != "" && strings.HasPrefix(p.Body, s.drop) {
				logf("[%s] verbinding gesloten (-drop)", remote)
				return
			}
			c.Write(rcon.Packet{ID: p.ID, Type: rcon.TypeResponseValue, Body: s.reply(p.Body)}.Encode())
		default:
			logf("[%s] onverwacht pakket (type %d), verbinding dicht", remote, p.Type)
			return
		}
	}
}

func (s *fake) reply(cmd string) string {
	switch {
	case cmd == "status":
		if s.statusFile != "" {
			if b, err := os.ReadFile(s.statusFile); err == nil {
				return strings.ReplaceAll(string(b), "\r\n", "\n")
			}
		}
		return rcontest.StatusText
	case strings.HasPrefix(cmd, "echo "):
		return strings.TrimPrefix(cmd, "echo ")
	}
	return ""
}
