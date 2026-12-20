package server

import (
	"context"
	"errors"
	"net"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"lielolan/cs2tui/internal/config"
	"lielolan/cs2tui/internal/control"
	"lielolan/cs2tui/internal/presets"
	"lielolan/cs2tui/internal/rcon"
	"lielolan/cs2tui/internal/rcon/rcontest"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLibraryFolders(t *testing.T) {
	libs, err := LibraryFolders(readFixture(t, "libraryfolders.vdf"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Library{
		{Path: `C:\Program Files (x86)\Steam`, Apps: []string{"228980", "1086940"}},
		{Path: `D:\SteamLibrary`, Apps: []string{"730", "252950"}},
		{Path: `E:\Games\Steam`},
	}
	if !reflect.DeepEqual(libs, want) {
		t.Fatalf("libs = %#v\nwant %#v", libs, want)
	}
	if !libs[1].HasApp(CS2AppID) || libs[0].HasApp(CS2AppID) {
		t.Fatal("HasApp klopt niet")
	}
}

func TestLibraryFoldersOldFormat(t *testing.T) {
	libs, err := LibraryFolders(readFixture(t, "libraryfolders_old.vdf"))
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 1 || libs[0].Path != `F:\Steam Games` {
		t.Fatalf("libs = %#v", libs)
	}
}

func TestParseVDFEscapesAndErrors(t *testing.T) {
	root, err := ParseVDF([]byte("\uFEFF\"a\" { \"label\" \"Games \\\"snel\\\"\" kaal waarde }"))
	if err != nil {
		t.Fatal(err)
	}
	a := root.Child("A")
	if a == nil || a.Child("label").Value != `Games "snel"` || a.Child("kaal").Value != "waarde" {
		t.Fatalf("parse: %#v", a)
	}
	for _, bad := range []string{`"a" {`, `"a" { "b" "c" } }`, `"a"`, `"a" "b`, `{ }`} {
		if _, err := ParseVDF([]byte(bad)); err == nil {
			t.Errorf("geen fout voor %q", bad)
		}
	}
	if _, err := LibraryFolders([]byte(`"iets" { }`)); err == nil {
		t.Error("geen fout zonder libraryfolders")
	}
}

// fakeFS is hoofdletterongevoelig, zoals NTFS.
type fakeFS map[string]string

func (f fakeFS) get(name string) (string, bool) {
	for k, v := range f {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return "", false
}

func (f fakeFS) ReadFile(name string) ([]byte, error) {
	if s, ok := f.get(name); ok {
		return []byte(s), nil
	}
	return nil, os.ErrNotExist
}
func (f fakeFS) Exists(name string) bool { _, ok := f.get(name); return ok }

func TestLocate(t *testing.T) {
	vdf := string(readFixture(t, "libraryfolders.vdf"))
	exeD := `D:\SteamLibrary\steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe`
	exeC := `C:\Program Files (x86)\Steam\steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe`
	fs := fakeFS{
		`C:\Program Files (x86)\Steam\steamapps\libraryfolders.vdf`: vdf,
		exeD: "", exeC: "",
	}
	// Registerwaarde zoals Steam hem schrijft: kleine letters en /.
	roots := []string{"c:/program files (x86)/steam", `C:\Program Files (x86)\Steam\`}
	got := Candidates(roots, fs)
	want := []string{`D:\SteamLibrary`, `c:\program files (x86)\steam`, `E:\Games\Steam`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Candidates = %q\nwant %q", got, want)
	}
	in, err := Locate(roots, fs)
	if err != nil {
		t.Fatal(err)
	}
	wantIn := Install{
		Library: `D:\SteamLibrary`,
		GameDir: `D:\SteamLibrary\steamapps\common\Counter-Strike Global Offensive`,
		Exe:     exeD,
		LogDir:  `D:\SteamLibrary\steamapps\common\Counter-Strike Global Offensive\game\csgo\logs`,
	}
	if in != wantIn {
		t.Fatalf("Locate = %#v", in)
	}
	// Zonder 730-bibliotheek: de Steam-map zelf.
	delete(fs, exeD)
	if in, _ := Locate(roots, fs); !strings.EqualFold(in.Exe, exeC) {
		t.Fatalf("terugval: %q", in.Exe)
	}
	// Geen register, geen vdf: alleen de standaardmap.
	if in, err := Locate(nil, fakeFS{exeC: ""}); err != nil || in.Exe != exeC {
		t.Fatalf("standaardmap: %v %q", err, in.Exe)
	}
	if _, err := Locate(nil, fakeFS{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if winDir(exeD) != `D:\SteamLibrary\steamapps\common\Counter-Strike Global Offensive\game\bin\win64` || winDir(`C:\x.exe`) != `C:\` {
		t.Fatal("winDir")
	}
}

func TestStartArgs(t *testing.T) {
	cfg := config.Default()
	cfg.Port = 27015
	cfg.Password = "lielo1234"
	got := strings.Join(StartArgs(cfg, "de_inferno"), " ")
	// Dezelfde regel als Start-Server in de .bat (die sinds stap 8 ook de logparameters heeft).
	want := "-dedicated -console -usercon -port 27015 -maxplayers 12 +sv_lan 1 +game_type 0 +game_mode 1 +map de_inferno +rcon_password lielo1234 +hostname LieLoLan +log on +sv_logfile 1 +mp_logdetail 3"
	if got != want {
		t.Fatalf("StartArgs =\n%s\nwant\n%s", got, want)
	}
	bat, err := os.ReadFile("../../../../lielolan/LieLoLan-CS2.bat")
	if err != nil {
		t.Fatal(err)
	}
	batLine := `"-dedicated -console -usercon -port $($Cfg.Port) -maxplayers 12 +sv_lan 1 +game_type 0 +game_mode 1 +map $map +rcon_password $($Cfg.Password) +hostname LieLoLan +log on +sv_logfile 1 +mp_logdetail 3"`
	if !strings.Contains(string(bat), batLine) {
		t.Fatal("de argumentregel in de .bat is gewijzigd; pas StartArgs aan")
	}
	cl := CommandLine(`C:\Program Files\cs2.exe`, []string{"+map", "de_dust2", "+x", ""})
	if cl != `"C:\Program Files\cs2.exe" +map de_dust2 +x ""` {
		t.Fatalf("CommandLine = %s", cl)
	}
	if _, err := StartServer(Install{Exe: `C:\cs2.exe`}, cfg, "de dust2"); !errors.Is(err, ErrBadMap) {
		t.Fatalf("slechte map: %v", err)
	}
	for _, pw := range []string{`a"b`, "a;b", "a\nb"} {
		bad := *cfg
		bad.Password = pw
		if _, err := StartServer(Install{Exe: `C:\cs2.exe`}, &bad, "de_dust2"); !errors.Is(err, ErrBadPassword) {
			t.Fatalf("wachtwoord %q: %v", pw, err)
		}
	}
	if runtime.GOOS != "windows" {
		if _, err := StartServer(Install{Exe: `C:\cs2.exe`}, cfg, "de_dust2"); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("stub: %v", err)
		}
	}
}

func TestFirewallScript(t *testing.T) {
	exe := `D:\Bob's Games\cs2.exe`
	s, err := FirewallScript(FirewallOptions{CS2Exe: exe, ListenPort: 27080, SetPrivate: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"New-NetFirewallRule -DisplayName 'LieLoLan CS2' -Direction Inbound -Program 'D:\\Bob''s Games\\cs2.exe' -Action Allow -Profile Any | Out-Null",
		"Remove-NetFirewallRule -DisplayName 'LieLoLan CS2-tool' -ErrorAction SilentlyContinue",
		"New-NetFirewallRule -DisplayName 'LieLoLan CS2-tool' -Direction Inbound -Protocol TCP -LocalPort 27080 -Action Allow -Profile Any",
		"Get-NetConnectionProfile -ErrorAction SilentlyContinue | Set-NetConnectionProfile -NetworkCategory Private",
		"exit 2",
	} {
		if !strings.Contains(s, part) {
			t.Errorf("script mist %q\n%s", part, s)
		}
	}
	only, _ := FirewallScript(FirewallOptions{ListenPort: 28000})
	if strings.Contains(only, "-Program") || strings.Contains(only, "Private") || !strings.Contains(only, "-LocalPort 28000") {
		t.Errorf("alleen poort: %s", only)
	}
	if _, err := FirewallScript(FirewallOptions{}); !errors.Is(err, ErrNothingToDo) {
		t.Errorf("leeg: %v", err)
	}

	args := ElevatedArgs(s)
	if len(args) != 6 || args[4] != "-EncodedCommand" {
		t.Fatalf("args = %q", args)
	}
	outer, err := DecodePS(args[5])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(outer, "Start-Process powershell -Verb RunAs -Wait -PassThru") || !strings.Contains(outer, "exit 1223") {
		t.Fatalf("outer = %s", outer)
	}
	i := strings.Index(outer, "-EncodedCommand ")
	enc := outer[i+len("-EncodedCommand "):]
	enc = enc[:strings.IndexByte(enc, '\'')]
	inner, err := DecodePS(enc)
	if err != nil || inner != s {
		t.Fatalf("inner = %q, %v", inner, err)
	}
	if firewallExitErr(0) != nil || firewallExitErr(1223) != ErrCancelled || firewallExitErr(2) != ErrFirewall || firewallExitErr(5) == nil {
		t.Fatal("exitcodes")
	}
}

func TestPSQuote(t *testing.T) {
	for in, want := range map[string]string{
		"abc":            "'abc'",
		"Bob's":          "'Bob''s'",
		"Bob\u2019s map": "'Bob\u2019\u2019s map'",
		"\u2018x\u201B":   "'\u2018\u2018x\u201B\u201B'",
		"\u201C\"":        "'\u201C\"'",
	} {
		if got := psQuote(in); got != want {
			t.Errorf("psQuote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEncodePS(t *testing.T) {
	// [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes("Privé"))
	if got := EncodePS("Privé"); got != "UAByAGkAdgDpAA==" {
		t.Fatalf("EncodePS = %s", got)
	}
}

func ipn(s string) *net.IPNet {
	ip, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	n.IP = ip
	return n
}

func TestFilterAddrs(t *testing.T) {
	up := net.FlagUp
	raw := []ifaceAddr{
		{"vEthernet (WSL)", up, ipn("172.20.0.1/20")},
		{"Loopback Pseudo-Interface 1", up | net.FlagLoopback, ipn("127.0.0.1/8")},
		{"Ethernet", up, ipn("fe80::1/64")},
		{"Ethernet", up, ipn("169.254.3.4/16")},
		{"Wi-Fi", 0, ipn("192.168.2.50/24")},
		{"Tailscale", up, ipn("100.101.1.2/32")},
		{"Ethernet", up, ipn("192.168.1.23/24")},
		{"Ethernet 2", up, ipn("10.0.0.5/8")},
	}
	got := filterAddrs(raw)
	var names []string
	for _, a := range got {
		names = append(names, a.Interface+"="+a.String())
	}
	want := []string{"Ethernet=192.168.1.23", "Ethernet 2=10.0.0.5", "vEthernet (WSL)=172.20.0.1", "Tailscale=100.101.1.2"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("filter = %q", names)
	}
	if ips := LANIPs(got); !reflect.DeepEqual(ips, []string{"192.168.1.23", "10.0.0.5"}) {
		t.Fatalf("LANIPs = %q", ips)
	}
	if ips := LANIPs(got[2:]); !reflect.DeepEqual(ips, []string{"172.20.0.1", "100.101.1.2"}) {
		t.Fatalf("alleen virtueel: %q", ips)
	}

	cases := map[string]string{
		"":             "127.0.0.1",
		"localhost":    "127.0.0.1",
		"127.0.0.1":    "127.0.0.1",
		"192.168.1.23": "127.0.0.1", // eigen adres: de tool draait op de host
		"10.1.2.3":     "10.0.0.5",  // zelfde subnet als Ethernet 2
		"192.168.1.40": "192.168.1.23",
		"172.16.9.9":   "192.168.1.23", // onbekend subnet: eerste LAN-adres
		"cs2-host":     "192.168.1.23",
	}
	for server, want := range cases {
		if h := SuggestLogHost(server, got); h != want {
			t.Errorf("SuggestLogHost(%q) = %q, want %q", server, h, want)
		}
	}
	if h := SuggestLogHost("192.168.1.40", nil); h != "" {
		t.Errorf("zonder adressen: %q", h)
	}

	cfg := config.Default()
	cfg.Role = config.RoleStats
	cfg.Secret = "abc"
	cfg.ListenPort = 27080
	cfg.Server = "192.168.1.40"
	if u := SuggestLogURL(cfg, got); u != "http://192.168.1.23:27080/log/abc" {
		t.Errorf("SuggestLogURL = %s", u)
	}
	if !NeedsToolFirewall(cfg, got) {
		t.Error("andere pc: firewall nodig")
	}
	cfg.ListenHost = "10.0.0.5"
	if u := SuggestLogURL(cfg, got); u != "http://10.0.0.5:27080/log/abc" {
		t.Errorf("ListenHost: %s", u)
	}
	cfg.ListenHost = ""
	cfg.Server = "127.0.0.1"
	if u := SuggestLogURL(cfg, got); u != "http://127.0.0.1:27080/log/abc" {
		t.Errorf("host: %s", u)
	}
	if NeedsToolFirewall(cfg, got) {
		t.Error("op de host: geen firewall nodig")
	}
	cfg.Role = config.RoleControl
	if u := SuggestLogURL(cfg, got); u != "" {
		t.Errorf("bediening: %s", u)
	}
}

func TestInfoLines(t *testing.T) {
	cfg := config.Default()
	cfg.Port = 27015
	cfg.Password = "geheim"
	got := InfoLines(cfg, []string{"192.168.1.23", "10.0.0.5"})
	want := []string{
		"--- Vertel dit aan de rest ---",
		"  Meedoen (CS2-console):  connect 192.168.1.23:27015",
		"  Meedoen (CS2-console):  connect 10.0.0.5:27015",
		"  Bedienen met deze tool: server-IP 192.168.1.23, RCON-wachtwoord geheim",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("InfoLines = %q", got)
	}
	if l := InfoLines(cfg, nil); !strings.Contains(l[1], "<ip van de host>") {
		t.Fatalf("geen ip: %q", l)
	}
}

func TestAfterStart(t *testing.T) {
	srv, err := rcontest.Start("pw")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	cl := rcon.New(srv.Addr(), "pw")
	defer cl.Close()
	ctrl := control.New(cl)
	ctrl.SetTiming(control.Timing{MinWait: 0, MaxWait: 2 * time.Second, Poll: 10 * time.Millisecond, Settle: 0, Attempt: time.Second})
	ctrl.SetTeams("Zolder", "Kelder")
	ctrl.SetLogURL("http://127.0.0.1:27080/log/abc")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// StartMinWait (20 s) is te lang voor een test: zelfde volgorde met 0.
	if err := afterStart(ctx, ctrl, 0); err != nil {
		t.Fatal(err)
	}
	got := srv.Commands()
	want := []string{"status", presets.CompRules(24, "Zolder", "Kelder"), control.LogSetupCommand("http://127.0.0.1:27080/log/abc")}
	if !reflect.DeepEqual(rcontest.Flatten(got), rcontest.Flatten(want)) {
		t.Fatalf("commando's = %q", got)
	}
	if r, _ := ctrl.LastRules(); r != want[1] {
		t.Fatal("regels niet onthouden voor [A]")
	}
}
