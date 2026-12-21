//go:build !windows

package main

import (
	"errors"
	"os"
	"syscall"
)

var launcherSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// The kernel releases this lock even if the launcher crashes.
func trySessionLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, nil
		}
		return nil, err
	}
	return f, nil
}
