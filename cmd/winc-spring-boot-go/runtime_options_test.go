package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestProjectRuntimeDefaultsAndSecretFreeDoctor(t *testing.T) {
	root := workspace(t, `{"version":1,"javaHome":"tools/global","apps":[{"id":"a","mainClass":"Demo","javaHome":"tools/local","envFile":"values.env","env":{"VALUE":"override"},"debugPort":5106},{"id":"b","mainClass":"Other"}]}`)
	javaName, compiler, wrapper := "java", "javac", "mvnw"
	if runtime.GOOS == "windows" {
		javaName, compiler, wrapper = "java.exe", "javac.exe", "mvnw.cmd"
	}
	entryFile(t, root, "tools/local/bin/"+javaName, "")
	entryFile(t, root, "tools/local/bin/"+compiler, "")
	entryFile(t, root, wrapper, "exit 99")
	entryFile(t, root, "values.env", "\ufeff# comment\r\nVALUE=ignored\r\nTOKEN='marker secret'\r\nEMPTY=\r\nLITERAL=$HOME\n")
	p, err := readProject(root)
	if err != nil {
		t.Fatal(err)
	}
	a := p.Apps[0]
	if !samePath(a.JavaHome, filepath.Join(root, "tools", "local")) || !samePath(p.Apps[1].JavaHome, filepath.Join(root, "tools", "global")) || a.DebugPort != 5106 {
		t.Fatalf("unexpected settings: %+v", p.Apps)
	}
	env, err := a.runtimeEnv(root)
	if err != nil || env["VALUE"] != "override" || env["TOKEN"] != "marker secret" || env["LITERAL"] != "$HOME" {
		t.Fatalf("incorrect env resolution: %v", err)
	}
	if v, ok := env["EMPTY"]; !ok || v != "" {
		t.Fatal("empty env not preserved")
	}
	var out bytes.Buffer
	if err := runCLI(context.Background(), []string{"doctor", "--root", root, "--app", "a"}, &out, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), a.JavaHome) || !strings.Contains(out.String(), wrapper) || strings.Contains(out.String(), "marker secret") {
		t.Fatal(out.String())
	}
	entryFile(t, root, "values.env", "marker secret without equals\n")
	if err := doctor(root, "a", io.Discard); err == nil || strings.Contains(err.Error(), "marker secret") {
		t.Fatalf("doctor invalid file: %v", err)
	}
}
func TestInitAndBOM(t *testing.T) {
	for _, build := range []string{"pom.xml", "settings.gradle"} {
		t.Run(build, func(t *testing.T) {
			root := t.TempDir()
			entryFile(t, root, build, "<project/>")
			entryFile(t, root, "src/main/java/demo/App.java", bootJava)
			if err := runCLI(context.Background(), []string{"init", "--root", root}, io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(root, configFile)
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			// A second init must preserve even a malformed pre-existing config.
			entryFile(t, root, configFile, "manual edit")
			if err = initConfig(root, io.Discard); err == nil {
				t.Fatal("overwrote existing config")
			}
			check, err := os.ReadFile(file)
			if err != nil || string(check) != "manual edit" {
				t.Fatal("configuration changed")
			}
			entryFile(t, root, configFile, "\ufeff"+string(data))
			p, err := readProject(root)
			if err != nil || len(p.Apps) != 1 || p.Apps[0].MainClass != "demo.App" || p.DefaultApp != p.Apps[0].ID {
				t.Fatalf("BOM roundtrip: %+v, %v", p, err)
			}
		})
	}
}
func TestDebugPortOrderAndConflict(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	if err = checkDebugPort(port); err == nil || !strings.Contains(err.Error(), "JDWP") {
		t.Fatalf("missing useful conflict error: %v", err)
	}
	root := workspace(t, `{"version":1,"apps":[{"id":"a","mainClass":"Demo","debugPort":`+strconv.Itoa(port)+`}]}`)
	err = runCLI(context.Background(), []string{"debug", "--root", root, "--default-port", "5105"}, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), strconv.Itoa(port)) {
		t.Fatalf("app must override Winc fallback: %v", err)
	}
	r, err := parseInvocation([]string{"debug", "--port", "5105"})
	if err != nil || !r.explicitPort || r.port != 5105 {
		t.Fatalf("explicit port lost: %+v", r)
	}
}
func TestOfflineVersionOverrides(t *testing.T) {
	cfg := &mavenSettings{Offline: true, HelpPluginVersion: "3.5.1", DependencyPluginVersion: "3.8.1"}
	if cfg.goal(outputGoal) != "org.apache.maven.plugins:maven-help-plugin:3.5.1:evaluate" || cfg.goal(classpathGoal) != "org.apache.maven.plugins:maven-dependency-plugin:3.8.1:build-classpath" {
		t.Fatal("wrong goals")
	}
	if err := (&mavenSettings{HelpPluginVersion: "3.4.1:evaluate"}).validate(); err == nil {
		t.Fatal("goal accepted as version")
	}
}
