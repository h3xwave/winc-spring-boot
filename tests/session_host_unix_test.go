//go:build integration && (linux || darwin)

package tests

import (
	"os/exec"
	"syscall"
	"testing"
)

// Winc 0.3.1030 uses the same per-task process-group termination for both
// Cancel and its one-hour deadline. Exercise that boundary without waiting.
func TestSessionHostEnd(t *testing.T) {
	checkSessionPicker(t, &hostTask{
		prepare: func(cmd *exec.Cmd) {
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		},
		end: func(cmd *exec.Cmd) error {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		},
	})
}
