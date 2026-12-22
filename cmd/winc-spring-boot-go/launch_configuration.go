package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
)

// An entry identifies the actual module/main. A launch configuration optionally
// overrides its settings without duplicating the entry or changing --app.
type launchConfiguration struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	App  string `json:"app"`

	JavaHome         *string            `json:"javaHome,omitempty"`
	WorkingDirectory *string            `json:"workingDirectory,omitempty"`
	EnvFile          *string            `json:"envFile,omitempty"`
	Env              *map[string]string `json:"env,omitempty"`
	JVMArgs          *[]string          `json:"jvmArgs,omitempty"`
	Args             *[]string          `json:"args,omitempty"`
	SpringProfiles   *[]string          `json:"springProfiles,omitempty"`
	MavenProfiles    *[]string          `json:"mavenProfiles,omitempty"`
	DebugPort        *int               `json:"debugPort,omitempty"`
	DebugSuspend     *bool              `json:"debugSuspend,omitempty"`
	BeforeLaunch     string             `json:"beforeLaunch,omitempty"`
	InstancePolicy   string             `json:"instancePolicy,omitempty"`
}

const (
	choiceApp    = "app:"
	choiceLaunch = "launch:"
)

var launchID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func (p project) validateLaunches() error {
	seen := make(map[string]bool, len(p.Launches))
	for _, l := range p.Launches {
		if !launchID.MatchString(l.ID) || seen[l.ID] {
			return fmt.Errorf("launch configuration requires a unique id using a-z, 0-9, _ or -: %q", l.ID)
		}
		seen[l.ID] = true
		if strings.TrimSpace(l.Name) == "" || strings.ContainsAny(l.Name, "\t\r\n\x00") {
			return fmt.Errorf("launch configuration %q requires a single-line name", l.ID)
		}
		entry, err := p.selectApp(l.App, "")
		if l.App == "" || err != nil {
			return fmt.Errorf("launch configuration %q references unknown app %q", l.ID, l.App)
		}
		if err := validateAppOptions(l.apply(entry, p.Root)); err != nil {
			return fmt.Errorf("launch configuration %q: %w", l.ID, err)
		}
		switch l.BeforeLaunch {
		case "", "build":
		case "reuse":
			if p.Gradle {
				return fmt.Errorf("launch configuration %q: beforeLaunch reuse is Maven-only", l.ID)
			}
		default:
			return fmt.Errorf("launch configuration %q: beforeLaunch must be build or reuse", l.ID)
		}
		switch l.InstancePolicy {
		case "", "restart", "single", "parallel":
		default:
			return fmt.Errorf("launch configuration %q: instancePolicy must be restart, single or parallel", l.ID)
		}
	}
	if p.DefaultLaunch != "" && !seen[p.DefaultLaunch] {
		return fmt.Errorf("defaultLaunch %q is not in launchConfigurations", p.DefaultLaunch)
	}
	return nil
}

func override[T any](as *T, v *T) {
	if v != nil {
		*as = *v
	}
}

func (l launchConfiguration) apply(a app, root string) app {
	override(&a.JavaHome, l.JavaHome)
	if a.JavaHome != "" && !filepath.IsAbs(a.JavaHome) {
		a.JavaHome = filepath.Join(root, a.JavaHome)
	}
	override(&a.WorkingDirectory, l.WorkingDirectory)
	override(&a.EnvFile, l.EnvFile)
	override(&a.JVMArgs, l.JVMArgs)
	override(&a.Args, l.Args)
	override(&a.Profiles, l.SpringProfiles)
	override(&a.MavenProfiles, l.MavenProfiles)
	override(&a.DebugPort, l.DebugPort)
	// Explicitly empty values clear app defaults without touching the process
	// environment or the selected envFile.
	override(&a.Env, l.Env)
	return a
}

func (p project) findLaunch(id string) (launchConfiguration, bool) {
	for _, l := range p.Launches {
		if l.ID == id {
			return l, true
		}
	}
	return launchConfiguration{}, false
}

func (p project) selectConfiguration(choice, appID, file string) (app, launchConfiguration, error) {
	var l launchConfiguration
	if id, has := strings.CutPrefix(choice, choiceLaunch); has {
		found, ok := p.findLaunch(id)
		if !ok {
			return app{}, l, fmt.Errorf("unknown launch configuration %q; refresh the chooser", id)
		}
		l = found
		appID = l.App
	} else if id, has := strings.CutPrefix(choice, choiceApp); has && id != "" {
		appID = id
	} else if choice != "" {
		return app{}, l, errors.New("configuration selection must be launch:<id> or app:<id>")
	}
	var fallback launchConfiguration
	if choice == "" && appID == "" {
		if found, ok := p.findLaunch(p.DefaultLaunch); ok {
			fallback = found
			// Keep selectApp's source and module resolution. Only change the
			// fallback (including ambiguous entries in a known module).
			p.DefaultApp = found.App
		}
	}
	a, err := p.selectApp(appID, file)
	if err != nil {
		return a, l, err
	}
	// An active file still has precedence. Never use a named default to
	// bypass the existing source/selection checks or launch another module.
	if fallback.ID != "" && fallback.App == a.ID {
		l = fallback
	}
	if l.ID != "" {
		a = l.apply(a, p.Root)
	}
	return a, l, nil
}

func (p project) listConfigurations(out io.Writer) error {
	write := func(l launchConfiguration) error {
		_, err := fmt.Fprintf(out, "%s%s\t%s\n", choiceLaunch, l.ID, l.Name)
		return err
	}
	if def, ok := p.findLaunch(p.DefaultLaunch); ok {
		if err := write(def); err != nil {
			return err
		}
	}
	for _, l := range p.Launches {
		if l.ID != p.DefaultLaunch {
			if err := write(l); err != nil {
				return err
			}
		}
	}
	writeEntry := func(a app) error {
		_, err := fmt.Fprintf(out, "%s%s\t%s\n", choiceApp, a.ID, a.Label)
		return err
	}
	for _, a := range p.Apps {
		if a.ID == p.DefaultApp {
			if err := writeEntry(a); err != nil {
				return err
			}
		}
	}
	for _, a := range p.Apps {
		if a.ID != p.DefaultApp {
			if err := writeEntry(a); err != nil {
				return err
			}
		}
	}
	return nil
}
