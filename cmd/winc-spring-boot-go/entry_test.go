package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func entryFile(t *testing.T, root, path, content string) {
	t.Helper()
	name := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestActiveMainBeforeModuleDefault(t *testing.T) {
	root := workspace(t, twoApps)
	p := project{Root: root, DefaultApp: "default", Apps: []app{
		{ID: "default", Module: "lib", MainClass: "one.Server"},
		{ID: "java", Module: "lib", MainClass: "two.Server"},
		{ID: "kotlin", Module: "lib", MainClass: "two.EntryKt"},
	}}
	for _, c := range []struct{ id, file, want string }{
		{"", "lib/src/main/java/two/Server.java", "java"},
		{"", filepath.Join(root, "lib/src/main/kotlin/two/Entry.kt"), "kotlin"},
		{"java", "lib/src/main/kotlin/two/Entry.kt", "java"},
		{"", "lib/src/test/java/two/Server.java", "default"},
		{"", "lib/src/main/java/other/Server.java", "default"},
	} {
		got, err := p.selectApp(c.id, c.file)
		if err != nil || got.ID != c.want {
			t.Errorf("selectApp(%q, %q) = %q, %v; want %q", c.id, c.file, got.ID, err, c.want)
		}
	}
	p.Apps = append(p.Apps, app{ID: "second", Module: "lib", MainClass: "two.Server"})
	if _, err := p.selectApp("", "lib/src/main/java/two/Server.java"); err == nil {
		t.Error("duplicate profiles silently fell back to a different main class")
	}
}

func TestStaleMain(t *testing.T) {
	module := t.TempDir()
	a := app{MainClass: "demo.App"}
	classes := filepath.Join(module, "custom classes")
	if err := validateMainOutput(classes, a); err == nil {
		t.Fatal("missing class accepted")
	}
	entryFile(t, classes, "demo/App.class", "old")
	if err := validateMainOutput(classes, a); err != nil {
		t.Fatal(err)
	}
	if err := validateMainSource(module, a); err == nil {
		t.Fatal("deleted source accepted")
	}
	const path = "src/main/java/demo/App.java"
	const valid = `package demo; public class App { public static void main(String[] args) {} }`
	for _, code := range []string{
		strings.Replace(valid, "demo", "changed", 1),
		strings.Replace(valid, "App", "Renamed", 1),
		strings.Replace(valid, "main", "other", 1),
		"/*" + valid + "*/ package demo; class App {}",
		`package demo; class App { class Nested { public static void main(String[] args) {} } }`,
		`package demo; class App { String example = "static void main("; }`,
	} {
		entryFile(t, module, path, code)
		if err := validateMainSource(module, a); err == nil {
			t.Errorf("accepted stale main: %s", code)
		}
	}
	entryFile(t, module, path, valid)
	if err := validateMainSource(module, a); err != nil {
		t.Fatal(err)
	}
}

func TestGeneratedMainSource(t *testing.T) {
	config := strings.Replace(twoApps, `"demo.Root"`, `"demo.Root", "mainSource":"target/generated/start.kt"`, 1)
	root := workspace(t, config)
	p, err := readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := p.selectApp("root", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{
		`@file:JvmName("Root")
package demo
fun main() {}`,
		`package demo
class Root { companion object { @JvmStatic fun main(args: Array<String>) {} } }`,
		`package demo
object Root { @JvmStatic fun main(args: Array<String>) {} }`,
	} {
		entryFile(t, root, "target/generated/start.kt", code)
		if err := validateMainSource(root, a); err != nil {
			t.Errorf("%s: %v", code, err)
		}
	}
	for _, bad := range []string{"../App.java", "file.txt"} {
		if _, err := readProject(workspace(t, strings.Replace(config, "target/generated/start.kt", bad, 1))); err == nil {
			t.Errorf("accepted invalid mainSource %q", bad)
		}
	}
}
