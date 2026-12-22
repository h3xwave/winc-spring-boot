//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Exercise the JavaExec contract of bootRun with real Gradle and no plugin downloads.
func TestGradleLaunch(t *testing.T) {
	if _, err := exec.LookPath("gradle"); err != nil {
		t.Fatal("integration requires Gradle on PATH")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "Gradle root")
	for _, key := range []string{"TEMP", "TMP", "TMPDIR"} {
		t.Setenv(key, root)
	}
	t.Setenv("GRADLE_USER_HOME", filepath.Join(base, "gradle home"))
	write := func(path, contents string) {
		t.Helper()
		file := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("settings.gradle", `rootProject.name = 'fixture'
include 'service', 'lib', 'binary'
project(':service').projectDir = file('apps/my app')`)
	// A persistent daemon can still write to its cache after --stop returns on Windows.
	write("gradle.properties", "org.gradle.daemon=false\norg.gradle.configuration-cache=true\n")
	write("build.gradle", `configure([rootProject, project(':service'), project(':lib')]) {
    if (System.getenv('WINC_APP_ONLY') != null) throw new GradleException('application environment reached the build')
    apply plugin: 'java'
    tasks.register('bootRun', JavaExec) {
        mainClass = 'wrong.Default'
        args 'project-argument'
        workingDir rootProject.file('project cwd')
        classpath = sourceSets.main.runtimeClasspath
        dependsOn 'prepareLaunch'
    }
    tasks.register('prepareLaunch') {
        doLast { println "PREPARE=" + project.path }
    }
}
project(':service') { dependencies { implementation project(':lib') } }
project(':binary') {
    tasks.register('bootRun', JavaExec) {
        classpath = files(rootProject.tasks.named('jar'))
        workingDir rootProject.file('project cwd')
    }
}`)
	write("run here/marker", "")
	write("project cwd/marker", "")
	write("binary/marker", "")
	write("lib/src/main/java/Lib.java", "class Lib {}")
	const source = `package demo;
public class App {
    public static void main(String[] args) throws Exception {
        System.out.println("APP_ENV=" + System.getenv("WINC_APP_ONLY"));
        System.out.println("APP=OLD|" + new java.io.File(System.getProperty("user.dir")).getName()
            + "|" + System.getenv("SPRING_PROFILES_ACTIVE") + "|" + System.getProperty("marker")
            + "|" + String.join("|", args));
        if (System.getProperty("probe.port") != null) {
            if (!"two words".equals(System.getProperty("label"))) throw new AssertionError("dialog JVM options lost");
            try (var socket = new java.net.Socket("127.0.0.1", Integer.getInteger("probe.port"))) {
                socket.setSoTimeout(30000);
                socket.getInputStream().read();
            }
        }
    }
}`
	const child = "apps/my app/src/main/java/demo/App.java"
	write(child, source)
	write("src/main/java/demo/App.java", strings.Replace(source, "OLD", "ROOT", 1))
	a := app{ID: "fixture", Module: "apps/my app", MainClass: "demo.App", WorkingDirectory: "run here",
		Profiles: []string{"local", "test"}, JVMArgs: []string{"-Dmarker=one value"},
		Args: []string{"first", "two words", `${literal} & %PATH%`, ""}}
	launch := func(mode string, wantErr bool, markers ...string) string {
		t.Helper()
		var out bytes.Buffer
		err := gradleLaunch(context.Background(), root, a, mode, &out, &out)
		if (err != nil) != wantErr {
			t.Fatalf("%s: %v\n%s", mode, err, out.String())
		}
		for _, marker := range markers {
			if !strings.Contains(out.String(), marker) {
				t.Fatalf("%s missing %q\n%s", mode, marker, out.String())
			}
		}
		return out.String()
	}
	const expected = "APP=OLD|run here|local,test|one value|first|two words|${literal} & %PATH%|"
	launch("reuse", true, "No compiled demo.App")
	if runtime.GOOS == "windows" {
		write("gradlew.bat", "@echo WRAPPER_USED\r\n@gradle %*\r\n")
	} else {
		write("gradlew", "#!/bin/sh\necho WRAPPER_USED\nexec gradle \"$@\"\n")
		if err := os.Chmod(filepath.Join(root, "gradlew"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Drive the same CLI path as a toolbar invocation in a library that has
	// no build file. The configured default, not the root application, wins.
	config, err := json.Marshal(project{Version: 1, DefaultApp: a.ID, Apps: []app{a, {ID: "root", Module: ".", MainClass: "demo.App"}}})
	if err != nil {
		t.Fatal(err)
	}
	write("gradle.env", "WINC_APP_ONLY='gradle file value'\n")
	var runtimeConfig project
	if err := json.Unmarshal(config, &runtimeConfig); err != nil {
		t.Fatal(err)
	}
	runtimeConfig.Apps[0].EnvFile = "gradle.env"
	if home := os.Getenv("JAVA_HOME"); home != "" {
		runtimeConfig.Apps[0].JavaHome = home
	}
	config, err = json.Marshal(runtimeConfig)
	if err != nil {
		t.Fatal(err)
	}
	write(configFile, string(config))
	var log bytes.Buffer
	if err := runCLI(context.Background(), []string{"run", "--root", root, "--file", "lib/src/main/java/Lib.java"}, &log, &log); err != nil {
		t.Fatalf("run from library: %v\n%s", err, log.String())
	}
	for _, want := range []string{"WRAPPER_USED", "APP_ENV=gradle file value", "PREPARE=:service", expected} {
		if !strings.Contains(log.String(), want) {
			t.Fatalf("library selection missing %q:\n%s", want, log.String())
		}
	}
	write(child, "invalid Java")
	if err := gradleLaunch(context.Background(), root, a, "reuse", os.Stdout, os.Stderr); err == nil || !strings.Contains(err.Error(), "main source") {
		t.Fatalf("stale source accepted: %v", err)
	}
	write(child, source+"\ninvalid Java")
	write("lib/src/main/java/Lib.java", "invalid Java")
	if out := launch("reuse", false, expected); strings.Contains(out, "PREPARE=") {
		t.Fatalf("reuse executed another task:\n%s", out)
	}
	write("lib/src/main/java/Lib.java", "class Lib {}")
	write(child, strings.Replace(source, "OLD", "NEW", 1))
	if out := launch("compile-reload", false, ":service:classes"); strings.Contains(out, "APP=") {
		t.Fatalf("compile-reload launched an application:\n%s", out)
	}
	launch("reuse", false, "APP=NEW|")
	a.Module, a.WorkingDirectory = ".", ""
	a.JVMArgs = append(a.JVMArgs, "-agentlib:jdwp=transport=dt_socket,server=y,suspend=n,address=127.0.0.1:0")
	out := launch("debug", false, "Listening for transport dt_socket", "APP=ROOT|project cwd|")
	if strings.Count(out, "APP=") != 1 {
		t.Fatalf("root task selected more than one app:\n%s", out)
	}
	// Null preserves the project task arguments; explicit [] clears them.
	a.Args = nil
	launch("reuse", false, "project-argument")
	a.Args = []string{}
	if output := launch("reuse", false, "APP=ROOT|"); strings.Contains(output, "project-argument") {
		t.Fatal("explicit empty args inherited the project defaults")
	}
	// No Java plugin, local sources or sourceSets in :binary. Only its task
	// classpath knows how to build and load the application JAR.
	a.Module, a.JVMArgs = "binary", nil
	launch("run", false, ":binary:bootRun", "APP=ROOT|project cwd|")
	launch("reuse", false, ":binary:bootRun", "APP=ROOT|project cwd|")

	// The application, not the wrapper, holds this socket. Its closure proves
	// that stopping the Gradle client also stopped the actual running JVM.
	sessionCache(t)
	probe, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer probe.Close()
	a.JVMArgs = []string{fmt.Sprintf("-Dprobe.port=%d", probe.Addr().(*net.TCPAddr).Port)}
	config, err = json.Marshal(project{Version: 1, Apps: []app{a}})
	if err != nil {
		t.Fatal(err)
	}
	write(configFile, string(config))
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runCLI(ctx, []string{"run", "--managed", "--root", root, "--app", a.ID, `--jvm-args=-Dlabel='two words'`}, os.Stdout, os.Stderr)
		probe.Close()
	}()
	conn, err := probe.Accept()
	if err != nil {
		t.Fatalf("managed JVM failed to start: %v (%v)", err, <-done)
	}
	defer conn.Close()
	if err := runCLI(ctx, []string{"stop", "--root", root}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Read(make([]byte, 1)); err == nil || os.IsTimeout(err) {
		t.Fatalf("managed JavaExec process survived stop: %v", err)
	}
}
