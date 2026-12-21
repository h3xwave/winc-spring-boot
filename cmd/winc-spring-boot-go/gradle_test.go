package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGradleRootAndWrapper(t *testing.T) {
	root := t.TempDir()
	wrapper := filepath.Join(root, "gradlew")
	if runtime.GOOS == "windows" {
		wrapper += ".bat"
	}
	if err := os.WriteFile(wrapper, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if bin, err := gradleExecutable(root); err != nil || bin != wrapper {
		t.Fatalf("expected wrapper %s, got %s, %v", wrapper, bin, err)
	}
	if isGradleRoot(root) {
		t.Fatal("wrapper alone cannot identify a Gradle build")
	}
	if err := os.Remove(wrapper); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(wrapper, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := gradleExecutable(root); err == nil {
		t.Fatal("directory accepted as a wrapper")
	}
	if err := os.Remove(wrapper); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"), wrapper); err == nil {
		if _, err := gradleExecutable(root); err == nil {
			t.Fatal("dangling wrapper accepted or fell back to PATH")
		}
	}
	for _, name := range []string{"settings.gradle", "build.gradle", "settings.gradle.kts", "build.gradle.kts"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if !isGradleRoot(dir) {
			t.Errorf("did not recognize %s", name)
		}
	}
}

func TestGradleLibraryDoesNotSelectAncestor(t *testing.T) {
	root := t.TempDir()
	entryFile(t, root, "settings.gradle", `include 'service', 'lib'; project(':service').projectDir = file('module one')`)
	entryFile(t, root, "build.gradle", `allprojects { apply plugin: 'java' }`)
	entryFile(t, root, configFile, twoApps)
	p, err := readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ file, want string }{
		{"lib/src/main/java/demo/Library.java", "child"},
		{"lib/config.yml", "child"},
		{"module one/src/main/java/demo/Child.java", "child"},
		{"src/main/java/demo/Root.java", "root"},
		{"build.gradle", "root"},
	} {
		got, err := p.selectApp("", tc.file)
		if err != nil || got.ID != tc.want {
			t.Errorf("%s: got %q, %v; want %q", tc.file, got.ID, err, tc.want)
		}
	}
	p.DefaultApp = ""
	for _, apps := range [][]app{p.Apps, p.Apps[:1]} {
		p.Apps = apps
		if _, err := p.selectApp("", "lib/src/main/java/Library.java"); err == nil {
			t.Error("selected root app for unowned library source")
		}
	}
	p.Apps[0].MainSource = filepath.FromSlash("engine/demo/Root.java")
	if a, err := p.selectApp("", "engine/demo/Root.java"); err != nil || a.ID != "root" {
		t.Fatalf("explicit source: %v %v", a, err)
	}
}

func TestGradleWindowsCommandPaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows batch launcher")
	}
	for _, tc := range []struct{ project, temp string }{
		{"unsafe%PATH%", "temp"}, {"normal", "unsafe&temp"}, {"normal", "unsafe%temp"},
	} {
		base := t.TempDir()
		root, temp := filepath.Join(base, tc.project), filepath.Join(base, tc.temp)
		entryFile(t, root, "gradlew.bat", "@echo invoked > marker\r\n")
		if err := os.MkdirAll(temp, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("TMP", temp)
		t.Setenv("TEMP", temp)
		err := gradleLaunch(context.Background(), root, app{Module: "."}, "compile-reload", io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "unsupported Gradle") {
			t.Errorf("%v: %v", tc, err)
		}
		if _, err := os.Stat(filepath.Join(root, "marker")); !os.IsNotExist(err) {
			t.Fatal("unsafe invocation reached wrapper")
		}
	}
}

func TestGradleDiscoveryAndSelection(t *testing.T) {
	root := t.TempDir()
	entryFile(t, root, "settings.gradle.kts", `include(":api")`)
	entryFile(t, root, "build.gradle.kts", "")
	entryFile(t, root, "build/src/main/java/demo/App.java", bootJava)
	entryFile(t, root, "src/main/java/demo/App.java", bootJava)
	entryFile(t, root, "api/src/main/java/demo/App.java", bootJava)
	p, err := readProject(root)
	if err != nil || !p.Gradle || len(p.Apps) != 2 {
		t.Fatalf("unexpected discovery: %v %v", p, err)
	}
	got, err := p.selectApp("", "api/src/main/java/demo/App.java")
	if err != nil || got.Module != "api" {
		t.Fatalf("module selection: %v %v", got, err)
	}
	entryFile(t, root, "pom.xml", "<project/>")
	if p, err := readProject(root); err != nil || p.Gradle {
		t.Fatalf("Maven should win when both builds are present: %v %v", p, err)
	}
}
