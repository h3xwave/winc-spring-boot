package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func sessionCache(t *testing.T) {
	t.Helper()
	cache := t.TempDir()
	for _, key := range []string{"HOME", "LOCALAPPDATA", "XDG_CACHE_HOME"} {
		t.Setenv(key, cache)
	}
}

func TestSessionControls(t *testing.T) {
	sessionCache(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root, other := t.TempDir(), t.TempDir()
	start := func(root, id string) <-chan error {
		t.Helper()
		started := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			done <- runSession(ctx, root, id, io.Discard, func(ctx context.Context) error {
				close(started)
				<-ctx.Done()
				return ctx.Err()
			})
		}()
		select {
		case <-started:
		case err := <-done:
			t.Fatalf("start %q: %v", id, err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return done
	}
	stop := func(root string, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := runCLI(ctx, append([]string{"stop", "--root", root}, args...), &out, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	first := start(root, "a")
	second := start(root, "b")
	independent := start(other, "a")
	if err := stopSession(ctx, root, "", "", io.Discard); err == nil || !strings.Contains(err.Error(), "multiple") {
		t.Fatalf("ambiguous stop: %v", err)
	}
	list := func() map[string]string {
		t.Helper()
		var out bytes.Buffer
		if err := runCLI(ctx, []string{"sessions", "--root", root}, &out, &out); err != nil {
			t.Fatal(err)
		}
		result := make(map[string]string)
		for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
			if line == "" {
				continue
			}
			token, id, ok := strings.Cut(line, "\t")
			if !ok || token == "" || id == "" {
				t.Fatalf("bad picker row: %q", line)
			}
			result[id] = token
		}
		return result
	}
	old := list()
	if len(old) != 2 || old["a"] == "" || old["b"] == "" {
		t.Fatal(old)
	}
	replacement := start(root, "a")
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	for _, ch := range []<-chan error{second, independent, replacement} {
		select {
		case err := <-ch:
			t.Fatalf("unrelated or replacement app exited: %v", err)
		default:
		}
	}
	// An invalid project must not make a running service impossible to stop.
	entryFile(t, root, configFile, "invalid")
	current := list()
	if current["a"] == old["a"] || current["b"] != old["b"] {
		t.Fatalf("unexpected sessions %v", current)
	}
	if out := stop(root, "--session="+old["a"]); !strings.Contains(out, "No matching") {
		t.Fatal(out)
	}
	stop(root, "--session="+current["b"])
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	if err := runCLI(ctx, []string{"stop", "--root", root, "--session="}, io.Discard, io.Discard); err == nil {
		t.Fatal("empty selection stopped the only app")
	}
	if sessions := list(); len(sessions) != 1 || sessions["a"] != current["a"] {
		t.Fatal(sessions)
	}
	stop(root)
	if err := <-replacement; err != nil {
		t.Fatal(err)
	}
	if out := stop(root); !strings.Contains(out, "No matching") {
		t.Fatal(out)
	}
	if sessions := list(); len(sessions) != 0 {
		t.Fatal(sessions)
	}
	stop(other)
	if err := <-independent; err != nil {
		t.Fatal(err)
	}
}

func TestSessionHandoffTimeout(t *testing.T) {
	sessionCache(t)
	root := t.TempDir()
	dir, gate, err := sessionGate(root)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := trySessionLock(sessionPath(dir, "busy"))
	gate.Close()
	if err != nil || lock == nil {
		t.Fatalf("lock: %v", err)
	}
	defer lock.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	err = runSession(ctx, root, "busy", io.Discard, func(context.Context) error {
		t.Fatal("started another process before the previous owner exited")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "waiting for previous") {
		t.Fatal(err)
	}
}
