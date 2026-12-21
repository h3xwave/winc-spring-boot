package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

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
		{"", "lib/src/main/kotlin/two/entry.kt", "kotlin"},
		{"", "lib/src/main/java/two/entry.kt", "kotlin"},
		{"", "lib/src/main/java/two/Entry.kt", "kotlin"},
		{"", "lib/src/main/java/two/Server.kt", "java"},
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

func TestKotlinFacadeSelection(t *testing.T) {
	root := workspace(t, twoApps)
	p := project{Root: root, DefaultApp: "other", Apps: []app{
		{ID: "other", Module: "lib", MainClass: "two.EntryKt"},
		{ID: "named", Module: "lib", MainClass: "two.Application"},
	}}
	file := filepath.Join(root, "lib/src/main/java/two/entry.kt")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`// @file:JvmName("IgnoreMe")
/* Previous name:
/* example /* nested */ */
@file:JvmName("EntryKt")
*/
@file:JvmName("Application")
package two
fun main() {}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if a, err := p.selectApp("", file); err != nil || a.ID != "named" {
		t.Fatalf("explicit JVM name lost to default: got %v, %v", a, err)
	}
	if runtime.GOOS == "windows" {
		a, err := p.selectApp("", "lib/SRC/main/Java/TWO/Application.java")
		if err != nil || a.ID != "named" {
			t.Fatalf("Windows path case mismatch: %v %v", a, err)
		}
	}
	p.Apps[1].MainClass = "two.Different"
	if _, err := p.selectApp("", file); err == nil {
		t.Fatal("unconfigured named main silently started the module default")
	}
	if err := os.WriteFile(file, []byte(`@file:JvmName("Different")
package two
/* /* test */ fun main() {} */
val sample = """fun main() {}"""
class Example { fun main() {} }`), 0o600); err != nil {
		t.Fatal(err)
	}
	if a, err := p.selectApp("", file); err != nil || a.ID != "other" {
		t.Fatalf("string or member method mistaken for a file facade: %v %v", a, err)
	}
}
