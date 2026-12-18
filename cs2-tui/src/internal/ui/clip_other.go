//go:build !windows

package ui

func copyToClipboard(string) error { return ErrNoClipboard }
