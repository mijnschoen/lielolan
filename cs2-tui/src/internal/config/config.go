// Package config leest en schrijft lielo-cs2.ini, compatibel met
// lielolan/LieLoLan-CS2.bat: regels "Sleutel=Waarde", sleutels zonder
// hoofdlettergevoeligheid, waarde getrimd. Onbekende sleutels, commentaar en
// de volgorde blijven bij het schrijven behouden.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// FileName is de naam van het ini-bestand (naast de exe en de .bat).
const FileName = "lielo-cs2.ini"

// Rollen van de tool.
const (
	RoleStats   = "stats"     // statistiek-pc: HTTP-listener + logsetup
	RoleControl = "bediening" // alleen RCON-bediening
)

// Standaardwaarden.
const (
	DefaultServer     = "127.0.0.1"
	DefaultPort       = 27015
	DefaultTeam1      = "Team A"
	DefaultTeam2      = "Team B"
	DefaultListenPort = 27080
	DefaultDataDir    = "lielolan-data"
	DefaultServerID   = "lielolan"
)

// Config is de inhoud van lielo-cs2.ini.
type Config struct {
	Server   string // IP of naam van de CS2-server
	Port     int    // RCON/gamepoort
	Password string // RCON-wachtwoord
	Team1    string // begint als CT
	Team2    string // begint als T

	Role       string // RoleStats of RoleControl
	ListenPort int    // poort van de HTTP-logontvanger
	ListenHost string // adres in de log-URL; leeg = automatisch
	Secret     string // geheim pad: /log/<Secret>
	Demo       bool   // GOTV-demo's opnemen
	DataDir    string // map voor events.jsonl e.d. (relatief = naast de exe)
	ServerID   string // deel van de ontdubbelingssleutel
	// StartImport: bij de start de lokale CS2-logbestanden inlezen (standaard
	// aan; met het kruisbron-vangnet in store). Uit = nood-workaround als de
	// thuistest verdubbeling laat zien; I in het Log blijft werken.
	StartImport bool

	lines []string // oorspronkelijke regels (voor behoud bij schrijven)
}

// Keys zijn de sleutels die deze tool beheert, in schrijfvolgorde.
var Keys = []string{"Server", "Port", "Password", "Team1", "Team2", "Role", "ListenPort", "ListenHost", "Secret", "Demo", "DataDir", "ServerID", "StartImport"}

var reLine = regexp.MustCompile(`^\s*(\w+)\s*=\s*(.*)$`) // zelfde patroon als Get-Cfg in de .bat

// Default geeft een config met standaardwaarden en een nieuw wachtwoord en geheim.
func Default() *Config {
	c := &Config{
		Server: DefaultServer, Port: DefaultPort, Team1: DefaultTeam1, Team2: DefaultTeam2,
		Role: RoleStats, ListenPort: DefaultListenPort, DataDir: DefaultDataDir, ServerID: DefaultServerID,
		StartImport: true,
	}
	c.fillMissing()
	return c
}

// Load leest het bestand. Bestaat het niet, dan komen er standaardwaarden
// (zonder fout). Een leeg wachtwoord wordt, net als in de .bat,
// "lielo" + 4 cijfers; een leeg geheim wordt willekeurig.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(string(data))
}

// Parse leest de inhoud van een ini-bestand.
func Parse(text string) (*Config, error) {
	c := &Config{
		Server: DefaultServer, Port: DefaultPort, Team1: DefaultTeam1, Team2: DefaultTeam2,
		Role: RoleStats, ListenPort: DefaultListenPort, DataDir: DefaultDataDir, ServerID: DefaultServerID,
		StartImport: true,
	}
	text = strings.TrimPrefix(text, "\xef\xbb\xbf")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	c.lines = strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(c.lines) == 1 && c.lines[0] == "" {
		c.lines = nil
	}
	var errs []error
	roleSet, statsKey := false, false
	for i, l := range c.lines {
		m := reLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		key, v := m[1], strings.TrimSpace(m[2])
		bad := func() { errs = append(errs, fmt.Errorf("regel %d: ongeldige waarde voor %s: %q", i+1, key, v)) }
		switch strings.ToLower(key) {
		case "server":
			c.Server = v
		case "port":
			if n, ok := parsePort(v); ok {
				c.Port = n
			} else if v != "" {
				bad()
			}
		case "password":
			c.Password = v
		case "team1":
			c.Team1 = v
		case "team2":
			c.Team2 = v
		case "role":
			if r, ok := parseRole(v); ok {
				c.Role, roleSet = r, true
			} else if v != "" {
				bad()
			}
		case "stats": // "stats=uit" (PLAN.md) = alleen bediening
			statsKey = true
			if !roleSet {
				if b, ok := parseBool(v); ok && !b {
					c.Role = RoleControl
				}
			}
		case "listenport":
			if n, ok := parsePort(v); ok {
				c.ListenPort = n
			} else if v != "" {
				bad()
			}
		case "listenhost":
			c.ListenHost = v
		case "secret":
			c.Secret = v
		case "demo":
			if b, ok := parseBool(v); ok {
				c.Demo = b
			} else if v != "" {
				bad()
			}
		case "datadir":
			if v != "" {
				c.DataDir = v
			}
		case "startimport":
			if b, ok := parseBool(v); ok {
				c.StartImport = b
			} else if v != "" {
				bad()
			}
		case "serverid":
			if v != "" {
				c.ServerID = v
			}
		}
	}
	if !roleSet && !statsKey && !IsLocalServer(c.Server) {
		// No role in the ini (e.g. written by the .bat): only the pc that runs
		// the server is the stats pc by default. Elsewhere "stats" would take
		// the log stream away from the host (review stap 9, R3).
		c.Role = RoleControl
	}
	c.fillMissing()
	return c, errors.Join(errs...)
}

func (c *Config) fillMissing() {
	if c.Password == "" {
		n, _ := rand.Int(rand.Reader, big.NewInt(9000))
		c.Password = "lielo" + strconv.Itoa(1000+int(n.Int64()))
	}
	if c.Secret == "" {
		b := make([]byte, 8)
		rand.Read(b)
		c.Secret = hex.EncodeToString(b)
	}
}

// Values geeft de waarden zoals ze in het bestand komen.
func (c *Config) Values() map[string]string {
	onOff := func(b bool) string {
		if b {
			return "aan"
		}
		return "uit"
	}
	demo := onOff(c.Demo)
	return map[string]string{
		"Server": c.Server, "Port": strconv.Itoa(c.Port), "Password": c.Password,
		"Team1": c.Team1, "Team2": c.Team2, "Role": c.Role,
		"ListenPort": strconv.Itoa(c.ListenPort), "ListenHost": c.ListenHost, "Secret": c.Secret,
		"Demo": demo, "DataDir": c.DataDir, "ServerID": c.ServerID, "StartImport": onOff(c.StartImport),
	}
}

// Format geeft de bestandsinhoud (CRLF, zoals Set-Content in de .bat).
// Bestaande regels blijven staan (met de nieuwe waarde); ontbrekende
// sleutels komen achteraan in de volgorde van Keys.
func (c *Config) Format() string {
	vals := c.Values()
	canon := map[string]string{}
	for _, k := range Keys {
		canon[strings.ToLower(k)] = k
	}
	seen := map[string]bool{}
	var out []string
	for _, l := range c.lines {
		m := reLine.FindStringSubmatch(l)
		if m != nil {
			if k, ok := canon[strings.ToLower(m[1])]; ok {
				if seen[k] { // dubbele sleutel: alleen de eerste houden
					continue
				}
				seen[k] = true
				out = append(out, m[1]+"="+vals[k])
				continue
			}
		}
		out = append(out, l)
	}
	for _, k := range Keys {
		if !seen[k] {
			out = append(out, k+"="+vals[k])
		}
	}
	return strings.Join(out, "\r\n") + "\r\n"
}

// Save schrijft het bestand (via een tijdelijk bestand, daarna hernoemen).
func (c *Config) Save(path string) error {
	text := c.Format()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	c.lines = strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	return nil
}

// Get geeft de waarde van een willekeurige sleutel uit het bestand (ook
// onbekende sleutels), zoals bij het laatste Load/Save gelezen.
func (c *Config) Get(key string) (string, bool) {
	for _, l := range c.lines {
		if m := reLine.FindStringSubmatch(l); m != nil && strings.EqualFold(m[1], key) {
			return strings.TrimSpace(m[2]), true
		}
	}
	return "", false
}

// RCONAddr is host:poort voor de RCON-client.
func (c *Config) RCONAddr() string {
	return net.JoinHostPort(c.Server, strconv.Itoa(c.Port))
}

// LogURL geeft de URL voor logaddress_add_http, of "" als die er niet is
// (rol bediening, of geen bekend adres). host is het adres van deze pc
// zoals de server het ziet; leeg = ListenHost, of 127.0.0.1 als de server
// op deze pc draait.
func (c *Config) LogURL(host string) string {
	if c.Role != RoleStats || c.ListenPort == 0 || c.Secret == "" {
		return ""
	}
	if host == "" {
		host = c.ListenHost
	}
	if host == "" && isLoopback(c.Server) {
		host = "127.0.0.1"
	}
	if host == "" {
		return ""
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(c.ListenPort)) + "/log/" + c.Secret
}

// CleanTeamName haalt " en ; weg, zoals Set-Connection in de .bat.
func CleanTeamName(s string) string {
	return strings.TrimSpace(strings.NewReplacer(`"`, "", ";", "").Replace(s))
}

// localAddrs lists the IP addresses of this pc (replaceable in tests).
var localAddrs = func() []net.IP {
	as, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, a := range as {
		if n, ok := a.(*net.IPNet); ok {
			out = append(out, n.IP)
		}
	}
	return out
}

// IsLocalServer reports whether host is this pc: 127.0.0.1, localhost or one
// of its own (LAN) addresses.
func IsLocalServer(host string) bool {
	host = strings.TrimSpace(host)
	if isLoopback(host) {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, l := range localAddrs() {
		if l.Equal(ip) {
			return true
		}
	}
	return false
}

func isLoopback(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func parsePort(v string) (int, bool) {
	n, err := strconv.Atoi(v)
	return n, err == nil && n > 0 && n < 65536
}

func parseRole(v string) (string, bool) {
	switch strings.ToLower(v) {
	case "stats", "statistiek", "statistieken":
		return RoleStats, true
	case "bediening", "control", "alleen bediening":
		return RoleControl, true
	}
	return "", false
}

func parseBool(v string) (bool, bool) {
	switch strings.ToLower(v) {
	case "1", "aan", "ja", "true", "on":
		return true, true
	case "0", "uit", "nee", "false", "off":
		return false, true
	}
	return false, false
}
