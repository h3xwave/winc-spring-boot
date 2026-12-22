//go:build linux || darwin

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// Winc stops a background task by killing its process group. Keep just a
// foreground proxy in that group. The session owner retains its lock and can
// finish stopping its own children even if the proxy gets no shutdown signal.
func platformEntry(ctx context.Context, args []string) int {
	const owner = "__session_owner"
	if len(args) != 0 && args[0] == owner {
		// The only writer belongs to our proxy. Never pass the reader to tools.
		syscall.CloseOnExec(3)
		lifetime := os.NewFile(3, "launcher-lifetime")
		defer lifetime.Close()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		// Winc can also close its output pipes during cancellation. A write
		// to a closed stdout/stderr must not kill the owner before cleanup.
		signal.Ignore(syscall.SIGPIPE)
		go func() {
			var b [1]byte
			_, _ = lifetime.Read(b[:])
			cancel()
		}()
		return reportExit(runCLI(ctx, args[1:], os.Stdout, os.Stderr))
	}
	request, err := parseInvocation(args)
	if err != nil || !request.managed {
		return reportExit(runCLI(ctx, args, os.Stdout, os.Stderr))
	}

	exe, err := os.Executable()
	if err != nil {
		return reportExit(err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return reportExit(err)
	}
	defer reader.Close()
	defer writer.Close()
	cmd := exec.CommandContext(ctx, exe, append([]string{owner}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.ExtraFiles = []*os.File{reader}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Cancel = writer.Close // explicit signal and abrupt proxy exit mean EOF
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		return exit.ExitCode() // the owner already printed the command error
	}
	return reportExit(err)
}
