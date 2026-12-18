package presets

import (
	"strings"
	"testing"
)

func TestCompRules(t *testing.T) {
	r := CompRules(24, "Zolder", "Kelder")
	for _, want := range []string{Base + "; mp_maxrounds 24;", "; " + AntiGhost + ";", `mp_teamname_1 "Zolder"`, `mp_teamname_2 "Kelder"`, "mp_warmup_start"} {
		if !strings.Contains(r, want) {
			t.Errorf("CompRules mist %q", want)
		}
	}
}

func TestRetakeRules(t *testing.T) {
	for n, want := range map[int]string{4: "t_count 2; mp_retake_ct_count 2", 7: "t_count 3; mp_retake_ct_count 4", 8: "t_count 4; mp_retake_ct_count 4"} {
		if r := RetakeRules(n); !strings.Contains(r, "mp_retake_"+want) {
			t.Errorf("RetakeRules(%d) = %s", n, r)
		}
	}
}

func TestModes(t *testing.T) {
	if len(Modes()) != 7 {
		t.Fatal("verwacht 7 modi")
	}
	m, ok := ModeByKey("3")
	if !ok || m.GameType != 1 || m.GameMode != 0 || m.Maps[0] != "ar_shoots" || m.Rec != RecAR {
		t.Fatalf("Arms Race: %+v", m)
	}
	f, _ := FindOption(Fun, "1")
	if r := ModeFun.Rules(RuleParams{FunCmd: f.Cmd}); !strings.Contains(r, "mp_friendlyfire 0; "+f.Cmd+"; mp_warmup_end") {
		t.Fatalf("fun: %s", r)
	}
	if r := WorkshopMode("comp").Rules(RuleParams{Team1: "A", Team2: "B", Extra: "foo 1"}); r != CompRules(16, "A", "B")+"; foo 1" {
		t.Fatalf("workshop comp: %s", r)
	}
	if r := WorkshopMode("ar").Rules(RuleParams{}); r != Base+"; mp_warmup_end" {
		t.Fatalf("workshop ar: %s", r)
	}
	if WorkshopMode("casual").GameMode != 0 || WorkshopMode("xyz").Name != "WorkshopCasual" {
		t.Fatal("workshop casual")
	}
}
