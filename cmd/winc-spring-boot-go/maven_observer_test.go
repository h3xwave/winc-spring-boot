package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMavenModelObserverCompatibility(t *testing.T) {
	workspace, install := t.TempDir(), t.TempDir()
	lib := filepath.Join(install, "lib")
	put := func(name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	core := filepath.Join(lib, "maven-core-3.9.12.jar")
	put(core)
	for _, key := range []string{"JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS"} {
		t.Setenv(key, "")
	}
	m := maven{tools: tools{mavenHome: install}, root: workspace}
	if !m.supportsModelObserver() {
		t.Fatal("compatible installed Maven should allow model observation")
	}
	incompatible := []maven{m, m, m, m}
	incompatible[0].wrapper = "mvnw"
	incompatible[1].mvnd = "mvnd"
	incompatible[2].settings = &mavenSettings{HelpPluginVersion: "3.4.2"}
	incompatible[3].jvm = []string{"-Dmaven.ext.class.path=keep.jar"}
	for i, variant := range incompatible {
		if variant.supportsModelObserver() {
			t.Errorf("case %d should keep separate Maven commands", i)
		}
	}
	installedExtension := filepath.Join(lib, "ext", "keep.jar")
	put(installedExtension)
	if m.supportsModelObserver() {
		t.Error("a Maven installation's existing core extension must not be augmented")
	}
	if err := os.Remove(installedExtension); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(workspace, ".mvn", "maven.config")
	put(config)
	if err := os.WriteFile(config, []byte("-Dmaven.ext.class.path=keep.jar\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if m.supportsModelObserver() {
		t.Error("maven.config's existing extension path must not be augmented")
	}
}
