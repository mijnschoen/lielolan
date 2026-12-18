package server

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Namen van de firewallregels. "LieLoLan CS2" is dezelfde regel als [F] in de .bat.
const (
	RuleCS2  = "LieLoLan CS2"
	RuleTool = "LieLoLan CS2-tool"
)

// Exitcodes van het PowerShell-script.
const (
	exitCancelled = 1223 // ERROR_CANCELLED: UAC geweigerd
	exitFailed    = 2    // fout in het elevated script
)

var (
	// ErrCancelled: de gebruiker weigerde de UAC-vraag (of geen beheerdersrechten).
	ErrCancelled = errors.New("geannuleerd of geen beheerdersrechten")
	// ErrFirewall: het elevated script meldde een fout.
	ErrFirewall = errors.New("firewallregel maken mislukt")
	// ErrNothingToDo: geen cs2.exe en geen luisterpoort opgegeven.
	ErrNothingToDo = errors.New("niets te doen: geen cs2.exe en geen luisterpoort")
)

// MsgFirewallDone is de melding na succes (UI-tekst).
const MsgFirewallDone = "Firewallregel(s) toegevoegd en netwerk op Privé gezet."

// FirewallOptions bepaalt welke regels FirewallScript maakt.
type FirewallOptions struct {
	CS2Exe     string // pad naar cs2.exe; leeg = geen programmaregel
	ListenPort int    // TCP-poort van de HTTP-logontvanger; 0 = geen poortregel
	SetPrivate bool   // netwerkprofiel op Privé zetten (zoals de .bat)
}

// FirewallScript geeft het PowerShell-script dat als beheerder draait:
// per regel eerst een oude regel met dezelfde naam weghalen (zodat herhalen
// geen dubbele regels geeft), dan New-NetFirewallRule zoals in de .bat
// (Inbound, Allow, Profile Any), en optioneel het netwerk op Privé.
func FirewallScript(o FirewallOptions) (string, error) {
	if o.CS2Exe == "" && o.ListenPort <= 0 {
		return "", ErrNothingToDo
	}
	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Stop'; try { ")
	if o.CS2Exe != "" {
		b.WriteString("Remove-NetFirewallRule -DisplayName " + psQuote(RuleCS2) + " -ErrorAction SilentlyContinue; ")
		b.WriteString("New-NetFirewallRule -DisplayName " + psQuote(RuleCS2) + " -Direction Inbound -Program " + psQuote(o.CS2Exe) + " -Action Allow -Profile Any | Out-Null; ")
	}
	if o.ListenPort > 0 {
		b.WriteString("Remove-NetFirewallRule -DisplayName " + psQuote(RuleTool) + " -ErrorAction SilentlyContinue; ")
		b.WriteString("New-NetFirewallRule -DisplayName " + psQuote(RuleTool) + " -Direction Inbound -Protocol TCP -LocalPort " + strconv.Itoa(o.ListenPort) + " -Action Allow -Profile Any | Out-Null; ")
	}
	if o.SetPrivate {
		b.WriteString("Get-NetConnectionProfile -ErrorAction SilentlyContinue | Set-NetConnectionProfile -NetworkCategory Private -ErrorAction SilentlyContinue; ")
	}
	b.WriteString("Write-Host 'Gereed.'; Start-Sleep 3 } catch { Write-Host ('Fout: ' + $_); Start-Sleep 8; exit " + strconv.Itoa(exitFailed) + " }")
	return b.String(), nil
}

// ElevatedArgs geeft de argumenten voor powershell.exe (niet elevated) die
// het script als beheerder start, zoals de .bat:
//
//	Start-Process powershell -Verb RunAs -ArgumentList "-NoProfile -ExecutionPolicy Bypass -EncodedCommand <script>" -Wait
//
// De buitenste PowerShell geeft de exitcode van het elevated script door, en
// 1223 als de UAC-vraag geweigerd is.
func ElevatedArgs(script string) []string {
	inner := "-NoProfile -ExecutionPolicy Bypass -EncodedCommand " + EncodePS(script)
	outer := "try { $p = Start-Process powershell -Verb RunAs -Wait -PassThru -ErrorAction Stop -ArgumentList " +
		psQuote(inner) + "; exit $p.ExitCode } catch { exit " + strconv.Itoa(exitCancelled) + " }"
	return []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", EncodePS(outer)}
}

// EncodePS codeert een script voor -EncodedCommand: UTF-16LE, dan base64
// (zoals [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($ps))).
func EncodePS(script string) string {
	u := utf16.Encode([]rune(script))
	buf := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(buf[2*i:], c)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

// DecodePS is het omgekeerde van EncodePS (voor tests en de Log-weergave).
func DecodePS(enc string) (string, error) {
	buf, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	if len(buf)%2 != 0 {
		return "", errors.New("oneven aantal bytes")
	}
	u := make([]uint16, len(buf)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(buf[2*i:])
	}
	return string(utf16.Decode(u)), nil
}

// psQuote zet s tussen enkele aanhalingstekens voor PowerShell. Elk teken dat
// PowerShell als enkel aanhalingsteken ziet (' en U+2018–U+201B) wordt verdubbeld.
func psQuote(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		b.WriteRune(r)
		if r == '\'' || (r >= '\u2018' && r <= '\u201B') {
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// firewallExitErr zet een exitcode om in een fout.
func firewallExitErr(code int) error {
	switch code {
	case 0:
		return nil
	case exitCancelled:
		return ErrCancelled
	case exitFailed:
		return ErrFirewall
	default:
		return errors.New(ErrFirewall.Error() + " (exitcode " + strconv.Itoa(code) + ")")
	}
}
