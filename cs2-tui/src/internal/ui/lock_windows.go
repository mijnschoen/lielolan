//go:build windows

package ui

import (
	"os"

	"golang.org/x/sys/windows"
)

// The locked byte range lies far beyond the file content (offset 4 GiB), so
// a second instance can still read the PID at the start of the file.
func lockOverlapped() *windows.Overlapped { return &windows.Overlapped{OffsetHigh: 1} }

func lockFile(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, lockOverlapped())
}

func unlockFile(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, lockOverlapped())
}
