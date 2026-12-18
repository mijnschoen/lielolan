package main

import (
	"bytes"
	"os"
	"testing"
)

const batPath = "../../../../../lielolan/LieLoLan-CS2.bat"

// TestGeneratedUpToDate faalt als presets_gen.go niet meer overeenkomt met de .bat.
// Oplossen: cd cs2-tui/src && go generate ./internal/presets
func TestGeneratedUpToDate(t *testing.T) {
	bat, err := os.ReadFile(batPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := Generate(bat)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../presets_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("presets_gen.go loopt niet synchroon met LieLoLan-CS2.bat; draai go generate ./internal/presets")
	}
}

func TestConvertString(t *testing.T) {
	vars := map[string]string{"Base": "Base", "x": "x", "$Cfg.Team1": "team1"}
	got, rest, err := convertString("\"$Base$x; a `\"$($Cfg.Team1)`\" b\" }", vars)
	if err != nil {
		t.Fatal(err)
	}
	if want := `Base + x + "; a \"" + team1 + "\" b"`; got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
	if rest != " }" {
		t.Fatalf("rest %q", rest)
	}
	if _, _, err := convertString(`"$Onbekend"`, vars); err == nil {
		t.Fatal("onbekende variabele moet een fout geven")
	}
}

func TestGenerateRejectsChangedShape(t *testing.T) {
	bat, err := os.ReadFile(batPath)
	if err != nil {
		t.Fatal(err)
	}
	broken := bytes.Replace(bat, []byte("$t = [math]::Floor($N / 2)"), []byte("$t = [math]::Ceiling($N / 2)"), 1)
	if _, err := Generate(broken); err == nil {
		t.Fatal("gewijzigde Get-RetakeRules moet een fout geven")
	}
	broken = bytes.Replace(bat, []byte("$($Cfg.Team1)"), []byte("$($Cfg.Team9)"), 1)
	if _, err := Generate(broken); err == nil {
		t.Fatal("onbekende subexpressie moet een fout geven")
	}
}
