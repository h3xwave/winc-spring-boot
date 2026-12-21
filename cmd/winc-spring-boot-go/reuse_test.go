package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func putReuseFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func reuseFixture(t *testing.T) (maven, app, string) {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CACHE_HOME", "LOCALAPPDATA"} {
		t.Setenv(key, home)
	}
	t.Setenv("MAVEN_OPTS", "-Dtoken=maven-secret")
	root := workspace(t, twoApps)
	m := maven{root: root, tools: tools{java: filepath.Join(home, "java"), mavenHome: home, classworlds: filepath.Join(home, "boot.jar")}}
	a := app{ID: "child", Module: "module one", MainClass: "demo.Child", JVMArgs: []string{"-Dtoken=jvm-secret"}, Args: []string{"app-secret"}}
	classes := filepath.Join(root, a.Module, "target", "custom classes")
	jar := filepath.Join(home, "dependency.jar")
	empty := filepath.Join(root, "lib", "target", "classes")
	for _, path := range []string{m.java, m.classworlds, filepath.Join(home, "bin", "m2.conf"), jar, filepath.Join(classes, "demo", "Child.class")} {
		putReuseFile(t, path, "data")
	}
	return m, a, strings.Join([]string{classes, jar, empty}, string(os.PathListSeparator))
}

func TestReuseCache(t *testing.T) {
	m, a, cp := reuseFixture(t)
	c, err := m.reuseCache(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.load(a); err == nil {
		t.Fatal("accepted a missing cache")
	}
	for i := 0; i < 2; i++ {
		if err := c.save(m, a, cp); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(c.file)
	if err != nil || strings.Contains(string(data), "secret") || within(m.root, c.file) {
		t.Fatal("expected a private user cache without argument values", err)
	}
	a.JVMArgs, a.Args, a.Profiles = []string{"-Xmx256m"}, []string{"new args"}, []string{"dev"}
	putReuseFile(t, filepath.Join(m.root, configFile), "changed runtime configuration")
	fresh, err := m.reuseCache(a)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fresh.load(a); err != nil || got != cp {
		t.Fatalf("reuse with new runtime args and empty reactor dependency: %q, %v", got, err)
	}
	putReuseFile(t, c.file, string(data)+string(os.PathListSeparator)+m.java)
	if _, err := fresh.load(a); err == nil {
		t.Fatal("accepted a modified classpath")
	}
}

func TestReuseRequiresMatchingBuild(t *testing.T) {
	for _, change := range []string{"project", "id", "module", "main", "profile", "MAVEN_OPTS", "MAVEN_ARGS", "JDK", "settings", "jar", "removed jar", "removed class", "new output", "pom.xml", "lib/pom.xml", "module one/pom.xml", "lib/src/main/java/Api.java", ".mvn/maven.config", ".mvn/jvm.config", ".mvn/wrapper/maven-wrapper.properties"} {
		t.Run(change, func(t *testing.T) {
			m, a, cp := reuseFixture(t)
			c, err := m.reuseCache(a)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.save(m, a, cp); err != nil {
				t.Fatal(err)
			}
			paths := filepath.SplitList(cp)
			switch change {
			case "project":
				m.root = workspace(t, twoApps)
			case "id":
				a.ID = "other"
			case "module":
				a.Module = "lib"
			case "main":
				a.MainClass = "demo.Other"
			case "profile":
				a.MavenProfiles = []string{"prod"}
			case "MAVEN_OPTS", "MAVEN_ARGS":
				t.Setenv(change, "-Dchanged=true")
			case "JDK":
				putReuseFile(t, m.java, "edit")
			case "settings":
				putReuseFile(t, filepath.Join(m.mavenHome, ".m2", "settings.xml"), "settings")
			case "jar":
				putReuseFile(t, paths[1], "edit")
			case "removed jar", "removed class":
				path := paths[1]
				if change == "removed class" {
					path = filepath.Join(paths[0], "demo", "Child.class")
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "new output":
				putReuseFile(t, filepath.Join(paths[2], "Api.class"), "new")
			default:
				putReuseFile(t, filepath.Join(m.root, change), "changed")
			}
			fresh, err := m.reuseCache(a)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := fresh.load(a); err == nil {
				t.Fatal("accepted a stale build")
			}
		})
	}
}

func TestReuseRejectsUntrustedOrUnstableBuild(t *testing.T) {
	m, a, cp := reuseFixture(t)
	c, err := m.reuseCache(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.save(m, a, cp+string(os.PathListSeparator)+filepath.Join(m.root, "missing.jar")); err == nil {
		t.Fatal("accepted missing JAR as an empty module")
	}
	putReuseFile(t, filepath.Join(m.root, "pom.xml"), "edited during build")
	if err := c.save(m, a, cp); err == nil {
		t.Fatal("saved a build despite changing inputs")
	}
	t.Setenv("XDG_CACHE_HOME", m.root)
	t.Setenv("LOCALAPPDATA", m.root)
	t.Setenv("HOME", m.root) // macOS uses $HOME/Library/Caches, not XDG_CACHE_HOME.
	if _, err := m.reuseCache(a); err == nil {
		t.Fatal("trusted a cache inside the workspace")
	}
}
