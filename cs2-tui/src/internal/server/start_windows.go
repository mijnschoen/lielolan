//go:build windows

package server

import (
	"strings"
	"syscall"
	"unsafe"
)

const createNewConsole = 0x00000010 // CREATE_NEW_CONSOLE

// Start start exe met args in een eigen consolevenster, met de map van de exe
// als werkmap, en wacht niet (zoals Start-Process in de .bat). Er worden geen
// handles doorgegeven, zodat de server zijn eigen console gebruikt.
func Start(exe string, args []string) (int, error) {
	parts := []string{syscall.EscapeArg(exe)}
	for _, a := range args {
		parts = append(parts, syscall.EscapeArg(a))
	}
	cmdLine, err := syscall.UTF16PtrFromString(strings.Join(parts, " "))
	if err != nil {
		return 0, err
	}
	app, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	dir, err := syscall.UTF16PtrFromString(winDir(exe))
	if err != nil {
		return 0, err
	}
	si := &syscall.StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(*si))
	pi := &syscall.ProcessInformation{}
	if err := syscall.CreateProcess(app, cmdLine, nil, nil, false, createNewConsole, nil, dir, si, pi); err != nil {
		return 0, err
	}
	syscall.CloseHandle(pi.Thread)
	syscall.CloseHandle(pi.Process)
	return int(pi.ProcessId), nil
}
