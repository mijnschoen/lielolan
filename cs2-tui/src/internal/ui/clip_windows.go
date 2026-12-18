//go:build windows

package ui

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// copyToClipboard pipes the text into clip.exe (UTF-16LE with BOM).
func copyToClipboard(s string) error {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
	cmd := exec.Command("clip.exe")
	cmd.Stdin = bytes.NewReader(clipInput(s))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("clip.exe: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
