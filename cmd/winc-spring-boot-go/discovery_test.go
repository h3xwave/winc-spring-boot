package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

const bootJava = `package demo;
@SpringBootApplication public class App {
    public static void main(String[] args) { SpringApplication.run(App.class, args); }
}`

func TestDiscoverReactor(t *testing.T) {
	root := t.TempDir()
	entryFile(t, root, "pom.xml", `<project xmlns="http://maven.apache.org/POM/4.0.0">
<packaging>pom</packaging><modules><module>group/pom.xml</module><module>group</module></modules></project>`)
	entryFile(t, root, "group/pom.xml", `<project><modules><module>app one</module></modules></project>`)
	entryFile(t, root, "group/app one/pom.xml", `<project/>`)
	entryFile(t, root, "group/app one/src/main/java/demo/App.java", bootJava)
	const active = "group/app one/src/main/kotlin/Server.kt"
	entryFile(t, root, active, `package demo
@SpringBootApplication class Server
fun main(args: Array<String>) { runApplication<Server>(*args) }`)
	entryFile(t, root, "group/src/main/java/App.java", `/* @SpringBootApplication */
class App { public static void main(String[] args) { System.out.println("SpringApplication.run("); } }`)
	entryFile(t, root, "group/src/test/java/Test.java", bootJava)
	entryFile(t, root, "other/pom.xml", `<project/>`)
	entryFile(t, root, "other/src/main/java/demo/App.java", bootJava)
	var out bytes.Buffer
	if err := runCLI(context.Background(), []string{"discover", "--root", root}, &out, &out); err != nil {
		t.Fatal(err)
	}
	const want = "group/app one:demo.App\tgroup/app one:demo.App\ngroup/app one:demo.ServerKt\tgroup/app one:demo.ServerKt\n"
	if out.String() != want {
		t.Fatalf("discover = %q, want %q", out.String(), want)
	}
	p, err := readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.selectApp("", ""); err == nil {
		t.Fatal("silently chose between two discovered mains")
	}
	a, err := p.selectApp("", active)
	if err != nil || a.MainClass != "demo.ServerKt" {
		t.Fatalf("active Kotlin source selected %v, %v", a, err)
	}
	if err := validateMainSource(filepath.Join(root, a.Module), a); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverDeclaredMain(t *testing.T) {
	root := t.TempDir()
	entryFile(t, root, "src/main/java/demo/App.java", bootJava)
	for _, pom := range []string{
		`<project><properties><start-class> demo.Server </start-class></properties></project>`,
		`<project><properties><start-class>other.Ignored</start-class><entry>demo.Server</entry></properties>
<build><plugins><plugin><artifactId>spring-boot-maven-plugin</artifactId>
<configuration><mainClass>${entry}</mainClass></configuration></plugin></plugins></build></project>`,
	} {
		entryFile(t, root, "pom.xml", pom)
		p, err := readProject(root)
		if err != nil || len(p.Apps) != 1 || p.Apps[0].ID != ".:demo.Server" {
			t.Fatalf("declared main: %v, %v", p, err)
		}
		if err := validateMainSource(root, p.Apps[0]); err == nil {
			t.Fatal("stale POM declaration bypassed launch validation")
		}
	}
}

func TestConfigAlwaysWins(t *testing.T) {
	root := workspace(t, twoApps)
	entryFile(t, root, "src/main/java/demo/App.java", bootJava)
	p, err := readProject(root)
	if err != nil || len(p.Apps) != 2 || p.Apps[0].ID != "root" {
		t.Fatalf("configured apps replaced by discovery: %v, %v", p, err)
	}
	for _, broken := range []string{"", "{", "{}", twoApps + "{}", strings.Replace(twoApps, "mainClass", "typo", 1)} {
		entryFile(t, root, configFile, broken)
		if _, err := readProject(root); err == nil {
			t.Errorf("invalid config fell back to discovery: %q", broken)
		}
	}
}

func TestDiscoveryRejectsInvalidReactor(t *testing.T) {
	root := t.TempDir()
	for _, pom := range []string{`<project/>`, `<project>`, `<project><modules><module>..</module></modules></project>`} {
		entryFile(t, root, "pom.xml", pom)
		if _, err := readProject(root); err == nil {
			t.Errorf("expected empty or invalid reactor to fail: %s", pom)
		}
	}
}

func TestDiscoverJavaRequiresMainAndSpringInSameOwner(t *testing.T) {
	root := t.TempDir()
	entryFile(t, root, "pom.xml", "<project/>")
	entryFile(t, root, "src/main/java/demo/Combine.java", `package demo;
@SpringBootApplication(scanBasePackages={"demo"})
class App {
    public static <T> void main(final java.lang.String... args) {}
}
@SpringBootApplication
class Overload { public static void main(int ignored) {} }
class Utility { public static void main(String args[]) {} }
class StartsBoot { public static void main(String args[]) { SpringApplication.run(StartsBoot.class, args); } }
@SpringBootApplication class NotPublic { private static void main(String[] args) {} }`)
	p, err := readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Apps) != 2 || p.Apps[0].MainClass != "demo.App" || p.Apps[1].MainClass != "demo.StartsBoot" {
		t.Fatalf("unexpected candidates: %+v", p.Apps)
	}
	for _, a := range p.Apps {
		if err := validateMainSource(root, a); err != nil {
			t.Fatal(err)
		}
	}
}
