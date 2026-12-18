//go:build windows

package server

import (
	"context"
	"errors"
	"os/exec"
)

// RunFirewall maakt de regels via een elevated PowerShell (UAC-vraag; er
// opent een apart venster dat "Gereed." toont). Blokkeert tot dat venster
// dicht is.
func RunFirewall(ctx context.Context, o FirewallOptions) error {
	script, err := FirewallScript(o)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", ElevatedArgs(script)...)
	_, err = cmd.CombinedOutput()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return firewallExitErr(ee.ExitCode())
	}
	return err
}
