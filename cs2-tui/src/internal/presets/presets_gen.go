// Code gegenereerd door internal/presets/gen uit lielolan/LieLoLan-CS2.bat. NIET BEWERKEN.

package presets

import "strconv"

var _ = strconv.Itoa

// Reset: stap 1, fun-instellingen terug naar standaard ($Reset).
const Reset = "sv_gravity 800; sv_enablebunnyhopping 0; sv_autobunnyhopping 0; mp_damage_headshot_only 0; mp_buy_allow_guns 255; mp_buy_allow_grenades 1; mp_ct_default_primary \"\"; mp_t_default_primary \"\"; mp_ct_default_secondary weapon_hkp2000; mp_t_default_secondary weapon_glock; mp_ct_default_melee weapon_knife; mp_t_default_melee weapon_knife; mp_weapons_allow_zeus 1; mp_death_drop_gun 1; mp_give_player_c4 1; mp_afterroundmoney 0; mp_maxmoney 16000; mp_free_armor 0; mp_teammates_are_enemies 0; mp_dm_teammode 0; cash_team_bonus_shorthanded 0; bot_quota_mode normal"

// Base: altijd na het laden van de map ($Base).
const Base = "bot_kick; bot_quota 0; mp_autoteambalance 0; mp_limitteams 0; mp_autokick 0; sv_hibernate_when_empty 0; mp_spectators_max 4; mp_match_end_restart 1; mp_match_end_changelevel 0; mp_endmatch_votenextmap 0"

// AntiGhost: doden praten niet met levenden ($AntiGhost).
const AntiGhost = "sv_deadtalk 0; sv_talk_after_dying_time 0; sv_alltalk 0; sv_full_alltalk 0; sv_talk_enemy_dead 0; sv_talk_enemy_living 0; sv_spec_hear 0; mp_forcecamera 1"

// MapsComp is $MapsComp uit de .bat.
var MapsComp = []string{"de_dust2", "de_inferno", "de_mirage", "de_cache", "de_ancient", "cs_office", "cs_italy", "de_nuke", "de_anubis", "de_vertigo", "de_overpass", "de_train", "de_cbble"}

// MapsAR is $MapsAR uit de .bat.
var MapsAR = []string{"ar_shoots", "ar_baggage", "ar_pool_day", "ar_shoots_night"}

// MapsWing is $MapsWing uit de .bat.
var MapsWing = []string{"de_inferno", "de_nuke", "de_vertigo", "de_overpass", "de_cbble", "de_debris", "de_eldorado", "de_poseidon"}

// MapsRetake is $MapsRetake uit de .bat.
var MapsRetake = []string{"de_inferno", "de_mirage", "de_dust2", "de_cache", "de_ancient", "de_nuke", "de_anubis", "de_vertigo", "de_overpass", "de_train", "de_cbble", "de_ancient_night"}

// Aantal aanraders bovenaan de maplijsten.
const (
	RecComp   = 7
	RecAR     = 3
	RecWing   = 3
	RecRetake = 5
)

// Uneven: oneven teams ($Uneven). Toets "0" zet het uit.
var Uneven = []Option{
	{Key: "1", Name: "Extra geld voor het kleinere team ($1000 per ronde, test thuis)", Cmd: "bot_quota_mode normal; bot_kick; bot_quota 0; cash_team_bonus_shorthanded 1000"},
	{Key: "2", Name: "1 bot vult het kleinere team aan", Cmd: "cash_team_bonus_shorthanded 0; bot_difficulty 1; bot_join_team any; bot_quota_mode fill; bot_quota 8"},
	{Key: "0", Name: "Uit (gelijke teams)", Cmd: "cash_team_bonus_shorthanded 0; bot_quota_mode normal; bot_kick; bot_quota 0"},
}

// Fun: fun-rondes ($Fun).
var Fun = []Option{
	{Key: "1", Name: "Alleen messen", Cmd: "mp_ct_default_secondary \"\"; mp_t_default_secondary \"\"; mp_buy_allow_guns 0; mp_buy_allow_grenades 0; mp_weapons_allow_zeus 0; mp_free_armor 2; mp_give_player_c4 0"},
	{Key: "2", Name: "Deagle, alleen headshots", Cmd: "mp_ct_default_secondary weapon_deagle; mp_t_default_secondary weapon_deagle; mp_buy_allow_guns 0; mp_buy_allow_grenades 0; mp_death_drop_gun 0; mp_damage_headshot_only 1; mp_give_player_c4 0; mp_free_armor 2"},
	{Key: "3", Name: "Alleen pistolen, veel geld", Cmd: "mp_buy_allow_guns 1; mp_startmoney 16000; mp_afterroundmoney 16000"},
	{Key: "4", Name: "Zeus-feest", Cmd: "mp_ct_default_melee \"weapon_knife weapon_taser\"; mp_t_default_melee \"weapon_knife weapon_taser\"; mp_weapons_allow_zeus -1; mp_taser_recharge_time 2; mp_ct_default_secondary \"\"; mp_t_default_secondary \"\"; mp_buy_allow_guns 0; mp_buy_allow_grenades 0; mp_give_player_c4 0; mp_free_armor 2"},
	{Key: "5", Name: "Maanlanding (lage zwaartekracht, AWP en scout)", Cmd: "sv_gravity 250; mp_buy_allow_guns 16; mp_startmoney 16000; mp_afterroundmoney 16000"},
	{Key: "6", Name: "Bunnyhop, volle buy", Cmd: "sv_enablebunnyhopping 1; sv_autobunnyhopping 1; mp_startmoney 16000; mp_afterroundmoney 16000"},
}

// Workshop: Workshop-aanraders ($Workshop).
var Workshop = []WorkshopMap{
	{Name: "AIM Map", ID: "3084291314", Kind: "casual", Cmd: ""},
	{Name: "aim_redline", ID: "3199551320", Kind: "casual", Cmd: ""},
	{Name: "aim_multigame", ID: "3245740485", Kind: "casual", Cmd: ""},
	{Name: "awp_lego_2", ID: "3367343580", Kind: "casual", Cmd: "mp_ct_default_primary weapon_awp; mp_t_default_primary weapon_awp"},
	{Name: "Pool Day (Classic)", ID: "3070923343", Kind: "casual", Cmd: ""},
	{Name: "Pool Day (Arms Race)", ID: "3263935964", Kind: "ar", Cmd: ""},
	{Name: "Fy Snow", ID: "3592238209", Kind: "casual", Cmd: ""},
	{Name: "Lego Multigames", ID: "3097973183", Kind: "casual", Cmd: ""},
	{Name: "Prophunt Mirage", ID: "3615968422", Kind: "casual", Cmd: ""},
	{Name: "Aztec", ID: "3079692971", Kind: "comp", Cmd: ""},
	{Name: "Assault", ID: "3694043544", Kind: "comp", Cmd: ""},
	{Name: "de_cbble (CS:GO-versie)", ID: "3070293560", Kind: "comp", Cmd: ""},
}

// CompRules is Get-CompRules: regels voor 4v4 competitive.
func CompRules(rounds int, team1, team2 string) string {
	return Base + "; mp_maxrounds " + strconv.Itoa(rounds) + "; mp_overtime_enable 1; mp_overtime_maxrounds 6; mp_overtime_startmoney 12500; mp_halftime 1; mp_match_can_clinch 1; mp_freezetime 15; mp_roundtime_defuse 1.92; mp_buytime 20; mp_startmoney 800; mp_friendlyfire 1; " + AntiGhost + "; mp_team_timeout_max 2; mp_teamname_1 \"" + team1 + "\"; mp_teamname_2 \"" + team2 + "\"; mp_warmup_pausetimer 1; mp_warmup_start"
}

// WingRules is Get-WingRules: regels voor Wingman.
func WingRules(team1, team2 string) string {
	return Base + "; " + AntiGhost + "; mp_teamname_1 \"" + team1 + "\"; mp_teamname_2 \"" + team2 + "\"; mp_warmup_pausetimer 1; mp_warmup_start"
}

// RetakeRules is Get-RetakeRules: regels voor Retakes met n spelers.
func RetakeRules(n int) string {
	t := n / 2
	return Base + "; " + AntiGhost + "; mp_retake_t_count " + strconv.Itoa(t) + "; mp_retake_ct_count " + strconv.Itoa(n-t) + "; mp_warmup_end"
}

// ModeWorkshopComp: menu/soort "comp" in de .bat.
var ModeWorkshopComp = Mode{Key: "comp", Name: "WorkshopComp", GameType: 0, GameMode: 1, Maps: nil, Rec: 0, Rules: rulesWorkshopComp}

func rulesWorkshopComp(p RuleParams) string {
	x := ""
	if p.Extra != "" {
		x = "; " + p.Extra
	}
	return CompRules(16, p.Team1, p.Team2) + x
}

// ModeWorkshopAR: menu/soort "ar" in de .bat.
var ModeWorkshopAR = Mode{Key: "ar", Name: "WorkshopAR", GameType: 1, GameMode: 0, Maps: nil, Rec: 0, Rules: rulesWorkshopAR}

func rulesWorkshopAR(p RuleParams) string {
	x := ""
	if p.Extra != "" {
		x = "; " + p.Extra
	}
	return Base + x + "; mp_warmup_end"
}

// ModeWorkshopCasual: menu/soort "casual" in de .bat.
var ModeWorkshopCasual = Mode{Key: "casual", Name: "WorkshopCasual", GameType: 0, GameMode: 0, Maps: nil, Rec: 0, Rules: rulesWorkshopCasual}

func rulesWorkshopCasual(p RuleParams) string {
	x := ""
	if p.Extra != "" {
		x = "; " + p.Extra
	}
	return Base + "; " + AntiGhost + "; mp_maxrounds 16; mp_halftime 1; mp_freezetime 5; mp_friendlyfire 0" + x + "; mp_warmup_end"
}

// ModeComp24: menu/soort "1" in de .bat.
var ModeComp24 = Mode{Key: "1", Name: "Comp24", GameType: 0, GameMode: 1, Maps: MapsComp, Rec: RecComp, Rules: rulesComp24}

func rulesComp24(p RuleParams) string {
	return CompRules(24, p.Team1, p.Team2)
}

// ModeComp16: menu/soort "2" in de .bat.
var ModeComp16 = Mode{Key: "2", Name: "Comp16", GameType: 0, GameMode: 1, Maps: MapsComp, Rec: RecComp, Rules: rulesComp16}

func rulesComp16(p RuleParams) string {
	return CompRules(16, p.Team1, p.Team2)
}

// ModeArmsRace: menu/soort "3" in de .bat.
var ModeArmsRace = Mode{Key: "3", Name: "ArmsRace", GameType: 1, GameMode: 0, Maps: MapsAR, Rec: RecAR, Rules: rulesArmsRace}

func rulesArmsRace(p RuleParams) string {
	return Base + "; mp_warmup_end"
}

// ModeDeathmatch: menu/soort "4" in de .bat.
var ModeDeathmatch = Mode{Key: "4", Name: "Deathmatch", GameType: 1, GameMode: 2, Maps: MapsComp, Rec: RecComp, Rules: rulesDeathmatch}

func rulesDeathmatch(p RuleParams) string {
	return Base + "; mp_timelimit 10; mp_teammates_are_enemies 1; mp_warmup_end"
}

// ModeFun: menu/soort "5" in de .bat.
var ModeFun = Mode{Key: "5", Name: "Fun", GameType: 0, GameMode: 0, Maps: MapsComp, Rec: RecComp, Rules: rulesFun}

func rulesFun(p RuleParams) string {
	return Base + "; " + AntiGhost + "; mp_maxrounds 16; mp_halftime 1; mp_freezetime 5; mp_friendlyfire 0; " + p.FunCmd + "; mp_warmup_end"
}

// ModeWingman: menu/soort "6" in de .bat.
var ModeWingman = Mode{Key: "6", Name: "Wingman", GameType: 0, GameMode: 2, Maps: MapsWing, Rec: RecWing, Rules: rulesWingman}

func rulesWingman(p RuleParams) string {
	return WingRules(p.Team1, p.Team2)
}

// ModeRetakes: menu/soort "7" in de .bat.
var ModeRetakes = Mode{Key: "7", Name: "Retakes", GameType: 0, GameMode: 5, Maps: MapsRetake, Rec: RecRetake, Rules: rulesRetakes}

func rulesRetakes(p RuleParams) string {
	return RetakeRules(p.Players)
}

// Menu: de regels van het menu van de .bat (toets + omschrijving).
var Menu = []MenuItem{
	{Key: "H", Label: "Server starten op DEZE pc"},
	{Key: "F", Label: "Firewall + netwerk goedzetten (admin)"},
	{Key: "I", Label: "IP-adres en meedoen-info tonen"},
	{Key: "V", Label: "Server-IP, wachtwoord en teamnamen instellen"},
	{Key: "1", Label: "4v4 Competitive, 24 rondes (MR12) + overtime"},
	{Key: "2", Label: "4v4 Kort, 16 rondes (MR8) + overtime"},
	{Key: "3", Label: "Arms Race (gungame)"},
	{Key: "4", Label: "Deathmatch (10 min)"},
	{Key: "5", Label: "Fun-ronde (messen, deagle, zeus, maanlanding ...)"},
	{Key: "6", Label: "Wingman 2v2 (max. 4 spelers)"},
	{Key: "7", Label: "Retakes (4 tot 8 spelers)"},
	{Key: "8", Label: "Workshop-map (aanraders)"},
	{Key: "W", Label: "Warmup stoppen = wedstrijd start"},
	{Key: "P", Label: "Pauze"},
	{Key: "U", Label: "Verder"},
	{Key: "R", Label: "Herstart wedstrijd"},
	{Key: "S", Label: "Teams wisselen"},
	{Key: "B", Label: "Bots eruit"},
	{Key: "O", Label: "Oneven teams (4v3): extra geld of 1 bot"},
	{Key: "A", Label: "Regels opnieuw toepassen"},
	{Key: "C", Label: "Eigen commando / plakken"},
	{Key: "Q", Label: "Afsluiten (de server blijft draaien)"},
}
