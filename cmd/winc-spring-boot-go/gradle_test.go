package main

import (
	"os"
	"path/filepath"
	"runtime"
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
