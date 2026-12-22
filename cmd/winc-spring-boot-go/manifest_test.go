package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type manifestAction struct {
	ID      string
	Command string
	Args    []string
	CWD     string
	Where   any // Buttons have one location, menus can have several.
	In      string
	Output  string
	Shell   bool
	When    struct {
		ProjectFiles []string
	}
}

func TestWincManifestCLIContract(t *testing.T) {
	data, err := os.ReadFile("../../plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		ID, Version string
		Permissions []manifestAction
		Contributes struct {
			Commands, Buttons, Menus, Keybindings []manifestAction
			Inputs                                []struct {
				Key         string
				Remember    *bool
				Required    *bool
				Default     string
				Placeholder string
				Discover    struct{ Command manifestAction }
			}
			Dialogs []struct {
				ID     string
				Fields []string
				Footer struct{ Right []manifestAction }
			}
			Settings []struct {
				Key string
			}
		}
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	var version bytes.Buffer
	if err := runCLI(context.Background(), []string{"--version"}, &version, &version); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(version.String()); got != "winc-spring-boot-go "+launcherVersion || (launcherVersion != "dev" && launcherVersion != manifest.Version) {
		t.Fatalf("launcher version %q does not match manifest %q", got, manifest.Version)
	}

	const executable = "winc-spring-boot-go"
	root := t.TempDir()
	file := filepath.Join(root, "src", "main", "java", "with spaces.java")
	const appID = "alternate"
	const extra = `-Xmx1g -Dlabel='two words'`
	substitutions := strings.NewReplacer(
		"${project:root}", root, "${file:path}", file, "${input:app}", appID,
		"${input:jvmArgs}", extra,
		"${input:session}", "active-instance",
		"${setting:debugPort}", "5105", "${setting:debugSuspend}", "true",
	)
	modes := make(map[string]bool)
	for _, rule := range manifest.Permissions {
		if rule.Command == executable && len(rule.Args) == 1 {
			modes[rule.Args[0]] = true
		}
	}
	parse := func(t *testing.T, action manifestAction) invocation {
		t.Helper()
		if action.Command != executable || action.Shell || action.CWD != "${project:root}" {
			t.Fatalf("unexpected command contract: %+v", action)
		}
		if len(action.Args) == 0 || !modes[action.Args[0]] {
			t.Fatalf("action is missing a matching process permission: %+v", action)
		}
		args := make([]string, len(action.Args))
		for i, arg := range action.Args {
			args[i] = substitutions.Replace(arg)
			if strings.Contains(args[i], "${") {
				t.Fatalf("unknown Winc argument placeholder: %q", args[i])
			}
		}
		request, err := parseInvocation(args)
		if err != nil {
			t.Fatal(err)
		}
		if request.root != root {
			t.Fatalf("root = %q, want %q", request.root, root)
		}
		return request
	}

	settings := make(map[string]bool)
	for _, setting := range manifest.Contributes.Settings {
		settings[setting.Key] = true
	}
	for _, key := range []string{"debugPort", "debugSuspend"} {
		if !settings[key] {
			t.Errorf("missing manifest setting %q", key)
		}
	}
	var picker, sessions, options bool
	for _, input := range manifest.Contributes.Inputs {
		if input.Key == "jvmArgs" {
			options = true
			if input.Remember == nil || *input.Remember || input.Required == nil || *input.Required || input.Default != "" {
				t.Fatal("JVM options must be optional and start blank on every fresh dialog")
			}
			if input.Placeholder != extra || strings.ContainsAny(input.Placeholder, "%!\"\r\n") {
				t.Fatal("use the tested example accepted by Winc's Windows argument checks")
			}
		}
		if input.Key == "app" {
			picker = true
			if r := parse(t, input.Discover.Command); r.mode != "discover" {
				t.Fatalf("picker does not run discover: %+v", r)
			}
		}
		if input.Key == "session" {
			sessions = true
			if r := parse(t, input.Discover.Command); r.mode != "sessions" || input.Remember == nil || *input.Remember {
				t.Fatal("stop must discover live sessions without remembering a past selection")
			}
		}
	}
	if !picker || !sessions || !options {
		t.Fatal("missing application picker, session picker or JVM options")
	}

	checkProjectFiles := func(t *testing.T, action manifestAction) {
		t.Helper()
		if action.ID == "test-class" || action.Command == manifest.ID+".test-class" {
			if !slices.Equal(action.When.ProjectFiles, []string{"pom.xml"}) {
				t.Fatal("test-class is Maven only")
			}
			return
		}
		for _, name := range []string{configFile, "pom.xml", "settings.gradle", "settings.gradle.kts", "build.gradle", "build.gradle.kts"} {
			if !slices.Contains(action.When.ProjectFiles, name) {
				t.Errorf("Winc action %q / %q cannot match a project with only %q: %v", action.ID, action.Command, name, action.When.ProjectFiles)
			}
		}
	}
	commands := make(map[string]bool)
	for _, command := range manifest.Contributes.Commands {
		t.Run(command.ID, func(t *testing.T) {
			if commands[command.ID] {
				t.Fatalf("duplicate command %q", command.ID)
			}
			commands[command.ID] = true
			checkProjectFiles(t, command)
			mode, selected := strings.CutSuffix(command.ID, "-selected")
			want := invocation{mode: mode, root: root, activeFile: file}
			want.managed = mode == "run" || mode == "debug"
			if mode == "stop" {
				want.activeFile, want.session = "", "active-instance"
			} else if selected {
				want.activeFile, want.appID = "", appID
				if want.managed {
					want.jvmArgs = extra
				}
			}
			if selected && (command.In != "background" || command.Output != "notify") {
				t.Fatal("Winc reuses terminal slots by command ID, not by application")
			}
			if mode == "debug" {
				want.port, want.suspend = 5105, true
			}
			if got := parse(t, command); got != want {
				t.Errorf("invocation = %+v, want %+v", got, want)
			}
		})
	}
	for _, mode := range []string{"run", "debug", "compile-reload"} {
		if !commands[mode] || !commands[mode+"-selected"] {
			t.Errorf("incomplete Winc commands for %q", mode)
		}
	}

	if commands["reuse"] || commands["reuse-selected"] || modes["reuse"] {
		t.Fatal("fast restart is CLI-only")
	}
	var toolbar []string
	for _, button := range manifest.Contributes.Buttons {
		if button.Where == "toolbar" {
			toolbar = append(toolbar, button.Command)
		}
	}
	// Winc places plugin buttons starting at the right edge. The overflow
	// button belongs to Winc and must not count as a fifth plugin contribution.
	slices.Reverse(toolbar)
	if want := []string{manifest.ID + ".run", manifest.ID + ".debug", "dialog:" + manifest.ID + ".stop", "dialog:" + manifest.ID + ".choose"}; !slices.Equal(toolbar, want) {
		t.Fatalf("toolbar from left to right = %v, want %v", toolbar, want)
	}
	dialogs := make(map[string]bool)
	hasCommand := func(target string) bool {
		id, found := strings.CutPrefix(target, manifest.ID+".")
		return found && commands[id]
	}
	for _, dialog := range manifest.Contributes.Dialogs {
		dialogs[dialog.ID] = true
		if dialog.ID == "stop" {
			if !slices.Equal(dialog.Fields, []string{"session"}) || len(dialog.Footer.Right) != 1 || dialog.Footer.Right[0].Command != manifest.ID+".stop-selected" {
				t.Fatal("Stop must operate only on the selected live session")
			}
		} else if !slices.Equal(dialog.Fields, []string{"app", "jvmArgs", "debugPort", "debugSuspend"}) {
			t.Errorf("dialog %q has unexpected fields: %v", dialog.ID, dialog.Fields)
		}
		for _, target := range dialog.Footer.Right {
			if !hasCommand(target.Command) || !strings.HasSuffix(target.Command, "-selected") {
				t.Errorf("dialog %q does not target an application-specific action: %q", dialog.ID, target.Command)
			}
		}
	}
	for _, actions := range [][]manifestAction{manifest.Contributes.Buttons, manifest.Contributes.Menus, manifest.Contributes.Keybindings} {
		for _, target := range actions {
			checkProjectFiles(t, target)
			id, dialog := strings.CutPrefix(target.Command, "dialog:"+manifest.ID+".")
			if !(dialog && dialogs[id]) && !hasCommand(target.Command) {
				t.Errorf("unknown Winc action %q", target.Command)
			}
		}
	}
}
