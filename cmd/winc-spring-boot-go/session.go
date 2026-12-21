package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type managedKey struct{}

func isManaged(ctx context.Context) bool { return ctx.Value(managedKey{}) == true }

func runProcess(ctx context.Context, cmd *exec.Cmd) error {
	if isManaged(ctx) {
		return managedRun(cmd)
	}
	return cmd.Run()
}

// The gate serializes handoffs, not running applications. Only the launcher
// holding an app lock may stop its own children. We never record or signal a PID.
func sessionGate(root string) (string, *os.File, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, err
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", nil, err
	}
	dir := filepath.Join(base, "winc-spring-boot-go", "sessions", fmt.Sprintf("%x", sha256.Sum256([]byte(root))))
	if !filepath.IsAbs(dir) || within(root, dir) {
		return "", nil, errors.New("session directory must be outside the workspace")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil || within(root, dir) {
		return "", nil, errors.New("invalid session directory")
	}
	gate, err := trySessionLock(filepath.Join(dir, "handoff"))
	if err == nil && gate == nil {
		err = errors.New("a start or stop is in progress; try again shortly")
	}
	return dir, gate, err
}

func sessionPath(dir, id string) string {
	return filepath.Join(dir, fmt.Sprintf("%x.live", sha256.Sum256([]byte(id))))
}

// The toolbar never guesses between multiple running apps. A picker action
// sends the application ID explicitly and works regardless of the active file.
func singleSession(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var active string
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".live") || !entry.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		lock, err := trySessionLock(path)
		if err != nil {
			return "", err
		}
		if lock != nil {
			lock.Close()
			continue
		}
		if active != "" {
			return "", errors.New("multiple Spring Boot apps running; choose one in Configure and click Stop")
		}
		active = path
	}
	return active, nil
}

// Wait for the old owner to finish child cleanup before permitting a new JVM.
func takeSession(ctx context.Context, path string) (*os.File, bool, error) {
	lock, err := trySessionLock(path)
	if err != nil || lock != nil {
		return lock, false, err
	}
	request := path + ".stop"
	f, err := os.OpenFile(request, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return nil, false, err
	}
	if f != nil {
		f.Close()
	}
	defer os.Remove(request)
	limit, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	tick := time.NewTicker(80 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-limit.Done():
			return nil, false, fmt.Errorf("waiting for previous Spring Boot session: %w", limit.Err())
		case <-tick.C:
			lock, err := trySessionLock(path)
			if err != nil || lock != nil {
				return lock, true, err
			}
		}
	}
}

func stopSession(ctx context.Context, root, id string, out io.Writer) error {
	dir, gate, err := sessionGate(root)
	if err != nil {
		return err
	}
	defer gate.Close()
	path := sessionPath(dir, id)
	if id == "" {
		path, err = singleSession(dir)
		if err != nil {
			return err
		}
	}
	if path != "" {
		lock, stopped, err := takeSession(ctx, path)
		if err != nil {
			return err
		}
		lock.Close()
		if stopped {
			fmt.Fprintln(out, "Spring Boot stopped")
			return nil
		}
	}
	fmt.Fprintln(out, "No matching Spring Boot session is running")
	return nil
}

var errStopped = errors.New("stopped from Winc")

func runSession(ctx context.Context, root, id string, out io.Writer, run func(context.Context) error) error {
	dir, gate, err := sessionGate(root)
	if err != nil {
		return err
	}
	path := sessionPath(dir, id)
	lock, restarted, err := takeSession(ctx, path)
	if err != nil {
		gate.Close()
		return err
	}
	defer lock.Close()
	// A dead owner may have left a request. Clear it before releasing the gate.
	if err := os.Remove(path + ".stop"); err != nil && !errors.Is(err, os.ErrNotExist) {
		gate.Close()
		return err
	}
	gate.Close()
	if restarted {
		fmt.Fprintf(out, "[Spring Boot] Restarting %s\n", id)
	}
	ctx, cancel := context.WithCancelCause(context.WithValue(ctx, managedKey{}, true))
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(150 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if _, err := os.Lstat(path + ".stop"); err == nil {
					cancel(errStopped)
					return
				}
			}
		}
	}()
	err = run(ctx)
	cancel(nil)
	<-done
	if errors.Is(context.Cause(ctx), errStopped) {
		return nil
	}
	return err
}
