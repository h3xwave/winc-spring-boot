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
	Output  any
	Save    string
	Stdin   string
	Shell   bool
	When    struct {
		ProjectFiles []string
		Extensions   []string
		FileNames    []string
		Remote       *bool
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
				Fields []any
				Footer struct {
					Left  manifestAction
					Right []manifestAction
				}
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
	const selection = "launch:alternate"
	const extra = `-Xmx1g -Dlabel='two words'`
	substitutions := strings.NewReplacer(
		"${project:root}", root, "${file:path}", file, "${input:configuration}", selection, "${input:configurationSource}", "launch:manager-source", "${input:launchName}", "Example profile",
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
	var picker, managementPicker, sessions, options bool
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
		if input.Key == "configuration" {
			picker = true
			if r := parse(t, input.Discover.Command); r.mode != "configurations" || input.Required == nil || *input.Required || input.Remember == nil || !*input.Remember {
				t.Fatalf("run picker must remember a launch choice and allow Edit with no selection: %+v", r)
			}
		}
		if input.Key == "configurationSource" {
			managementPicker = true
			if r := parse(t, input.Discover.Command); r.mode != "configurations" || input.Required == nil || *input.Required || input.Remember == nil || *input.Remember {
				t.Fatalf("management must use a separate, unremembered choice: %+v", r)
			}
		}
		if input.Key == "session" {
			sessions = true
			if r := parse(t, input.Discover.Command); r.mode != "sessions" || input.Remember == nil || *input.Remember {
				t.Fatal("stop must discover live sessions without remembering a past selection")
			}
		}
	}
	if !picker || !managementPicker || !sessions || !options {
		t.Fatal("missing launch or management picker, session picker or JVM options")
	}

	checkProjectFiles := func(t *testing.T, action manifestAction) {
		t.Helper()
		if action.ID == "complete-config" {
			if !slices.Equal(action.When.FileNames, []string{"spring-boot-go.json"}) ||
				!slices.Equal(action.When.ProjectFiles, []string{configFile}) ||
				action.When.Remote == nil || *action.When.Remote {
				t.Fatal("completion must target the local project configuration file")
			}
			return
		}

		if action.ID == "test-class" || action.Command == manifest.ID+".test-class" {
			if !slices.Equal(action.When.ProjectFiles, []string{"pom.xml"}) {
				t.Fatal("test-class is Maven only")
			}
			return
		}
		switch action.ID {
		case "edit-config", "configuration-info", "new-configuration", "copy-configuration", "default-configuration":
			if len(action.When.Extensions) != 0 {
				t.Errorf("workspace action %q must not depend on the current file type", action.ID)
			}
		}
		if action.Command == "dialog:"+manifest.ID+".manage" && len(action.When.Extensions) != 0 {
			t.Fatal("the project menu must not depend on the current file type")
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
				want.activeFile, want.configuration = "", selection
				if want.managed {
					want.jvmArgs = extra
				}
			}
			switch mode {
			case "edit-config":
				want.activeFile = ""
				output, ok := command.Output.(map[string]any)
				if !ok || output["to"] != "open" || output["path"] != configFile {
					t.Fatal("Edit must open the same project configuration file")
				}
			case "complete-config":
				if command.Stdin != "document" || command.Save != "" || command.Output != "notify" || command.In != "background" {
					t.Fatal("completion must compare the editor document without saving or returning it into the log")
				}

			case "configuration-info":
				want.activeFile, want.configuration = "", selection
				if command.Save != "" {
					t.Fatal("More options must not ask Winc to save project files")
				}
			case "new-configuration", "copy-configuration", "default-configuration":
				want.activeFile, want.configuration = "", "launch:manager-source"
				if mode == "new-configuration" || mode == "copy-configuration" {
					want.name = "Example profile"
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
		switch dialog.ID {
		case "stop":
			if !slices.Equal(dialog.Fields, []any{"session"}) || len(dialog.Footer.Right) != 1 || dialog.Footer.Right[0].Command != manifest.ID+".stop-selected" {
				t.Fatal("Stop must operate only on the selected live session")
			}
		case "choose":
			if len(dialog.Fields) != 4 || dialog.Fields[0] != "configuration" || dialog.Fields[1] != "jvmArgs" {
				t.Errorf("wrong configure fields: %v", dialog.Fields)
			}
			last, ok := dialog.Fields[2].(map[string]any)
			if !ok || last["command"] != manifest.ID+".configuration-info" {
				t.Errorf("More options must inspect the selected configuration: %v", dialog.Fields)
			}
			complete, ok := dialog.Fields[3].(map[string]any)
			if !ok || complete["command"] != manifest.ID+".complete-config" {
				t.Errorf("completion must remain a separate explicit action: %v", dialog.Fields)
			}
		case "manage":
			if !slices.Equal(dialog.Fields, []any{"configurationSource", "launchName"}) || len(dialog.Footer.Right) != 3 {
				t.Errorf("wrong manage fields: %v", dialog.Fields)
			}
		}
		if dialog.ID != "stop" && dialog.Footer.Left.Command != manifest.ID+".edit-config" {
			t.Errorf("dialog %q has no Edit configuration button", dialog.ID)
		}
		for _, target := range dialog.Footer.Right {
			if !hasCommand(target.Command) {
				t.Errorf("dialog %q targets an unknown action: %q", dialog.ID, target.Command)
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
