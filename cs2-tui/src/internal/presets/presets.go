// Package presets bevat de CS2-presets van de LieLoLan. De inhoud van
// presets_gen.go komt uit lielolan/LieLoLan-CS2.bat (go generate, zie gen/),
// zodat .bat, webpagina en TUI dezelfde regels sturen.
package presets

//go:generate go run ./gen -bat ../../../../lielolan/LieLoLan-CS2.bat -out presets_gen.go

// Option is een keuze uit $Fun of $Uneven.
type Option struct {
	Key  string // menutoets in de .bat
	Name string // Nederlandse omschrijving
	Cmd  string // console-commando's
}

// WorkshopMap is een Workshop-aanrader uit $Workshop.
type WorkshopMap struct {
	Name string
	ID   string // Workshop-ID (host_workshop_map)
	Kind string // comp, ar of casual
	Cmd  string // extra commando's (mag leeg zijn)
}

// RuleParams zijn de invullingen voor de regels van een modus (stap 2).
type RuleParams struct {
	Team1, Team2 string // teamnamen (team 1 begint als CT)
	Players      int    // Retakes: aantal spelers (4-8)
	FunCmd       string // fun-ronde: Option.Cmd uit Fun
	Extra        string // Workshop: WorkshopMap.Cmd
}

// Mode is een spelmodus uit het menu van de .bat.
type Mode struct {
	Key      string   // menutoets ("1".."7") of Workshop-soort ("comp", "ar", "casual")
	Name     string   // Go-naam, bijv. "Comp24"
	GameType int      // game_type
	GameMode int      // game_mode
	Maps     []string // maplijst voor deze modus (nil bij Workshop)
	Rec      int      // aantal aanraders bovenaan Maps
	Rules    func(RuleParams) string
}

// MenuItem is een regel uit het menu van de .bat.
type MenuItem struct {
	Key   string
	Label string
}

// Modes geeft de modi 1–7 uit het menu in volgorde.
func Modes() []Mode {
	return []Mode{ModeComp24, ModeComp16, ModeArmsRace, ModeDeathmatch, ModeFun, ModeWingman, ModeRetakes}
}

// ModeByKey zoekt een modus op menutoets ("1".."7").
func ModeByKey(key string) (Mode, bool) {
	for _, m := range Modes() {
		if m.Key == key {
			return m, true
		}
	}
	return Mode{}, false
}

// WorkshopMode geeft de modus voor een Workshop-soort (zoals de switch in Select-Workshop).
func WorkshopMode(kind string) Mode {
	switch kind {
	case "comp":
		return ModeWorkshopComp
	case "ar":
		return ModeWorkshopAR
	default:
		return ModeWorkshopCasual
	}
}

// FindOption zoekt een optie op toets in Fun of Uneven.
func FindOption(opts []Option, key string) (Option, bool) {
	for _, o := range opts {
		if o.Key == key {
			return o, true
		}
	}
	return Option{}, false
}
