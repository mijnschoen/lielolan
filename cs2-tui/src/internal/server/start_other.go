//go:build !windows

package server

// Start kan alleen op Windows.
func Start(exe string, args []string) (int, error) { return 0, ErrUnsupported }
