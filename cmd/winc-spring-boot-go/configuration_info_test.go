package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoreOptionsFromWincManifest(t *testing.T) {
	raw, err := os.ReadFile("../../plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Contributes struct{ Commands []manifestAction }
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	commands := make(map[string][]string)
	for _, c := range manifest.Contributes.Commands {
		commands[c.ID] = c.Args
	}
	legacyA := app{ID: "a", Label: "Admin", MainClass: "demo.Admin", Module: "."}
	legacyB := app{ID: "b", Label: "Replay", MainClass: "demo.Replay", Module: "."}
	named := launchConfiguration{ID: "test", Name: "Admin test", App: "a",
		JVMArgs: &[]string{"-Dfixture=private"}, Args: &[]string{"private-arg"},
		SpringProfiles: &[]string{"local"}, Env: &map[string]string{"SECRET": "private-value"}}
	defaultProject := project{Version: 1, Apps: []app{legacyA, legacyB}}
	for _, tc := range []struct {
		label, selection string
		p                project
		want, absent     []string
	}{
		{"legacy pair without default", "", defaultProject,
			[]string{"Automatic selection", "Admin", "Replay", "JVM options: not set", "Spring active profiles (configured): not set", "Program arguments: not set", "Edit configuration"},
			[]string{"Main:", "workspace default", "app:a", "app:b"}},
		{"legacy explicit app", "app:b", defaultProject,
			[]string{"Main: demo.Replay", "JVM options: not set", "Program arguments: not set", "Spring active profiles (configured): not set"},
			[]string{"Main: demo.Admin"}},
		{"only application", "", project{Version: 1, Apps: []app{legacyB}},
			[]string{"only application's base options", "Main: demo.Replay"}, nil},
		{"legacy default", "", project{Version: 1, Apps: defaultProject.Apps, DefaultApp: "b"},
			[]string{"workspace default", "Main: demo.Replay"}, []string{"Main: demo.Admin"}},
		{"named choices without default", "", project{Version: 1, Apps: defaultProject.Apps, Launches: []launchConfiguration{named}},
			[]string{"Automatic selection", "Admin", "Replay"}, []string{"Main:", "private", "launch:test"}},
		{"named default", "", project{Version: 1, Apps: defaultProject.Apps, Launches: []launchConfiguration{named}, DefaultLaunch: "test"},
			[]string{"workspace default", "Admin test", "Main: demo.Admin", "JVM options: 1 configured", "Program arguments: 1 configured", "Spring active profiles (configured): local"},
			[]string{"private", "Main: demo.Replay"}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, filepath.FromSlash(configFile))
			if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			config, err := json.Marshal(tc.p)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, config, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "pom.xml"), []byte("<project/>"), 0o600); err != nil {
				t.Fatal(err)
			}
			arguments := func(command, selection string) []string {
				r := strings.NewReplacer("${project:root}", root, "${input:configuration}", selection, "${input:jvmArgs}", "",
					"${input:configurationSource}", selection, "${input:launchName}", "Test copy",
					"${setting:debugPort}", "5005", "${setting:debugSuspend}", "false")
				var args []string
				for _, arg := range commands[command] {
					args = append(args, r.Replace(arg))
				}
				return args
			}
			ctx := context.Background()
			var out bytes.Buffer
			if err := runCLI(ctx, arguments("configuration-info", tc.selection), &out, io.Discard); err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("missing %q in %s", want, &out)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(out.String(), absent) {
					t.Errorf("unexpected %q in %s", absent, &out)
				}
			}
			if err := runCLI(ctx, arguments("configuration-info", "launch:deleted"), io.Discard, io.Discard); err == nil ||
				!strings.Contains(err.Error(), "unknown launch configuration") {
				t.Fatalf("a stale nonempty choice must not fall back: %v", err)
			}
			for _, id := range []string{"run-selected", "debug-selected", "compile-reload-selected", "new-configuration", "copy-configuration", "default-configuration"} {
				if _, err := parseInvocation(arguments(id, "")); err == nil || !strings.Contains(err.Error(), "select a launch configuration") {
					t.Fatalf("%s: empty choice must still be rejected: %v", id, err)
				}
			}
			if after, err := os.ReadFile(path); err != nil || !bytes.Equal(config, after) {
				t.Fatalf("More options must leave app and launch configuration unchanged: %v", err)
			}
		})
	}
}
