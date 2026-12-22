package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestCurrentTestUsesSelectedJavaSource(t *testing.T) {
	root := t.TempDir()
	entryFile(t, root, "pom.xml", "<project/>")
	entryFile(t, root, "lib module/pom.xml", "<project/>")
	entryFile(t, root, "lib module/src/test/java/one/TestCase.java", "/* package wrong; */\npackage actual.example;\n class TestCase {}")
	_, module, name, err := currentTest(root, "lib module/src/test/java/one/TestCase.java")
	if err != nil || module != "lib module" || name != "actual.example.TestCase" {
		t.Fatalf("%q / %q: %v", module, name, err)
	}
	for _, name := range []string{"src/main/java/Thing.java", "src/test/java/A#B.java", "src/test/java/T.kt"} {
		entryFile(t, root, name, "class Thing {}")
		if _, _, _, err := currentTest(root, name); err == nil {
			t.Errorf("%q unexpectedly accepted", name)
		}
	}
}

func TestMavenDaemonIsAnExplicitDriver(t *testing.T) {
	root := t.TempDir()
	java, runner, wrapper := "java", "mvnd", "mvnw"
	if runtime.GOOS == "windows" {
		java += ".exe"
		runner += ".exe"
		wrapper += ".cmd"
	}
	entryFile(t, root, "bin/"+java, "")
	entryFile(t, root, wrapper, "")
	t.Setenv("JAVA_HOME", root)
	t.Setenv("PATH", filepath.Join(root, "bin"))
	t.Setenv("WINC_MAVEN_RUNNER", "mvnd")
	if _, err := binaries(root); err == nil {
		t.Fatal("missing opted-in native daemon silently fell back")
	}
	path := filepath.Join(root, "bin", runner)
	if err := os.WriteFile(path, []byte("fixture"), 0755); err != nil {
		t.Fatal(err)
	}
	got, err := binaries(root)
	if err != nil || got.mvnd != path || got.wrapper != "" {
		t.Fatalf("daemon: %+v %v", got, err)
	}
	// Doctor must identify the executable that will actually handle the build.
	entryFile(t, root, "pom.xml", "<project/>")
	entryFile(t, root, configFile, `{"version":1,"apps":[{"id":"a","module":".","mainClass":"App"}]}`)
	javac := "javac"
	if runtime.GOOS == "windows" {
		javac += ".exe"
	}
	entryFile(t, root, "bin/"+javac, "")
	var log bytes.Buffer
	if err := doctor(root, "", &log); err != nil || !strings.Contains(log.String(), "Maven Daemon: "+path) {
		t.Fatalf("doctor did not identify mvnd: %v: %s", err, log.String())
	}
	t.Setenv("WINC_MAVEN_RUNNER", "")
	got, err = binaries(root)
	if err != nil || got.wrapper == "" || got.mvnd != "" {
		t.Fatalf("default must keep wrapper: %+v %v", got, err)
	}
}

func TestWincMavenPaths(t *testing.T) {
	var plugin struct {
		Patterns map[string][]struct {
			Regexp                      string
			File, Line, Column, Message int
		} `json:"problemPatterns"`
	}
	b, err := os.ReadFile("../../plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &plugin); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ line, file, row, col string }{
		{`[ERROR] C:\Work Space\模块\Probe.java:[27,14] cannot find symbol`, `C:\Work Space\模块\Probe.java`, "27", "14"},
		{`[WARNING] /src/space app/Probe.java:[8, 2] deprecated`, "/src/space app/Probe.java", "8", "2"},
		{`/src/demo/Probe.java:17: error: missing type`, "/src/demo/Probe.java", "17", ""},
	} {
		ok := false
		for _, p := range plugin.Patterns["mavenCompile"] {
			m := regexp.MustCompile(p.Regexp).FindStringSubmatch(tc.line)
			if m != nil && m[p.File] == tc.file && m[p.Line] == tc.row && (p.Column == 0 || m[p.Column] == tc.col) && strings.TrimSpace(m[p.Message]) != "" {
				ok = true
			}
		}
		if !ok {
			t.Errorf("not linked: %s", tc.line)
		}
	}
}

func TestCurrentTestUsesP1ProjectBuildSettings(t *testing.T) {
	root := t.TempDir()
	entryFile(t, root, "pom.xml", "<project/>")
	entryFile(t, root, configFile, `{"version":1,"defaultApp":"service","javaHome":"project-jdk","maven":{"offline":true},"apps":[
	{"id":"service","module":"svc","mainClass":"Service","javaHome":"app-jdk","mavenProfiles":["local"],"envFile":"not-read-for-tests.env","debugPort":5723},
	{"id":"alt","module":"svc","mainClass":"Alt"}]}`)
	for _, tc := range []struct{ module, jdk, profiles string }{{"svc", "app-jdk", "local"}, {"lib", "project-jdk", ""}} {
		got, err := testBuildSettings(root, tc.module)
		if err != nil || got.JavaHome != filepath.Join(root, tc.jdk) || got.maven == nil || !got.maven.Offline || strings.Join(got.MavenProfiles, ",") != tc.profiles {
			t.Fatalf("settings for %s: %+v %v", tc.module, got, err)
		}
	}
}
