package server

import (
	"errors"
	"os"
	"strings"
)

// CS2AppID is de Steam-app-ID van Counter-Strike 2.
const CS2AppID = "730"

// DefaultSteamRoot is de standaard Steam-map; de .bat probeert die als laatste.
const DefaultSteamRoot = `C:\Program Files (x86)\Steam`

// Relatieve paden binnen een Steam-bibliotheek (Windows-scheidingstekens).
const (
	gameDirRel = `steamapps\common\Counter-Strike Global Offensive`
	exeRel     = `game\bin\win64\cs2.exe`
	logDirRel  = `game\csgo\logs`
	vdfRel     = `steamapps\libraryfolders.vdf`
)

// ErrNotFound: CS2 staat niet in een van de bekende Steam-bibliotheken.
var ErrNotFound = errors.New("CS2 niet gevonden. Staat het spel via Steam op deze pc?")

// Install beschrijft een gevonden CS2-installatie (Windows-paden).
type Install struct {
	Library string // Steam-bibliotheek, bijv. D:\SteamLibrary
	GameDir string // ...\steamapps\common\Counter-Strike Global Offensive
	Exe     string // ...\game\bin\win64\cs2.exe
	LogDir  string // ...\game\csgo\logs (bestaat pas na de eerste serverlog)
}

// FS is het stukje bestandssysteem dat Locate nodig heeft (te vervangen in tests).
type FS interface {
	ReadFile(name string) ([]byte, error)
	Exists(name string) bool
}

type osFS struct{}

func (osFS) ReadFile(name string) ([]byte, error) { return os.ReadFile(name) }
func (osFS) Exists(name string) bool {
	st, err := os.Stat(name)
	return err == nil && !st.IsDir()
}

// Find zoekt CS2 op deze pc: Steam-paden uit het register (alleen Windows),
// dan de bibliotheken uit libraryfolders.vdf, dan de standaardmap.
func Find() (Install, error) {
	return Locate(SteamRoots(), osFS{})
}

// InstallAt geeft de paden voor een bibliotheekmap (zonder te controleren).
func InstallAt(library string) Install {
	lib := normWin(library)
	game := winJoin(lib, gameDirRel)
	return Install{
		Library: lib,
		GameDir: game,
		Exe:     winJoin(game, exeRel),
		LogDir:  winJoin(game, logDirRel),
	}
}

// Candidates geeft de bibliotheekmappen in zoekvolgorde, zonder dubbele
// (hoofdletterongevoelig): eerst bibliotheken die volgens libraryfolders.vdf
// app 730 bevatten, dan de Steam-mappen zelf, dan de overige bibliotheken,
// en als laatste DefaultSteamRoot. Dat is de volgorde van Find-CS2 in de
// .bat, met de 730-bibliotheken naar voren.
func Candidates(steamRoots []string, fsys FS) []string {
	var with730, others []string
	for _, root := range steamRoots {
		if root == "" {
			continue
		}
		data, err := fsys.ReadFile(winJoin(normWin(root), vdfRel))
		if err != nil {
			continue
		}
		libs, err := LibraryFolders(data)
		if err != nil {
			continue
		}
		for _, l := range libs {
			if l.HasApp(CS2AppID) {
				with730 = append(with730, l.Path)
			} else {
				others = append(others, l.Path)
			}
		}
	}
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = normWin(p)
		k := strings.ToLower(p)
		if p == "" || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, p)
	}
	for _, p := range with730 {
		add(p)
	}
	for _, p := range steamRoots {
		add(p)
	}
	for _, p := range others {
		add(p)
	}
	add(DefaultSteamRoot)
	return out
}

// Locate geeft de eerste kandidaat waar cs2.exe echt bestaat.
func Locate(steamRoots []string, fsys FS) (Install, error) {
	for _, lib := range Candidates(steamRoots, fsys) {
		in := InstallAt(lib)
		if fsys.Exists(in.Exe) {
			return in, nil
		}
	}
	return Install{}, ErrNotFound
}

// normWin maakt van een Steam-pad een Windows-pad: / wordt \, geen \ aan het
// eind (behalve bij "C:\").
func normWin(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "/", `\`))
	for len(p) > 3 && strings.HasSuffix(p, `\`) {
		p = strings.TrimSuffix(p, `\`)
	}
	return p
}

// winJoin plakt Windows-paddelen aan elkaar, onafhankelijk van het OS waarop
// de tests draaien.
func winJoin(base, rel string) string {
	if base == "" {
		return rel
	}
	return strings.TrimSuffix(base, `\`) + `\` + strings.TrimPrefix(rel, `\`)
}

// winDir geeft de map van een Windows-pad.
func winDir(p string) string {
	if i := strings.LastIndex(p, `\`); i >= 0 {
		if i == 2 && p[1] == ':' {
			return p[:3]
		}
		return p[:i]
	}
	return "."
}
