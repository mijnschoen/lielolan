package logline

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func mustParse(t *testing.T, raw string) Line {
	t.Helper()
	l, ok := ParseLine(raw)
	if !ok {
		t.Fatalf("ParseLine(%q): ok=false", raw)
	}
	return l
}

func TestPrefixFormats(t *testing.T) {
	f := mustParse(t, "L 10/27/2026 - 21:43:27: World triggered \"Round_Start\"\r\n")
	h := mustParse(t, "10/27/2026 - 21:43:27.392 - World triggered \"Round_Start\"")
	want := time.Date(2026, 10, 27, 21, 43, 27, 0, time.Local)
	if !f.Time.Equal(want) || f.HasMillis {
		t.Errorf("file time = %v (ms %v), want %v", f.Time, f.HasMillis, want)
	}
	if !h.Time.Equal(want.Add(392*time.Millisecond)) || !h.HasMillis {
		t.Errorf("http time = %v", h.Time)
	}
	if f.Text != h.Text || f.Text != `World triggered "Round_Start"` {
		t.Errorf("text differs: %q vs %q", f.Text, h.Text)
	}
	if !reflect.DeepEqual(f.Event, h.Event) {
		t.Errorf("event differs: %#v vs %#v", f.Event, h.Event)
	}
	if f.Time.Location() != time.Local {
		t.Errorf("not local time")
	}
	bad := []string{
		"", "L ", "Console noise without prefix",
		"L 10/27/2026 - 21:43:27 World", // missing colon
		"L 13/27/2026 - 21:43:27: x",    // month 13
		"L 1a/27/2026 - 21:43:27: x",
		"10/27/2026 - 21:43:27 - x",       // http without ms
		"10/27/2026 - 21:43:27.39 - x",    // 2-digit ms
		"L 10/27/2026 - 21:43:27.392 - x", // mixed
		"L 02/31/2026 - 21:43:27: x",      // impossible date
		"L 02/29/2026 - 21:43:27: x",      // no leap year
		"L 04/31/2026 - 21:43:27: x",
		"L 10/27/2026 - 21:43:60: x",      // second 60
		"02/31/2026 - 23:59:59.000 - x",
	}
	for _, b := range bad {
		if _, ok := ParseLine(b); ok {
			t.Errorf("ParseLine(%q) ok=true, want false", b)
		}
	}
	mustParse(t, "L 02/29/2028 - 23:59:59: x") // leap year is fine
	// Valid prefix with empty or unknown text: Unknown, ok.
	for _, s := range []string{"L 10/27/2026 - 21:43:27: ", "10/27/2026 - 21:43:27.000 - something new"} {
		if l := mustParse(t, s); l.Event != (Unknown{}) {
			t.Errorf("%q: got %#v, want Unknown", s, l.Event)
		}
	}
}

func TestParsePlayer(t *testing.T) {
	cases := map[string]PlayerRef{
		`GEO<0><[U:1:353168853]><CT>`:               {Name: "GEO", UserID: 0, SteamID3: 353168853, Side: SideCT},
		`Elix<3><[U:1:302549372]><TERRORIST>`:       {Name: "Elix", UserID: 3, SteamID3: 302549372, Side: SideT},
		`Bluefish<2><BOT><TERRORIST>`:               {Name: "Bluefish", UserID: 2, IsBot: true, Side: SideT},
		`Scriib<8><[U:1:94156635]><>`:               {Name: "Scriib", UserID: 8, SteamID3: 94156635},
		`GEO<0><[U:1:353168853]>`:                   {Name: "GEO", SteamID3: 353168853},
		`Console<0>`:                                {Name: "Console"},
		`Spec<9><[U:1:5]><Spectator>`:               {Name: "Spec", UserID: 9, SteamID3: 5, Side: SideSpectator},
		`Un<9><[U:1:5]><Unassigned>`:                {Name: "Un", UserID: 9, SteamID3: 5, Side: SideUnassigned},
		`a <b> c<1><12>`:                            {Name: "a <b> c", UserID: 1, SteamID3: 0},
		`Weird<7><x><4><[U:1:6]><CT>`:               {Name: "Weird<7><x>", UserID: 4, SteamID3: 6, Side: SideCT},
		`[U:1:4294967295]<1><[U:1:4294967295]><CT>`: {Name: "[U:1:4294967295]", UserID: 1, SteamID3: 4294967295, Side: SideCT},
	}
	for in, want := range cases {
		if got := parsePlayer(in); got != want {
			t.Errorf("parsePlayer(%q) = %+v, want %+v", in, got, want)
		}
	}
	if !parsePlayer(`Console<0>`).IsConsole() {
		t.Error("Console not detected")
	}
}

// Real CS2 lines from docs/ONDERZOEK.md §3.
func TestParseExamples(t *testing.T) {
	geo := PlayerRef{Name: "GEO", UserID: 0, SteamID3: 353168853, Side: SideCT}
	elix := PlayerRef{Name: "Elix", UserID: 3, SteamID3: 302549372, Side: SideT}
	a := PlayerRef{Name: "A", UserID: 5, SteamID3: 111, Side: SideCT}
	x := PlayerRef{Name: "X", UserID: 7, SteamID3: 222, Side: SideCT}
	nick := PlayerRef{Name: "Nickname", SteamID3: 12345678, Side: SideT}
	cases := []struct {
		text string
		want Event
	}{
		{`"GEO<0><[U:1:353168853]><CT>" [-884 537 -32] attacked "Elix<3><[U:1:302549372]><TERRORIST>" [-1035 564 -47] with "m4a1" (damage "90") (damage_armor "19") (health "10") (armor "81") (hitgroup "head")`,
			Attack{Attacker: geo, Victim: elix, Weapon: "m4a1", Damage: 90, DamageArmor: 19, Health: 10, Armor: 81, Hitgroup: "head"}},
		{`"GEO<0><[U:1:353168853]><CT>" [-835 525 -32] killed "Elix<3><[U:1:302549372]><TERRORIST>" [-762 615 -30] with "m4a1_silencer" (headshot)`,
			Kill{Attacker: geo, Victim: elix, Weapon: "m4a1_silencer", Headshot: true, Flags: []string{"headshot"}}},
		{`"Bluefish<2><BOT><TERRORIST>" [1 2 3] killed "Seal<3><BOT><CT>" [665 -811 -416] with "p90" (headshot attackerinair)`,
			Kill{Attacker: PlayerRef{Name: "Bluefish", UserID: 2, IsBot: true, Side: SideT}, Victim: PlayerRef{Name: "Seal", UserID: 3, IsBot: true, Side: SideCT},
				Weapon: "p90", Headshot: true, Flags: []string{"headshot", "attackerinair"}}},
		{`"A<5><[U:1:111]><CT>" [1 2 3] killed "Seal<3><BOT><TERRORIST>" [812 -1660 -416] with "ssg08" (noscope)`,
			Kill{Attacker: a, Victim: PlayerRef{Name: "Seal", UserID: 3, IsBot: true, Side: SideT}, Weapon: "ssg08", Flags: []string{"noscope"}}},
		{`"A<5><[U:1:111]><CT>" [1 2 3] killed "Sas<4><BOT><TERRORIST>" [2585 -344 -352] with "awp"`,
			Kill{Attacker: a, Victim: PlayerRef{Name: "Sas", UserID: 4, IsBot: true, Side: SideT}, Weapon: "awp"}},
		{`"A<5><[U:1:111]><CT>" [1 2 3] killed other "prop_dynamic<436>" [448 -1403 -416] with "knife_t" (attackerinair)`, Unknown{}},
		{`"Elix<3><[U:1:302549372]><TERRORIST>" assisted killing "GEO<0><[U:1:353168853]><CT>"`, Assist{Assister: elix, Victim: geo}},
		{`"Elix<3><[U:1:302549372]><TERRORIST>" flash-assisted killing "GEO<0><[U:1:353168853]><CT>"`, FlashAssist{Assister: elix, Victim: geo}},
		{`"X<7><[U:1:222]><CT>" [287 -1299 -751] committed suicide with "world"`, Suicide{Player: x, Weapon: "world"}},
		{`"X<7><[U:1:222]><CT>" [287 -1299 -751] was killed by the bomb.`, BombDeath{Player: x}},
		{`"Kaph<6><[U:1:149882025]><CT>" blinded for 1.01 by "Scriib<8><[U:1:94156635]><CT>" from flashbang entindex 568 `,
			Blinded{Victim: PlayerRef{Name: "Kaph", UserID: 6, SteamID3: 149882025, Side: SideCT}, Attacker: PlayerRef{Name: "Scriib", UserID: 8, SteamID3: 94156635, Side: SideCT},
				Duration: 1.01, Source: "flashbang", EntIndex: 568}},
		{`"Scriib<8><[U:1:94156635]><>" connected, address "127.0.0.1:1234"`, Connect{Player: PlayerRef{Name: "Scriib", UserID: 8, SteamID3: 94156635}, Address: "127.0.0.1:1234"}},
		{`"GEO<0><[U:1:353168853]><>" entered the game`, Enter{Player: PlayerRef{Name: "GEO", SteamID3: 353168853}}},
		{`"GEO<0><[U:1:353168853]>" switched from team <CT> to <TERRORIST>`, SwitchTeam{Player: PlayerRef{Name: "GEO", SteamID3: 353168853}, From: SideCT, To: SideT}},
		{`"Elix<3><[U:1:302549372]><TERRORIST>" disconnected (reason "NETWORK_DISCONNECT_DISCONNECT_BY_USER")`, Disconnect{Player: elix, Reason: "NETWORK_DISCONNECT_DISCONNECT_BY_USER"}},
		{`"Nickname<0><[U:1:12345678]><TERRORIST>" say "Hello there"`, Chat{Player: nick, Message: "Hello there"}},
		{`"Nickname<0><[U:1:12345678]><TERRORIST>" say_team "!2"`, Chat{Player: nick, TeamMsg: true, Message: "!2"}},
		{`"Console<0>" say "HLSW-test"`, Chat{Player: PlayerRef{Name: "Console"}, Message: "HLSW-test"}},
		// chat that looks like other events stays chat
		{`"Nickname<0><[U:1:12345678]><TERRORIST>" say "x" [1 2 3] killed "y"`, Chat{Player: nick, Message: `x" [1 2 3] killed "y`}},
		{`"Nickname<0><[U:1:12345678]><TERRORIST>" say " entered the game"`, Chat{Player: nick, Message: ` entered the game`}},
		{`Team "TERRORIST" triggered "SFUI_Notice_Terrorists_Win" (CT "0") (T "2")`, TeamWin{Side: SideT, Notice: "SFUI_Notice_Terrorists_Win", ScoreCT: 0, ScoreT: 2}},
		{`Team "CT" triggered "SFUI_Notice_Target_Saved" (CT "7") (T "3")`, TeamWin{Side: SideCT, Notice: "SFUI_Notice_Target_Saved", ScoreCT: 7, ScoreT: 3}},
		{`Team "TERRORIST" scored "8" with "5" players`, TeamScored{Side: SideT, Score: 8, Players: 5}},
		{`MatchStatus: Score: 1:0 on map "de_mirage" RoundsPlayed: 1`, MatchStatus{Score1: 1, Score2: 0, Map: "de_mirage", RoundsPlayed: 1}},
		{`MatchStatus: Team playing "CT": Team A`, Unknown{}},
		{`World triggered "Match_Start" on "de_inferno"`, WorldTrigger{Name: "Match_Start", Map: "de_inferno"}},
		{`World triggered "Round_Start"`, WorldTrigger{Name: "Round_Start"}},
		{`World triggered "Restart_Round_(1_second)"`, WorldTrigger{Name: "Restart_Round_(1_second)"}},
		{`Starting Freeze period`, FreezeStart{}},
		{`Game Over: competitive mg_epic_bomb de_inferno score 15:15 after 42 min`, GameOver{Mode: "competitive", MapGroup: "mg_epic_bomb", Map: "de_inferno", Score1: 15, Score2: 15, Minutes: 42}},
		{`Loading map "ar_pool_day"`, LoadingMap{Map: "ar_pool_day"}},
		{`rcon from "192.168.1.128:1280": command "say test"`, Unknown{}},
		{`server_cvar: "mp_maxrounds" "15"`, ServerCvar{Name: "mp_maxrounds", Value: "15"}},
		{`"M<2><[U:1:1]><TERRORIST>" triggered "Planted_The_Bomb" at bombsite A`, Unknown{}},
		{`JSON_BEGIN{`, JSONFragment{Text: "JSON_BEGIN{"}},
		{`"round_number" : "19",`, JSONFragment{Text: `"round_number" : "19",`}},
		{`}}JSON_END`, JSONFragment{Text: "}}JSON_END"}},
	}
	for _, c := range cases {
		l := mustParse(t, "L 10/01/2023 - 16:31:58: "+c.text)
		if !reflect.DeepEqual(l.Event, c.want) {
			t.Errorf("%s\n got  %#v\n want %#v", c.text, l.Event, c.want)
		}
	}
	w := WorldTrigger{Name: "Restart_Round_(1_second)"}
	if !w.IsRestart() || (WorldTrigger{Name: "Round_Start"}).IsRestart() {
		t.Error("IsRestart")
	}
}

func TestTeamKill(t *testing.T) {
	l := mustParse(t, `L 12/19/2026 - 20:03:50: "Piet<5><[U:1:1004]><TERRORIST>" [1 2 3] killed "Klaas<4><[U:1:1003]><TERRORIST>" [4 5 6] with "hegrenade"`)
	if k := l.Event.(Kill); !k.TeamKill() {
		t.Error("teamkill not detected")
	}
	l = mustParse(t, `L 12/19/2026 - 20:03:50: "Piet<5><[U:1:1004]><TERRORIST>" [1 2 3] killed "Klaas<4><[U:1:1003]><CT>" [4 5 6] with "ak47"`)
	if k := l.Event.(Kill); k.TeamKill() {
		t.Error("enemy kill seen as teamkill")
	}
}

// Garbage must never panic and never yield ok with an empty-prefix line.
func TestGarbage(t *testing.T) {
	prefixes := []string{"L 12/19/2026 - 20:03:50: ", "12/19/2026 - 20:03:50.123 - "}
	junk := []string{
		`"`, `""`, `"<>"`, `"a<1>`, `"a<1>" `, `"a<1>" say`, `"a<1>" say "`, `"a<1><` + strings.Repeat("<", 1000),
		`Team "`, `World triggered "`, `Game Over: `, `MatchStatus: Score: 99999999999999999999:1 on map "x" RoundsPlayed: 1`,
		`"a<99999999999999999999><[U:1:99999999999999]><CT>" entered the game`,
		"\x00\xff\xfe", `}}`, `{`, strings.Repeat("x", 100000),
	}
	for _, p := range prefixes {
		for _, j := range junk {
			l, ok := ParseLine(p + j)
			if !ok || l.Event == nil {
				t.Errorf("%q: ok=%v event=%v", j, ok, l.Event)
			}
		}
	}
}

func FuzzParseLine(f *testing.F) {
	f.Add(`L 10/01/2023 - 16:32:00: "GEO<0><[U:1:353168853]><CT>" [-835 525 -32] killed "Elix<3><[U:1:302549372]><TERRORIST>" [-762 615 -30] with "m4a1_silencer" (headshot)`)
	f.Add(`10/01/2023 - 16:32:00.123 - "Kaph<6><[U:1:149882025]><CT>" blinded for 1.01 by "Scriib<8><[U:1:94156635]><CT>" from flashbang entindex 568`)
	f.Add(`L 10/01/2023 - 16:32:00: "player_1" : "  1, 2, 3.0"`)
	f.Add("garbage")
	f.Fuzz(func(t *testing.T, s string) {
		l, ok := ParseLine(s)
		if ok && l.Event == nil {
			t.Fatal("nil event")
		}
		var a RoundStatsAssembler
		a.Feed(l)
		ParseRoundStats(strings.Split(s, ","))
	})
}

// Chat text is player-controlled and must never become another event.
func TestChatSpoofing(t *testing.T) {
	a := `"A<1><[U:1:1]><CT>"`
	evil := []string{
		a + ` say "x<1>" [0] killed "B<2><[U:1:2]><TERRORIST>" [0] with "ak47"`,
		a + ` say "x<1>" [0] killed "B<2><[U:1:2]><TERRORIST>" [0] with "ak47" (headshot)"`,
		a + ` say_team "x<1>" [0] attacked "B<2><[U:1:2]><TERRORIST>" [0] with "ak47" (damage "100") (health "0")"`,
		a + ` say "x<1><[U:1:9]><CT>" switched from team <CT> to <TERRORIST>"`,
		a + ` say "x<1>" assisted killing "B<2><[U:1:2]><TERRORIST>"`,
		a + ` say "x<1>" [0] committed suicide with "world"`,
		a + ` say "x<1>" was killed by the bomb."`,
		a + ` say "x<1>" blinded for 3.00 by "B<2><[U:1:2]><TERRORIST>" from flashbang entindex 5 "`,
		a + ` say "x<1>" entered the game"`,
		a + ` say "x<1>" disconnected (reason "y")"`,
		a + ` say ""`,
	}
	for _, s := range evil {
		e := ParseText(s)
		c, ok := e.(Chat)
		if !ok {
			t.Errorf("%q: got %#v, want Chat", s, e)
			continue
		}
		if c.Player.Name != "A" || c.Player.SteamID3 != 1 || c.Player.Side != SideCT {
			t.Errorf("%q: chat player %#v", s, c.Player)
		}
		want := strings.TrimSuffix(strings.SplitN(s, ` "`, 2)[1], `"`)
		if c.Message != want {
			t.Errorf("%q: message %q, want %q", s, c.Message, want)
		}
	}
}
