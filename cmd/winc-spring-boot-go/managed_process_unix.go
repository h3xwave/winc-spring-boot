//go:build linux || darwin

package main

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func managedRun(cmd *exec.Cmd) error {
	// A fresh session also creates a private process group. Setpgid alone can
	// suspend a Gradle client reading the launcher's terminal with SIGTTIN.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Cancel != nil {
		cmd.Cancel = func() error {
			if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
				return err
			}
			err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			if errors.Is(err, syscall.ESRCH) {
				return os.ErrProcessDone
			}
			return err
		}
	}
	return cmd.Run()
}
