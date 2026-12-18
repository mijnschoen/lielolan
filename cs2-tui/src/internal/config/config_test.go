package config

import (
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Zoals de .bat hem schrijft (Save-Cfg: Set-Content, CRLF), plus een onbekende sleutel.
const batIni = "Server=192.168.1.20\r\nPort=27016\r\nPassword=lielo4242\r\nTeam1=Zolder\r\nTeam2=Kelder\r\nFoo=bar baz\r\n"

func TestLoadMissing(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	if c.Server != "127.0.0.1" || c.Port != 27015 || c.Team1 != "Team A" || c.Role != RoleStats || c.ServerID != "lielolan" {
		t.Fatalf("standaardwaarden: %+v", c)
	}
	if !regexp.MustCompile(`^lielo\d{4}$`).MatchString(c.Password) {
		t.Fatalf("wachtwoord %q", c.Password)
	}
	if len(c.Secret) != 16 {
		t.Fatalf("geheim %q", c.Secret)
	}
}

func TestRoundTripBatIni(t *testing.T) {
	old := localAddrs
	localAddrs = func() []net.IP { return nil }
	defer func() { localAddrs = old }()
	path := filepath.Join(t.TempDir(), FileName)
	os.WriteFile(path, []byte(batIni), 0o644)
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Server != "192.168.1.20" || c.Port != 27016 || c.Password != "lielo4242" || c.Team1 != "Zolder" || c.Team2 != "Kelder" {
		t.Fatalf("gelezen: %+v", c)
	}
	c.Team1 = "Boven"
	c.Demo = true
	c.ListenPort = 8099
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	s := string(raw)
	if !strings.HasPrefix(s, "Server=192.168.1.20\r\nPort=27016\r\nPassword=lielo4242\r\nTeam1=Boven\r\nTeam2=Kelder\r\nFoo=bar baz\r\nRole=bediening\r\n") { // R3: server not this pc
		t.Fatalf("volgorde/onbekende sleutel niet behouden:\n%s", s)
	}
	if !strings.Contains(s, "Demo=aan\r\n") || !strings.Contains(s, "ListenPort=8099\r\n") {
		t.Fatalf("nieuwe sleutels ontbreken:\n%s", s)
	}
	// Elke regel moet het patroon van Get-Cfg in de .bat volgen.
	re := regexp.MustCompile(`^\s*(\w+)\s*=\s*(.*)$`)
	for _, l := range strings.Split(strings.TrimSuffix(s, "\r\n"), "\r\n") {
		if !re.MatchString(l) {
			t.Fatalf("regel niet leesbaar voor de .bat: %q", l)
		}
	}
	c2, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Team1 != "Boven" || !c2.Demo || c2.ListenPort != 8099 || c2.Secret != c.Secret {
		t.Fatalf("tweede keer gelezen: %+v", c2)
	}
	if v, ok := c2.Get("foo"); !ok || v != "bar baz" {
		t.Fatalf("onbekende sleutel: %q %v", v, ok)
	}
	// Nog een keer opslaan verandert niets.
	c2.Save(path)
	raw2, _ := os.ReadFile(path)
	if string(raw2) != s {
		t.Fatalf("niet stabiel:\n%s\n---\n%s", s, raw2)
	}
}

func TestParseVariants(t *testing.T) {
	c, err := Parse("; commentaar\n  port = 27020 \nSTATS=uit\nDemo=1\nserverid=lan2\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 27020 || c.Role != RoleControl || !c.Demo || c.ServerID != "lan2" {
		t.Fatalf("%+v", c)
	}
	if !strings.HasPrefix(c.Format(), "; commentaar\r\nport=27020\r\nSTATS=uit\r\n") {
		t.Fatalf("format: %q", c.Format())
	}
	if _, err := Parse("Port=abc\n"); err == nil {
		t.Fatal("ongeldige poort moet een fout geven")
	}
}

func TestLogURL(t *testing.T) {
	c := Default()
	c.Secret = "abc"
	if u := c.LogURL(""); u != "http://127.0.0.1:27080/log/abc" {
		t.Fatalf("lokaal: %q", u)
	}
	c.Server = "192.168.1.20"
	if u := c.LogURL(""); u != "" {
		t.Fatalf("zonder host: %q", u)
	}
	if u := c.LogURL("192.168.1.5"); u != "http://192.168.1.5:27080/log/abc" {
		t.Fatalf("met host: %q", u)
	}
	c.Role = RoleControl
	if u := c.LogURL("192.168.1.5"); u != "" {
		t.Fatalf("bediening: %q", u)
	}
	if CleanTeamName(` Team "A";B `) != "Team AB" {
		t.Fatal("CleanTeamName")
	}
}

// De .bat schrijft met Set-Content -Encoding UTF8 (Windows PowerShell 5.1: met BOM).
func TestLoadBOM(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lielo-cs2.ini")
	if err := os.WriteFile(p, []byte("\xef\xbb\xbfServer=10.0.0.5\r\nTeam1=Zoë's\r\nTeam2=Café\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Server != "10.0.0.5" || c.Team1 != "Zoë's" || c.Team2 != "Café" {
		t.Fatalf("%+v", c)
	}
	if f := c.Format(); strings.HasPrefix(f, "\xef\xbb\xbf") || !strings.HasPrefix(f, "Server=10.0.0.5\r\n") {
		t.Fatalf("format: %q", f)
	}
}

// R3 (stap 9): without a Role key only a local server makes this pc the stats pc.
func TestDefaultRoleDependsOnServer(t *testing.T) {
	old := localAddrs
	localAddrs = func() []net.IP { return []net.IP{net.ParseIP("192.168.1.20")} }
	defer func() { localAddrs = old }()
	cases := []struct{ ini, want string }{
		{"", RoleStats},
		{"Server=127.0.0.1\r\n", RoleStats},
		{"Server=localhost\r\n", RoleStats},
		{"Server=192.168.1.20\r\n", RoleStats}, // own LAN address
		{"Server=192.168.1.50\r\n", RoleControl},
		{"Server=192.168.1.50\r\nRole=stats\r\n", RoleStats}, // existing ini: unchanged
		{"Server=192.168.1.50\r\nstats=aan\r\n", RoleStats},
	}
	for _, c := range cases {
		cfg, err := Parse(c.ini)
		if err != nil || cfg.Role != c.want {
			t.Errorf("%q: role %q err %v, want %q", c.ini, cfg.Role, err, c.want)
		}
	}
	if d := Default(); d.Role != RoleStats || d.Server != DefaultServer {
		t.Errorf("default: %+v", d)
	}
}

func TestStartImportSetting(t *testing.T) {
	c, _ := Parse("Server=127.0.0.1\r\n")
	if !c.StartImport {
		t.Fatal("standaard moet aan zijn")
	}
	c, _ = Parse("StartImport=uit\r\n")
	if c.StartImport || !strings.Contains(c.Format(), "StartImport=uit\r\n") {
		t.Fatalf("uit: %v\n%s", c.StartImport, c.Format())
	}
}
