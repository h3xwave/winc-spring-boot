package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHomebrewMaven(t *testing.T) {
	root := t.TempDir()
	java := "java"
	if runtime.GOOS == "windows" {
		java = "java.exe"
	}
	entryFile(t, root, "bin/"+java, "")
	entryFile(t, root, "libexec/bin/m2.conf", "")
	entryFile(t, root, "libexec/boot/plexus-classworlds-fixture.jar", "")
	t.Setenv("JAVA_HOME", root)
	t.Setenv("MAVEN_HOME", root)
	got, err := binaries(root)
	if err != nil || got.mavenHome != filepath.Join(root, "libexec") {
		t.Fatalf("unexpected Maven distribution: %+v %v", got, err)
	}
}

func TestProjectWrapper(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project with spaces")
	java, wrapper := "java", "mvnw"
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\"\nexit 19\n"
	if runtime.GOOS == "windows" {
		java, wrapper = "java.exe", "mvnw.cmd"
		script = "@echo off\r\n:next\r\nif \"%~1\"==\"\" exit /b 19\r\necho %~1\r\nshift\r\ngoto next\r\n"
	}
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", java), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JAVA_HOME", root)
	for _, name := range []string{"PATH", "MAVEN_HOME", "M2_HOME"} {
		t.Setenv(name, "")
	}
	t.Setenv("MAVEN_ARGS", `"wrapper parses this`)
	path := filepath.Join(root, wrapper)
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	tools, err := binaries(root)
	if err != nil || tools.wrapper != path || tools.mavenHome != "" {
		t.Fatalf("binaries: %+v, %v", tools, err)
	}
	var out bytes.Buffer
	m, err := newMaven(tools, root, &out, &out)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-pl", "./module one", "-P", "dev,local", "-Doutput=" + filepath.Join(root, "output file"), "-Dkey=value"}
	err = m.command(context.Background(), args...)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 19 {
		t.Fatalf("wrapper status lost: %v, output %q", err, out.String())
	}
	if got, want := strings.ReplaceAll(out.String(), "\r\n", "\n"), "-B\n-ntp\n"+strings.Join(args, "\n")+"\n"; got != want {
		t.Fatalf("wrapper received %q; want %q", got, want)
	}
	if runtime.GOOS == "windows" {
		if err := m.command(context.Background(), strings.Repeat("x", 8192)); err == nil || !strings.Contains(err.Error(), "limit") {
			t.Errorf("oversized argument: %v", err)
		}
		for _, c := range "\x00\r\n\"'&|<>^%!()" {
			out.Reset()
			err := m.command(context.Background(), "-P", "prod"+string(c)+"dev")
			if err == nil || !strings.Contains(err.Error(), "unsupported mvnw.cmd") || out.Len() != 0 {
				t.Errorf("unsafe argument with %q: %v, output %q", c, err, out.String())
			}
		}
	}
}
