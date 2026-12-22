package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestManagedHelper(t *testing.T) {
	switch os.Getenv("WINC_MANAGED_STAGE") {
	case "exit":
		os.Exit(37)
	case "parent":
		child := exec.Command(os.Args[0], "-test.run=^TestManagedHelper$")
		child.Env = append(os.Environ(), "WINC_MANAGED_STAGE=child")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Run(); err != nil {
			t.Fatal(err)
		}
	case "child":
		fmt.Print("ready")
		<-time.After(15 * time.Second) // Bound the helper lifetime even on failure.
	}
}

func TestManagedExitCode(t *testing.T) {
	cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestManagedHelper$")
	cmd.Env = append(os.Environ(), "WINC_MANAGED_STAGE=exit")
	var exit *exec.ExitError
	if err := managedRun(cmd); !errors.As(err, &exit) || exit.ExitCode() != 37 {
		t.Fatalf("lost exit status: %v", err)
	}
}

func TestManagedCanceledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestManagedHelper$")
	if err := managedRun(cmd); !errors.Is(err, context.Canceled) || cmd.Process != nil {
		t.Fatalf("started a canceled command: %v, %v", cmd.Process, err)
	}
}

func TestManagedCancelTree(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestManagedHelper$")
	if runtime.GOOS == "windows" {
		if err := os.WriteFile(filepath.Join(dir, "wrapper.bat"), []byte("@\"%WINC_TEST_EXE%\" -test.run=^TestManagedHelper$\r\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd = exec.CommandContext(ctx, commandProcessor(), "/d", "/v:off", "/c", `.\wrapper.bat`)
	}
	cmd.Dir, cmd.Stderr = dir, os.Stderr
	cmd.Env = append(os.Environ(), "WINC_MANAGED_STAGE=parent", "WINC_TEST_EXE="+exe)
	reader, writer := io.Pipe()
	defer reader.Close()
	cmd.Stdout = writer
	done := make(chan error, 1)
	go func() {
		err := managedRun(cmd)
		writer.CloseWithError(err)
		done <- err
	}()
	var marker [5]byte
	if _, err := io.ReadFull(reader, marker[:]); err != nil || string(marker[:]) != "ready" {
		t.Fatalf("helper never became ready: %q %v", marker, err)
	}
	cancel()
	// Every descendant holds stdout. Wait cannot finish until all have exited.
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled tree reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("descendant still holds stdout after cancellation")
	}
}
