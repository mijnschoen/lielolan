package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// LockFileName is the lock file in the data dir: one running tool per data dir.
const LockFileName = "lielolan-cs2.lock"

// ErrAlreadyRunning: another instance uses the same data dir.
var ErrAlreadyRunning = errors.New("de tool draait al")

// dataLock holds an OS file lock (flock on Linux, LockFileEx on Windows) on
// <data>/lielolan-cs2.lock. The OS releases it when the process ends, also
// after a crash, so a stale file never blocks: only a living process does.
type dataLock struct {
	f *os.File
}

// acquireLock takes the lock or returns an error wrapping ErrAlreadyRunning.
func acquireLock(dir string) (*dataLock, error) {
	path := filepath.Join(dir, LockFileName)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("lockbestand %s: %w", path, err)
	}
	if lockFile(f) != nil {
		pid := readPID(f)
		f.Close()
		if pid != "" {
			pid = ", PID " + pid
		}
		return nil, fmt.Errorf("%w met datamap %s%s. Sluit eerst dat venster (of gebruik --data voor een andere datamap); "+
			"twee keer tegelijk geeft dubbele statistieken.", ErrAlreadyRunning, dir, pid)
	}
	// Ours: write our PID (informative only; the OS lock decides).
	_ = f.Truncate(0)
	_, _ = f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\r\n"), 0)
	return &dataLock{f: f}, nil
}

func readPID(f *os.File) string {
	b := make([]byte, 32)
	n, _ := f.ReadAt(b, 0)
	return strings.TrimSpace(string(b[:n]))
}

// release unlocks and closes; the file stays (harmless, see acquireLock).
func (l *dataLock) release() {
	if l == nil || l.f == nil {
		return
	}
	_ = unlockFile(l.f)
	_ = l.f.Close()
	l.f = nil
}
