//go:build !windows

package server

import "context"

// RunFirewall kan alleen op Windows.
func RunFirewall(ctx context.Context, o FirewallOptions) error {
	if _, err := FirewallScript(o); err != nil {
		return err
	}
	return ErrUnsupported
}
