package ui

import (
	"errors"
	"unicode/utf16"

	"lielolan/cs2tui/internal/export"
)

// Version is the tool version (set by main from -ldflags).
var Version = "dev"

// ErrNoClipboard: copying is only implemented on Windows.
var ErrNoClipboard = errors.New("kopiëren naar het klembord is niet beschikbaar (alleen op Windows)")

// clipInput is the stdin for clip.exe: UTF-16LE with a BOM, so clip.exe
// treats it as Unicode (emoji and diacritics stay intact).
func clipInput(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2, 2+2*len(u))
	b[0], b[1] = 0xFF, 0xFE
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}

// CopySummary puts the summary (same text as samenvatting.txt) on the clipboard.
func (a *App) CopySummary() (string, error) {
	m, _ := a.Rebuild(false)
	if err := copyToClipboard(export.Summary(m)); err != nil {
		return "", err
	}
	return "Samenvatting staat op het klembord (plakken met Ctrl+V, bijv. in de groepsapp).", nil
}
