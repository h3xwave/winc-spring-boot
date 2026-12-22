package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func launchProjectFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte("<project/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".winc")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	config := `{
		"version": 1, "defaultApp": "admin", "javaHome": "a local jdk",
		"apps": [{"id":"admin","module":".","mainClass":"demo.Admin","args":["original"],"jvmArgs":["-ea"],"profiles":["base"],"mavenProfiles":["compile"],"env":{"SECRET":"never show me"}}],
		"launchConfigurations":[{"id":"test","name":"Test run","app":"admin","jvmArgs":[],"args":["one value"],"springProfiles":["testing"],"mavenProfiles":[],"env":{},"debugSuspend":false,"debugPort":5105}],
		"defaultLaunch":"test"
	}`
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(configFile)), append([]byte{0xef, 0xbb, 0xbf}, []byte(config)...), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestNamedConfigurationCompatibilityAndEditing(t *testing.T) {
	root := launchProjectFixture(t)
	sessionCache(t)
	ctx := context.Background()
	p, err := readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	a, l, err := p.selectConfiguration("", "", "")
	if err != nil || l.ID != "test" || len(a.JVMArgs) != 0 || len(a.Env) != 0 || len(a.MavenProfiles) != 0 ||
		len(a.Profiles) != 1 || a.Profiles[0] != "testing" || a.Args[0] != "one value" || a.DebugPort != 5105 ||
		l.DebugSuspend == nil || *l.DebugSuspend {
		t.Fatalf("wrong effective named configuration: %+v %+v %v", a, l, err)
	}
	legacy, l, err := p.selectConfiguration("app:admin", "", "")
	if err != nil || l.ID != "" || legacy.ID != "admin" || legacy.Args[0] != "original" || legacy.JVMArgs[0] != "-ea" {
		t.Fatalf("legacy application did not remain addressable: %+v %+v %v", legacy, l, err)
	}
	if err := runCLI(ctx, []string{"configuration-info", "--root", root, "--configuration=app:admin"}, new(bytes.Buffer), io.Discard); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	run := func(mode, selection, name string) error {
		args := []string{mode, "--root", root, "--configuration", selection}
		if name != "" {
			args = append(args, "--name", name)
		}
		return runCLI(ctx, args, &out, io.Discard)
	}
	if err := run("new-configuration", "app:admin", "本地开发"); err != nil {
		t.Fatal(err)
	}
	if err := run("copy-configuration", "launch:test", "本地开发"); err != nil {
		t.Fatal(err)
	}
	if err := run("default-configuration", "launch:launch-2", ""); err != nil {
		t.Fatal(err)
	}
	p, err = readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	copied, found := p.findLaunch("launch-2")
	if !found || p.DefaultLaunch != copied.ID || copied.Env == nil || len(*copied.Env) != 0 ||
		copied.JVMArgs == nil || len(*copied.JVMArgs) != 0 || copied.DebugSuspend == nil || *copied.DebugSuspend {
		t.Fatalf("copy/default lost explicit overrides: %+v", copied)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(configFile)))
	if err != nil || !bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) || !bytes.Contains(raw, []byte(`"javaHome": "a local jdk"`)) {
		t.Fatalf("editing must preserve relative project data and BOM: %v", err)
	}
	out.Reset()
	if err := run("configuration-info", "app:admin", ""); err != nil || strings.Contains(out.String(), "never show me") {
		t.Fatalf("preview exposed an environment value or failed: %v", err)
	}
	if err := run("default-configuration", "launch:missing", ""); err == nil {
		t.Fatal("accepted an invalid default")
	}
	unchanged, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(configFile)))
	if err != nil || !bytes.Equal(raw, unchanged) {
		t.Fatal("an unsuccessful operation changed the original file")
	}
}

func TestNamedDefaultFollowsActiveSourceOrFallsBack(t *testing.T) {
	root := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("pom.xml", "<project/>")
	write("README.md", "# workspace")
	write("admin/pom.xml", "<project/>")
	write("agent/pom.xml", "<project/>")
	write("agent/src/main/java/demo/Other.java", `package demo; class Other { public static void main(String[] a) {} }`)
	write(configFile, `{"version":1,"defaultLaunch":"local","apps":[
		{"id":"admin","module":"admin","mainClass":"demo.Admin","args":[]},
		{"id":"agent","module":"agent","mainClass":"demo.Agent","args":[]}],
		"launchConfigurations":[{"id":"local","name":"Local admin","app":"admin"}]}`)
	p, err := readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ file, app, launch string }{
		{"README.md", "admin", "local"},
		{"agent/src/main/java/demo/Agent.java", "agent", ""},
	} {
		a, l, err := p.selectConfiguration("", "", filepath.Join(root, tc.file))
		if err != nil || a.ID != tc.app || l.ID != tc.launch {
			t.Errorf("%s selected %s %s: %v", tc.file, a.ID, l.ID, err)
		}
	}
	if _, _, err := p.selectConfiguration("", "", filepath.Join(root, "agent/src/main/java/demo/Other.java")); err == nil {
		t.Fatal("named default masked an unconfigured active main class")
	}
}

func TestEditBrokenConfigurationAndRejectEmptyRunSelection(t *testing.T) {
	root := launchProjectFixture(t)
	path := filepath.Join(root, filepath.FromSlash(configFile))
	broken := []byte("{\n")
	if err := os.WriteFile(path, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{"edit-config", "--root", root}, io.Discard, io.Discard); err != nil {
		t.Fatalf("Edit must be able to open malformed JSON: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(broken, data) {
		t.Fatal("Edit rewrote the existing file")
	}
	if _, err := parseInvocation([]string{"run", "--configuration="}); err == nil {
		t.Fatal("an empty chooser must not silently fall back to the default app")
	}
}

func TestDebugExplicitArgsOutrankEditorFallback(t *testing.T) {
	r, err := parseInvocation([]string{"debug", "--port", "5555", "--suspend=false", "--default-port", "5005", "--default-suspend=true"})
	if err != nil || r.port != 5555 || r.suspend || !r.explicitPort || !r.explicitSuspend {
		t.Fatalf("explicit arguments lost to editor fallback: %+v, %v", r, err)
	}
	r, err = parseInvocation([]string{"debug", "--default-port", "5015", "--default-suspend=true"})
	if err != nil || r.port != 5015 || !r.suspend || r.explicitSuspend || r.explicitPort {
		t.Fatalf("wrong fallback: %+v, %v", r, err)
	}
}

func TestNamedSessionPolicies(t *testing.T) {
	root := t.TempDir()
	sessionCache(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	start := func(profile launchConfiguration) <-chan error {
		t.Helper()
		ready := make(chan struct{})
		ended := make(chan error, 1)
		go func() {
			ended <- ownSession(ctx, root, "same-app", profile, io.Discard, func(ctx context.Context) error {
				close(ready)
				<-ctx.Done()
				return ctx.Err()
			})
		}()
		select {
		case <-ready:
		case err := <-ended:
			t.Fatalf("session did not start: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return ended
	}
	single := launchConfiguration{ID: "one", Name: "One", InstancePolicy: "single"}
	parallel := launchConfiguration{ID: "two", Name: "Two", InstancePolicy: "parallel"}
	one, two1, two2 := start(single), start(parallel), start(parallel)
	err := ownSession(ctx, root, "same-app", single, io.Discard, func(context.Context) error {
		return errors.New("duplicate reached launcher")
	})
	if err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("single instance did not reject duplication: %v", err)
	}
	var out bytes.Buffer
	if err := listSessions(root, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || strings.Count(out.String(), "Two [two] #") != 2 || strings.Count(out.String(), "One [one]") != 1 {
		t.Fatalf("session labels not distinguishable: %s", &out)
	}
	for i, line := range lines {
		token, _, _ := strings.Cut(line, "\t")
		if err := stopSession(ctx, root, "", token, io.Discard); err != nil {
			t.Fatalf("stop instance %d: %v", i, err)
		}
	}
	for i, ended := range []<-chan error{one, two1, two2} {
		select {
		case err := <-ended:
			if err != nil {
				t.Errorf("session %d: %v", i, err)
			}
		case <-ctx.Done():
			t.Fatalf("a targeted session kept running: %v", ctx.Err())
		}
	}
}
