//go:build integration

package tests

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Execute the Winc menu's argv against a real two-module Maven reactor; an
// unrelated failing test makes accidentally executing the whole suite visible.
func TestMavenDeveloperFeedback(t *testing.T) {
	repo, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	binary := os.Getenv("WINC_TEST_BINARY")
	if binary == "" {
		binary = filepath.Join(t.TempDir(), "bin", "winc-spring-boot-go")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		run(t, repo, "go", "build", "-o", binary, "./cmd/winc-spring-boot-go")
	} else if !filepath.IsAbs(binary) {
		binary = filepath.Join(repo, binary)
	}
	var manifest struct {
		Patterns map[string][]struct {
			Regexp             string
			File, Line, Column int
		} `json:"problemPatterns"`
		Contributes struct {
			Commands []struct {
				ID, ProblemPattern string
				Args               []string
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(repo, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if local := os.Getenv("WINC_FEEDBACK_LOCAL_REPO"); local != "" {
		write(t, root, ".mvn/maven.config", "-o\n-Dmaven.repo.local="+local+"\n")
	}
	const header = `<project><modelVersion>4.0.0</modelVersion>`
	const parent = `<groupId>org.example.winc</groupId><artifactId>feedback</artifactId><version>0.0.1</version>`
	write(t, root, "pom.xml", header+parent+`<packaging>pom</packaging><modules><module>lib</module><module>app with space</module></modules>
	<properties><maven.compiler.source>17</maven.compiler.source><maven.compiler.target>17</maven.compiler.target></properties>
	<build><pluginManagement><plugins><plugin><artifactId>maven-surefire-plugin</artifactId><version>3.2.5</version></plugin></plugins></pluginManagement></build></project>`)
	write(t, root, "lib/pom.xml", header+"<parent>"+parent+"</parent><artifactId>lib</artifactId></project>")
	write(t, root, "lib/src/main/java/lib/Peer.java", "package lib; public class Peer { public static int n() {return 42;} }")
	write(t, root, "app with space/pom.xml", header+"<parent>"+parent+"</parent>"+`<artifactId>app</artifactId><dependencies>
	<dependency><groupId>org.example.winc</groupId><artifactId>lib</artifactId><version>0.0.1</version></dependency>
	<dependency><groupId>junit</groupId><artifactId>junit</artifactId><version>4.13.2</version><scope>test</scope></dependency></dependencies></project>`)
	const dir = "app with space/src/test/java/demo/"
	const selected = "SingleTest"
	write(t, root, dir+selected+".java", `package demo; public class SingleTest {
	@org.junit.Test public void freshPeer() { org.junit.Assert.assertEquals(42,lib.Peer.n()); }
}`)
	write(t, root, dir+"NotSelectedTest.java", `package demo; public class NotSelectedTest { @org.junit.Test public void mustNotRun(){org.junit.Assert.fail();} }`)
	file := filepath.Join(root, filepath.FromSlash(dir+selected+".java"))
	expand := strings.NewReplacer("${project:root}", root, "${file:path}", file)
	var args []string
	var patterns []string
	for _, c := range manifest.Contributes.Commands {
		if c.ID == "test-class" {
			for _, a := range c.Args {
				args = append(args, expand.Replace(a))
			}
			for _, p := range manifest.Patterns[c.ProblemPattern] {
				patterns = append(patterns, p.Regexp)
			}
		}
	}
	if len(args) == 0 || len(patterns) == 0 {
		t.Fatal("missing Winc test class command or matcher")
	}
	run(t, root, binary, args...)
	report := filepath.Join(root, "app with space", "target", "surefire-reports")
	b, err := os.ReadFile(filepath.Join(report, "TEST-demo.SingleTest.xml"))
	if err != nil || !strings.Contains(string(b), "freshPeer") {
		t.Fatalf("chosen test not run: %v", err)
	}
	if _, err = os.Stat(filepath.Join(report, "TEST-demo.NotSelectedTest.xml")); !os.IsNotExist(err) {
		t.Fatal("unrelated test ran")
	}

	// An unrelated nested Maven example with the same FQCN is *not* a
	// participant in -pl/-am; it must not block the selected class.
	write(t, root, "examples/inactive/pom.xml", header+parent+"</project>")
	write(t, root, "examples/inactive/src/test/java/demo/SingleTest.java", `package demo; public class SingleTest {}`)
	run(t, root, binary, args...)

	// A participant with matching source or a left-over compiled class must
	// never run in place of the selected test. Inspect the reactor, not tests.
	assertRejected := func() {
		t.Helper()
		dup := exec.Command(binary, args...)
		dup.Dir = root
		rejected, err := dup.CombinedOutput()
		if err == nil || !strings.Contains(string(rejected), "ambiguous Maven test demo.SingleTest") || strings.Contains(string(rejected), "--- surefire:") {
			t.Fatalf("did not refuse duplicate before Surefire: %v\n%s", err, rejected)
		}
	}
	duplicate := "lib/src/test/java/demo/SingleTest.java"
	write(t, root, duplicate, `package demo; public class SingleTest { static { throwIfLoaded(); } static void throwIfLoaded(){throw new AssertionError("wrong module");} }`)
	assertRejected()
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(duplicate))); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(root, "app with space", "target", "test-classes", "demo", "SingleTest.class"))
	if err != nil {
		t.Fatal(err)
	}
	stale := "lib/target/test-classes/demo/SingleTest.class"
	write(t, root, stale, string(data))
	assertRejected()
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(stale))); err != nil {
		t.Fatal(err)
	}

	// During the application's own main(), neither module may retain the
	// launcher classpath export. The per-run cleanup used to occur after exit.
	write(t, root, ".winc/spring-boot-go.json", `{"version":1,"apps":[{"id":"app","module":"app with space","mainClass":"demo.Probe"}]}`)
	write(t, root, "app with space/src/main/java/demo/Probe.java", `package demo; import java.nio.file.*;
	public class Probe { public static void main(String[] args)throws Exception {
	try(var paths=Files.walk(Path.of(".."))){ if(paths.anyMatch(p -> p.getFileName().toString().matches("[.]winc-spring-go-.*[.]classpath"))) throw new AssertionError("classpath export survived into application"); }
	System.out.println("PEER="+lib.Peer.n()); } }`)
	t.Setenv("WINC_MAVEN_TIMINGS", "1")
	result := run(t, root, binary, "run", "--root", root, "--app", "app")
	if !strings.Contains(result, "PEER=42") || !strings.Contains(result, "compile+classpath=") {
		t.Fatalf("no successful measured launch:\n%s", result)
	}
	for _, line := range strings.Split(result, "\n") {
		if strings.Contains(line, "[Spring Boot] Maven model=") {
			t.Log(line)
		}
	}

	// Real compiler output from the same entry point, not only regex samples.
	write(t, root, dir+selected+".java", "package demo; public class SingleTest { int x = doesNotExist; }")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = root
	data, err = cmd.CombinedOutput()
	if err == nil {
		t.Fatal("expected a compilation error")
	}
	result = string(data)
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		for _, line := range strings.Split(result, "\n") {
			if strings.Contains(line, "SingleTest.java") && re.MatchString(strings.TrimSuffix(line, "\r")) {
				return
			}
		}
	}
	t.Fatalf("Winc matcher did not recognize Maven's compiler diagnostic:\n%s", result)
}
