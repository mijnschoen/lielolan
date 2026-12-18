package ui

import (
	"bytes"
	"errors"
	"runtime"
	"strings"
	"testing"
)

func TestClipInput(t *testing.T) {
	got := clipInput("é😀")
	want := []byte{0xFF, 0xFE, 0xE9, 0x00, 0x3D, 0xD8, 0x00, 0xDE}
	if !bytes.Equal(got, want) {
		t.Fatalf("% x", got)
	}
}

func TestCopyAndExportVisible(t *testing.T) {
	a, _ := newTestApp(t)
	m := NewModel(a)
	m.tab = TabStats
	m.sm, _ = a.Rebuild(true)
	if v := strings.Join(m.statsLines(), "\n"); !strings.Contains(v, "E = exporteren") || !strings.Contains(v, "C = samenvatting kopiëren") {
		t.Fatalf("export/kopiëren niet zichtbaar:\n%s", v)
	}
	if runtime.GOOS != "windows" {
		if _, err := a.CopySummary(); !errors.Is(err, ErrNoClipboard) {
			t.Fatalf("kopiëren: %v", err)
		}
	}
	if cmd := press(m, "c"); cmd == nil {
		t.Fatal("C geeft geen actie")
	}
	old := Version
	defer func() { Version = old }()
	Version = "test-1"
	if l := a.InfoLines(); !strings.Contains(l[len(l)-1], "test-1") {
		t.Fatalf("info: %q", l)
	}
	m.width = 300
	if !strings.Contains(m.statusBar(), "versie test-1") {
		t.Fatal(m.statusBar())
	}
}
