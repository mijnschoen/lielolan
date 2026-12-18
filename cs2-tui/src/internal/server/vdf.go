// Package server zoekt CS2 op deze pc, start de dedicated server (zoals [H]
// in LieLoLan-CS2.bat), maakt firewallregels (zoals [F]) en toont de
// LAN-adressen (zoals [I]). De logica is platformonafhankelijk en getest op
// Linux; alleen het register, het starten van een proces en de elevated
// PowerShell staan in *_windows.go (met stubs in *_other.go).
package server

import (
	"errors"
	"fmt"
	"strings"
)

// KV is een knoop uit een Valve KeyValues-bestand (.vdf): een sleutel met
// een tekstwaarde, of met kinderen (een blok tussen accolades).
type KV struct {
	Key      string
	Value    string
	Children []*KV // nil bij een tekstwaarde
}

// IsBlock is waar voor een blok { ... }.
func (k *KV) IsBlock() bool { return k.Children != nil }

// Child geeft het eerste kind met deze sleutel (hoofdletterongevoelig, zoals
// Steam), of nil.
func (k *KV) Child(key string) *KV {
	for _, c := range k.Children {
		if strings.EqualFold(c.Key, key) {
			return c
		}
	}
	return nil
}

// ParseVDF leest tekst-KeyValues (geen binaire variant). Ondersteunt
// strings tussen aanhalingstekens met \\ \" \n \t, kale tokens, //-commentaar
// en geneste blokken. Het resultaat is een wortel zonder sleutel met de
// bovenste sleutels als kinderen.
func ParseVDF(data []byte) (*KV, error) {
	p := &vdfParser{s: strings.TrimPrefix(string(data), "\uFEFF")}
	root := &KV{Children: []*KV{}}
	if err := p.block(root, false); err != nil {
		return nil, err
	}
	return root, nil
}

type vdfParser struct {
	s    string
	i    int
	line int
}

var errVDFEOF = errors.New("einde van het bestand")

func (p *vdfParser) errf(format string, a ...any) error {
	return fmt.Errorf("vdf regel %d: %s", p.line+1, fmt.Sprintf(format, a...))
}

// token geeft het volgende token; brace is '{' of '}' voor een accolade.
func (p *vdfParser) token() (tok string, brace byte, err error) {
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '\n':
			p.line++
			p.i++
		case c == ' ' || c == '\t' || c == '\r':
			p.i++
		case c == '/' && p.i+1 < len(p.s) && p.s[p.i+1] == '/':
			for p.i < len(p.s) && p.s[p.i] != '\n' {
				p.i++
			}
		case c == '{' || c == '}':
			p.i++
			return "", c, nil
		case c == '"':
			p.i++
			var b strings.Builder
			for {
				if p.i >= len(p.s) {
					return "", 0, p.errf("string zonder afsluitend aanhalingsteken")
				}
				c := p.s[p.i]
				p.i++
				if c == '"' {
					return b.String(), 0, nil
				}
				if c == '\n' {
					p.line++
				}
				if c == '\\' && p.i < len(p.s) {
					e := p.s[p.i]
					p.i++
					switch e {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					case '\\', '"':
						b.WriteByte(e)
					default:
						b.WriteByte('\\')
						b.WriteByte(e)
					}
					continue
				}
				b.WriteByte(c)
			}
		default:
			start := p.i
			for p.i < len(p.s) && !strings.ContainsRune(" \t\r\n{}\"", rune(p.s[p.i])) {
				p.i++
			}
			return p.s[start:p.i], 0, nil
		}
	}
	return "", 0, errVDFEOF
}

func (p *vdfParser) block(parent *KV, nested bool) error {
	for {
		key, brace, err := p.token()
		if err == errVDFEOF {
			if nested {
				return p.errf("blok niet afgesloten")
			}
			return nil
		}
		if err != nil {
			return err
		}
		if brace == '}' {
			if !nested {
				return p.errf("onverwachte }")
			}
			return nil
		}
		if brace == '{' {
			return p.errf("blok zonder sleutel")
		}
		val, brace, err := p.token()
		if err == errVDFEOF {
			return p.errf("sleutel %q zonder waarde", key)
		}
		if err != nil {
			return err
		}
		kv := &KV{Key: key}
		switch brace {
		case '{':
			kv.Children = []*KV{}
			if err := p.block(kv, true); err != nil {
				return err
			}
		case '}':
			return p.errf("sleutel %q zonder waarde", key)
		default:
			kv.Value = val
		}
		parent.Children = append(parent.Children, kv)
	}
}

// Library is een Steam-bibliotheekmap uit libraryfolders.vdf.
type Library struct {
	Path string   // zoals in het bestand, bijv. D:\SteamLibrary
	Apps []string // app-ID's in deze map (kan leeg zijn bij oude bestanden)
}

// HasApp is waar als de app in deze bibliotheek staat.
func (l Library) HasApp(id string) bool {
	for _, a := range l.Apps {
		if a == id {
			return true
		}
	}
	return false
}

// LibraryFolders haalt de bibliotheken uit steamapps\libraryfolders.vdf.
// Kent het nieuwe formaat ("0" { "path" ... "apps" { "730" ... } }) en het
// oude ("1" "D:\\SteamLibrary"). De wortel mag "libraryfolders" of
// "LibraryFolders" heten.
func LibraryFolders(data []byte) ([]Library, error) {
	root, err := ParseVDF(data)
	if err != nil {
		return nil, err
	}
	lf := root.Child("libraryfolders")
	if lf == nil || !lf.IsBlock() {
		return nil, errors.New("libraryfolders.vdf: geen blok \"libraryfolders\"")
	}
	var libs []Library
	for _, c := range lf.Children {
		if !isDigits(c.Key) {
			continue // bijv. "contentstatsid", "TimeNextStatsReport"
		}
		if !c.IsBlock() {
			if c.Value != "" {
				libs = append(libs, Library{Path: c.Value})
			}
			continue
		}
		p := c.Child("path")
		if p == nil || p.Value == "" {
			continue
		}
		lib := Library{Path: p.Value}
		if apps := c.Child("apps"); apps != nil {
			for _, a := range apps.Children {
				lib.Apps = append(lib.Apps, a.Key)
			}
		}
		libs = append(libs, lib)
	}
	return libs, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
