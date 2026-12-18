//go:build windows

package server

import "golang.org/x/sys/windows/registry"

// SteamRoots leest de Steam-map uit het register, zoals Find-CS2 in de .bat:
// HKCU\Software\Valve\Steam (SteamPath, InstallPath) en
// HKLM\SOFTWARE\WOW6432Node\Valve\Steam (SteamPath, InstallPath).
func SteamRoots() []string {
	var out []string
	keys := []struct {
		root registry.Key
		path string
	}{
		{registry.CURRENT_USER, `Software\Valve\Steam`},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`},
		{registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`},
	}
	for _, k := range keys {
		key, err := registry.OpenKey(k.root, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		for _, name := range []string{"SteamPath", "InstallPath"} {
			if v, _, err := key.GetStringValue(name); err == nil && v != "" {
				out = append(out, normWin(v))
			}
		}
		key.Close()
	}
	return out
}
