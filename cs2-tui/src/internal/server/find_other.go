//go:build !windows

package server

// SteamRoots: buiten Windows is er geen register; Find vindt dan niets.
func SteamRoots() []string { return nil }
