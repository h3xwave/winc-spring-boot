package main

import (
	"os"
	"path/filepath"
	"runtime"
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
		`package demo; class App<T extends Parent> {}`,
		`package demo; class Other { class App extends Parent {} }`,
		`package demo; class Renamed extends Parent {}`,
		`package changed; class App extends Parent {}`,
		`package demo; class App { /* class App extends Parent {} */ }`,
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
	if err := validateMainSource(filepath.Join(root, "lib"), p.Apps[1]); err != nil {
		t.Fatal(err)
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
	if runtime.GOOS == "windows" {
		entryFile(t, root, "lib/src/main/java/two/entry.kt", "package two\nfun main() {}")
		p.DefaultApp = "named"
		if a, err := p.selectApp("", "lib/src/main/java/two/ENTRY.KT"); err != nil || a.ID != "other" {
			t.Fatalf("facade casing followed editor alias: %v %v", a, err)
		}
	}
}

func TestMainSourceVariants(t *testing.T) {
	for _, tc := range []struct{ path, class, source string }{
		{"src/main/java/two/entry.kt", "two.EntryKt", "package two\nfun main() {}"},
		{"src/main/kotlin/two/entry.kt", "two.EntryKt", "package two\nfun main() {}"},
		{"src/main/kotlin/two/entry.kt", "two.Named", `/* /* old */ @file:JvmName("Wrong") */
@file:JvmName("Named")
package two
fun main() {}`},
		{"src/main/java/two/App.kt", "two.App", "package two\nobject App { @JvmStatic fun main(args: Array<String>) {} }"},
		{"src/main/java/two/App.java", "two.App", `package two; class App { public static <T> void main(String[] args) {} }`},
		{"src/main/java/two/App.java", "two.App", `package two; class App { static public <T extends Comparable<T>>void main(String... args) {} }`},
		{"src/main/java/two/App.java", "two.App", `package two; class App extends Parent {}`},
		{"src/main/java/two/App.java", "two.App", `package two; class App<T extends Comparable<T>> extends Parent<T> {}`},
	} {
		root := t.TempDir()
		entryFile(t, root, tc.path, tc.source)
		if strings.Contains(tc.source, "extends Parent") && len(mainClasses(tc.path, tc.source)) != 0 {
			t.Fatalf("subclass without its own main should not be discovered: %s", tc.source)
		}
		for _, explicit := range []string{"", tc.path} {
			if err := validateMainSource(root, app{MainClass: tc.class, MainSource: explicit}); err != nil {
				t.Errorf("%s: %v", tc.source, err)
			}
		}
	}
}

func TestUnconfiguredActiveMainDoesNotFallback(t *testing.T) {
	root := workspace(t, twoApps)
	for _, tc := range []struct{ name, source string }{
		{"src/main/java/two/Other.java", "package two; class Other { public static void main(String[] args) {} }"},
		{"src/main/kotlin/two/other.kt", "package two\nfun main() {}"},
	} {
		active := "lib/" + tc.name
		entryFile(t, root, active, tc.source)
		entryFile(t, root, "lib/src/main/java/two/Helper.java", "package two; class Helper { public static void main(int args) {} }")
		const known = "lib/src/main/java/three/Server.java"
		entryFile(t, root, known, "package three; class Server { public static void main(String... args) {} }")
		for _, count := range []int{1, 2} {
			p := project{Root: root, DefaultApp: "chosen", Apps: []app{
				{ID: "chosen", Module: "lib", MainClass: "one.Server"},
				{ID: "second", Module: "lib", MainClass: "three.Server"},
			}[:count]}
			if a, err := p.selectApp("", active); err == nil || !strings.Contains(err.Error(), "is not configured") {
				t.Errorf("%s with %d profiles: got %v, %v", active, count, a, err)
			}
			if a, err := p.selectApp("", known); count == 2 && (err != nil || a.ID != "second") {
				t.Errorf("known active main lost to default: %v, %v", a, err)
			} else if count == 1 && err == nil {
				t.Errorf("unconfigured second main silently selected %v", a)
			}
			if a, err := p.selectApp("chosen", active); err != nil || a.ID != "chosen" {
				t.Errorf("explicit selection lost: %v, %v", a, err)
			}
			if a, err := p.selectApp("", "lib/src/main/java/two/Helper.java"); err != nil || a.ID != "chosen" {
				t.Errorf("non-entry fallback lost: %v, %v", a, err)
			}
		}
	}
}

func TestAnnotatedJavaMain(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, method string
		valid        bool
	}{
		{"parameter", "public static void main(@Deprecated String[] args)", true},
		{"generic varargs", "public static <T> void main(@Deprecated final java.lang.String @TypeUse ... args)", true},
		{"annotated dimension", "public static void main(String @TypeUse(values={@Nested(1), @Nested(2)}) [] args)", true},
		{"post-name dimension", "public static void main(java.lang.@TypeUse String args @TypeUse [])", true},
		{"wrong type", "public static void main(@Deprecated int ignored)", false},
		{"instance", "public void main(@Deprecated String[] args)", false},
		{"extra parameter", "public static void main(@Deprecated String[] args, Object extra)", false},
		{"multidimensional", "public static void main(String @TypeUse [] args @TypeUse [])", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const path = "src/main/java/demo/App.java"
			source := "package demo; @SpringBootApplication class App { " + tc.method + " {} }"
			entryFile(t, root, path, source)
			if err := validateMainSource(root, app{MainClass: "demo.App"}); (err == nil) != tc.valid {
				t.Errorf("configured main: got %v, valid=%v", err, tc.valid)
			}
			found, err := discoverModule(root, ".", "")
			if err != nil || (len(found) == 1 && found[0].MainClass == "demo.App") != tc.valid {
				t.Errorf("discover: got %v, %v, valid=%v", found, err, tc.valid)
			}
		})
	}
}
