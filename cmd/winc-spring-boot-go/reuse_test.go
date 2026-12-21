package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	c, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.load(a); err == nil {
		t.Fatal("accepted a missing cache")
	}
	if err := c.beforeCompile(a); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := c.save(m.tools, a, cp); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(c.file)
	if err != nil || strings.Contains(string(data), "secret") || within(m.root, c.file) {
		t.Fatal("expected a private user cache without argument values", err)
	}
	a.JVMArgs, a.Args, a.Profiles = []string{"-Xmx256m"}, []string{"new args"}, []string{"dev"}
	putReuseFile(t, filepath.Join(m.root, configFile), "changed runtime configuration")
	fresh, err := openReuseCache(m.root, m.tools, a)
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
			c, err := openReuseCache(m.root, m.tools, a)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.beforeCompile(a); err != nil {
				t.Fatal(err)
			}
			if err := c.save(m.tools, a, cp); err != nil {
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
				putReuseFile(t, m.java, "updated executable")
			case "settings":
				putReuseFile(t, filepath.Join(m.mavenHome, ".m2", "settings.xml"), "settings")
			case "jar":
				putReuseFile(t, paths[1], "edit")
				later := time.Now().Add(time.Minute)
				if err := os.Chtimes(paths[1], later, later); err != nil {
					t.Fatal(err)
				}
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
			fresh, err := openReuseCache(m.root, m.tools, a)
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
	c, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.beforeCompile(a); err != nil {
		t.Fatal(err)
	}
	if err := c.save(m.tools, a, cp+string(os.PathListSeparator)+filepath.Join(m.root, "missing.jar")); err == nil {
		t.Fatal("accepted missing JAR as an empty module")
	}
	putReuseFile(t, filepath.Join(m.root, "pom.xml"), "edited during build")
	if err := c.save(m.tools, a, cp); err == nil {
		t.Fatal("saved a build despite changing inputs")
	}
	t.Setenv("XDG_CACHE_HOME", m.root)
	t.Setenv("LOCALAPPDATA", m.root)
	t.Setenv("HOME", m.root) // macOS uses HOME/Library/Caches rather than XDG_CACHE_HOME.
	if _, err := openReuseCache(m.root, m.tools, a); err == nil {
		t.Fatal("trusted a cache inside the workspace")
	}
}

func TestReuseInputScope(t *testing.T) {
	m, a, cp := reuseFixture(t)
	c, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(c.root, a.Module, "custom resources")
	if err := c.beforeCompile(a, dir); err != nil {
		t.Fatal(err)
	}
	if err := c.save(m.tools, a, cp); err != nil {
		t.Fatal(err)
	}
	putReuseFile(t, filepath.Join(c.root, "unrelated/src/main/java/Large.java"), "outside this classpath")
	fresh, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fresh.load(a); err != nil {
		t.Fatalf("unrelated input invalidated cache: %v", err)
	}
	putReuseFile(t, filepath.Join(dir, "new.txt"), "new resource")
	if _, err := fresh.load(a); err == nil {
		t.Fatal("accepted new resource in previously absent directory")
	}
	for _, bad := range []string{c.root, t.TempDir(), "relative"} {
		if err := c.beforeCompile(a, bad); err == nil {
			t.Fatalf("cached unbounded input %q", bad)
		}
	}
	putReuseFile(t, filepath.Join(c.root, "lib/pom.xml"), `<project><build><resources><resource><directory>extra</directory></resource></resources></build></project>`)
	if _, err := c.siblingInputs(filepath.Join(c.root, "lib")); err == nil {
		t.Fatal("unverified sibling resource layout was accepted")
	}
	putReuseFile(t, filepath.Join(c.root, "lib/pom.xml"), `<project><parent/></project>`)
	putReuseFile(t, filepath.Join(c.root, "pom.xml"), `<project><build><sourceDirectory>custom</sourceDirectory></build></project>`)
	if _, err := c.siblingInputs(filepath.Join(c.root, "lib")); err == nil {
		t.Fatal("unverified inherited source layout was accepted")
	}
}

func TestReuseRejectsDeletionDuringCompile(t *testing.T) {
	for _, rel := range []string{"module one/src/main/resources", "module one/custom resources", "lib/src/main/resources"} {
		t.Run(rel, func(t *testing.T) {
			m, a, cp := reuseFixture(t)
			file := filepath.Join(m.root, rel, "message.txt")
			putReuseFile(t, file, "OLD")
			c, err := openReuseCache(m.root, m.tools, a)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.beforeCompile(a, filepath.Join(c.root, a.Module, "custom resources")); err != nil {
				t.Fatal(err)
			}
			// Simulate Maven copying the resource just before the editor deletes it.
			putReuseFile(t, filepath.Join(filepath.SplitList(cp)[0], "message.txt"), "OLD")
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			if err := c.save(m.tools, a, cp); err == nil {
				t.Fatal("published stale output after deletion")
			}
			if _, err := c.load(a); err == nil {
				t.Fatal("reused stale output after deletion")
			}
		})
	}
}

func TestReuseProfileActivationInputs(t *testing.T) {
	m, a, cp := reuseFixture(t)
	name := "WINC_GO_TEST_ACTIVATION"
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
	pom := filepath.Join(m.root, a.Module, "pom.xml")
	putReuseFile(t, pom, "<project><profiles><profile><activation><property><name>!env."+name+"</name></property><file><missing>activate.flag</missing></file></activation></profile></profiles></project>")
	c, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.beforeCompile(a); err != nil {
		t.Fatal(err)
	}
	if err := c.save(m.tools, a, cp); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WINC_GO_TEST_UNREFERENCED", "unrelated change")
	unrelated, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unrelated.load(a); err != nil {
		t.Fatalf("unrelated env invalidates cache: %v", err)
	}
	t.Setenv(name, "")
	empty, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empty.load(a); err == nil {
		t.Fatal("did not distinguish empty setting from absent activation variable")
	}
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
	putReuseFile(t, filepath.Join(m.root, a.Module, "activate.flag"), "")
	present, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := present.load(a); err == nil {
		t.Fatal("accepted changed file activation state")
	}
	putReuseFile(t, pom, "<project><profiles><profile><activation><file><exists>"+"$"+"{custom}/activate.flag</exists></file></activation></profile></profiles></project>")
	dynamic, err := openReuseCache(m.root, m.tools, a)
	if err != nil || !dynamic.activationUnsupported {
		t.Fatal("unresolved file activation should disable reuse without blocking build", err)
	}
}

func TestRemovedCopiedResourceRequiresCurrentOutputClear(t *testing.T) {
	m, a, cp := reuseFixture(t)
	source := filepath.Join(m.root, "lib/src/main/resources/removed.txt")
	classes := filepath.SplitList(cp)[2]
	putReuseFile(t, source, "OLD")
	putReuseFile(t, filepath.Join(classes, "removed.txt"), "OLD")
	c, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if err = c.beforeCompile(a); err != nil {
		t.Fatal(err)
	}
	if err = c.recordResources(cp, nil, make(resourceReceipts)); err != nil {
		t.Fatal(err)
	}
	records, err := c.readResources()
	if err != nil || len(records) != 1 {
		t.Fatalf("expected sibling resource receipt despite any short temp alias: %v %v", records, err)
	}
	if err = os.Remove(source); err != nil {
		t.Fatal(err)
	}
	a.MavenProfiles = []string{"other"}
	fresh, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if err = fresh.guardRemovedResources(cp, records, nil); err == nil || !strings.Contains(err.Error(), "Maven clean separately") {
		t.Fatalf("deletion provenance was lost with cache-key change: %v", err)
	}
	unrelated := strings.Join(filepath.SplitList(cp)[:2], string(os.PathListSeparator))
	if err := fresh.guardRemovedResources(unrelated, records, nil); err != nil {
		t.Fatalf("inactive old output must not block an independent profile: %v", err)
	}
	if _, err = os.Stat(filepath.Join(classes, "removed.txt")); err != nil {
		t.Fatal("preflight must not remove old Maven output", err)
	}
	if err = os.RemoveAll(classes); err != nil {
		t.Fatal(err)
	}
	if err = fresh.guardRemovedResources(cp, records, nil); err != nil {
		t.Fatalf("Maven output explicitly cleared: %v", err)
	}
}

func TestResourceReceiptsOnlyForCopiedAgreedContent(t *testing.T) {
	m, a, cp := reuseFixture(t)
	dir := filepath.Join(m.root, a.Module, "extra resources")
	output := filepath.SplitList(cp)[0]
	excluded := filepath.Join(dir, "README.md")
	copied := filepath.Join(dir, "actual.txt")
	putReuseFile(t, excluded, "documentation")
	putReuseFile(t, copied, "shipped")
	putReuseFile(t, filepath.Join(output, "nested", "actual.txt"), "shipped")
	c, err := openReuseCache(m.root, m.tools, a)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.recordResources(cp, []mavenResource{{Directory: dir, TargetPath: "nested"}}, make(resourceReceipts)); err != nil {
		t.Fatal(err)
	}
	records, err := c.readResources()
	if err != nil || len(records) != 1 {
		t.Fatalf("expected one output receipt: %v %v", records, err)
	}
	if err := os.Remove(excluded); err != nil {
		t.Fatal(err)
	}
	if err := c.guardRemovedResources(cp, records, nil); err != nil {
		t.Fatalf("must not block an excluded resource with no copied artifact: %v", err)
	}
	if err := os.Remove(copied); err != nil {
		t.Fatal(err)
	}
	if err := c.guardRemovedResources(cp, records, nil); !errors.Is(err, errRemovedResource) {
		t.Fatalf("missing nested copied resource must be detected: %v", err)
	}
	putReuseFile(t, filepath.Join(output, "nested", "actual.txt"), "replaced")
	if err := c.guardRemovedResources(cp, records, nil); err != nil {
		t.Fatalf("a different artifact must not block the current build: %v", err)
	}
}

func TestMavenResourceAntSelection(t *testing.T) {
	resource := mavenResource{
		Includes: []string{"**/*.txt", "literal/[name].yml", "whole/"},
		Excludes: []string{"README.txt", `**\internal\temp?.txt`, "nested/**/retired?.txt"},
	}
	for _, tt := range []struct {
		path string
		want bool
	}{
		{"story.txt", true},
		{"README.txt", false},
		{"readme.txt", true}, // Ant selection is case-sensitive on Windows too.
		{"story.TXT", false},
		{"literal/[name].yml", true},
		{"literal/n.yml", false},
		{"whole/deeper/anything.bin", true},
		{"other/any.bin", false},
		{"internal/temp1.txt", false},
		{"deeper/internal/temp2.txt", false},
		{"deeper/internal/temp22.txt", true},
		{"nested/retired1.txt", false},
		{"nested/a/b/retired2.txt", false},
		{"somewhere/retired1.txt", true},
	} {
		t.Run(tt.path, func(t *testing.T) {
			if got := resource.includesResource(filepath.FromSlash(tt.path)); got != tt.want {
				t.Fatalf("selected %q = %v; want %v", tt.path, got, tt.want)
			}
		})
	}
}
