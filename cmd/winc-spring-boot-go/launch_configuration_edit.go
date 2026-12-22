package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func ensureLaunchConfig(root string) error {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	path := filepath.Join(root, filepath.FromSlash(configFile))
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if err := initConfig(root, io.Discard); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	} else if err != nil {
		return err
	}
	_, _, err = editableLaunchConfig(root)
	return err
}

func editableLaunchConfig(root string) (string, os.FileInfo, error) {
	path := filepath.Join(root, filepath.FromSlash(configFile))
	info, err := os.Lstat(path)
	if err != nil {
		return "", nil, err
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, err
	}
	realDir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() || !within(realRoot, realDir) {
		return "", nil, fmt.Errorf("%s must be a regular file inside the workspace", configFile)
	}
	return filepath.Join(realDir, filepath.Base(path)), info, nil
}

// Keep the project JSON as the only source of truth. During CLI mutations hold
// the shared workspace gate, and recheck that on-disk editor changes haven't
// invalidated the snapshot before replacing it.
func changeLaunchConfig(r invocation, out io.Writer) error {
	if r.configuration == "" {
		return errors.New("select a source application or launch configuration")
	}
	if r.mode == "default-configuration" && !strings.HasPrefix(r.configuration, choiceLaunch) {
		return errors.New("choose a named launch configuration as the default")
	}
	name := strings.TrimSpace(r.name)
	if r.mode != "default-configuration" && (name == "" || strings.ContainsAny(name, "\t\r\n\x00")) {
		return errors.New("enter a single-line launch configuration name")
	}
	_, gate, err := sessionGate(r.root)
	if err != nil {
		return err
	}
	defer gate.Close()
	if err := ensureLaunchConfig(r.root); err != nil {
		return err
	}
	path, info, err := editableLaunchConfig(r.root)
	if err != nil {
		return err
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	p, err := readProject(r.root)
	if err != nil {
		return err
	}
	a, l, err := p.selectConfiguration(r.configuration, "", "")
	if err != nil {
		return err
	}
	var result string
	switch r.mode {
	case "new-configuration", "copy-configuration":
		if r.mode == "new-configuration" {
			l = launchConfiguration{}
		}
		if r.mode == "copy-configuration" && l.ID == "" {
			return errors.New("choose a named launch configuration to copy; use New for an application")
		}
		l.ID, l.Name, l.App = p.nextLaunchID(name), name, a.ID
		p.Launches = append(p.Launches, l)
		result = fmt.Sprintf("Created launch configuration %s [%s]", l.Name, l.ID)
	case "default-configuration":
		p.DefaultLaunch = l.ID
		result = fmt.Sprintf("Default launch configuration: %s [%s]", l.Name, l.ID)
	}
	if err := p.validateLaunches(); err != nil {
		return err
	}
	// Do not re-serialize normalized app defaults or absolute workstation
	// paths; only replace the two fields this operation actually changes.
	var disk map[string]json.RawMessage
	bom := []byte{0xef, 0xbb, 0xbf}
	if err := json.Unmarshal(bytes.TrimPrefix(old, bom), &disk); err != nil {
		return err
	}
	if r.mode == "default-configuration" {
		disk["defaultLaunch"], err = json.Marshal(p.DefaultLaunch)
	} else {
		disk["launchConfigurations"], err = json.Marshal(p.Launches)
	}
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	if bytes.HasPrefix(old, bom) {
		data = append(bom, data...)
	}
	if err := replaceLaunchConfig(path, info, old, append(data, '\n')); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, result)
	return err
}

func replaceLaunchConfig(path string, original os.FileInfo, old, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".launch-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(original.Mode().Perm()); err != nil {
		f.Close()
		return err
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !os.SameFile(original, info) {
		return errors.New("launch configuration changed while editing; reload it and try again")
	}
	onDisk, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(old, onDisk) {
		return errors.New("launch configuration changed while editing; reload it and try again")
	}
	return os.Rename(f.Name(), path)
}

var launchSlug = regexp.MustCompile(`[^a-z0-9]+`)

func (p project) nextLaunchID(name string) string {
	base := strings.Trim(launchSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "launch"
	}
	id := base
	for n := 2; ; n++ {
		if _, ok := p.findLaunch(id); !ok {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
}

// More options is read-only. An explicit selection stays authoritative,
// including a stale selection (which is reported instead of guessed).
func (p project) showConfigurationOptions(choice string, out io.Writer) error {
	var note string
	if choice == "" {
		switch {
		case p.DefaultLaunch != "" || p.DefaultApp != "":
			note = "No selection; showing the workspace default."
		case len(p.Apps) == 1:
			note = "No selection; showing the only application's base options."
		default:
			return showAppOptions(p.Apps, out)
		}
	}
	a, l, err := p.selectConfiguration(choice, "", "")
	if err != nil {
		return err
	}
	if note != "" {
		if _, err := fmt.Fprintln(out, note); err != nil {
			return err
		}
	}
	return showLaunchConfiguration(a, l, out)
}

func appDisplayName(a app) string {
	if a.Label != a.ID {
		return a.Label
	}
	class := a.MainClass
	if i := strings.LastIndexByte(class, '.'); i >= 0 {
		class = class[i+1:]
	}
	return fmt.Sprintf("%s (%s)", class, a.Module)
}

func showAppOptions(apps []app, out io.Writer) error {
	fmt.Fprintln(out, "Automatic selection: saved app options (no launch).")
	for i, a := range apps {
		if i == 6 {
			fmt.Fprintf(out, "\n%d more apps in Configure.\n", len(apps)-i)
			break
		}
		fmt.Fprintf(out, "\n%s\n", appDisplayName(a))
		writeBasicAppOptions(a, out)
	}
	_, err := fmt.Fprintln(out, "\nSelect an app for its full summary. Edit configuration to change values or complete missing fields.")
	return err
}

func writeBasicAppOptions(a app, out io.Writer) {
	fmt.Fprintf(out, "JVM options: %s\nSpring active profiles (configured): %s\nProgram arguments: %s\n",
		configuredCount(len(a.JVMArgs)), launchOption(strings.Join(a.Profiles, ", "), "not set"), configuredCount(len(a.Args)))
}

func showLaunchConfiguration(a app, l launchConfiguration, out io.Writer) error {
	name, build, policy := l.Name, l.BeforeLaunch, l.InstancePolicy
	if name == "" {
		name = appDisplayName(a)
	}
	if build == "" {
		build = "build"
	}
	if policy == "" {
		policy = "restart"
	}
	fmt.Fprintf(out, "%s\nApp: %s (%s)\nMain: %s\nJDK: %s\nWorking directory: %s\n", name, a.Label, a.Module,
		a.MainClass, launchOption(a.JavaHome, "JAVA_HOME / PATH"), launchOption(a.WorkingDirectory, "build default"))
	writeBasicAppOptions(a, out)
	fmt.Fprintf(out, "Runtime environment overrides: %d\nEnvironment file: %s\nMaven profiles: %s\n",
		len(a.Env), launchOption(a.EnvFile, "none"), launchOption(strings.Join(a.MavenProfiles, ", "), "not set"))
	if a.DebugPort != 0 {
		fmt.Fprintf(out, "JDWP: 127.0.0.1:%d\n", a.DebugPort)
	} else {
		fmt.Fprintln(out, "JDWP: editor default")
	}
	if l.DebugSuspend != nil {
		fmt.Fprintf(out, "Wait for debugger: %t\n", *l.DebugSuspend)
	} else {
		fmt.Fprintln(out, "Wait for debugger: editor default")
	}
	_, err := fmt.Fprintf(out, "Before launch: %s\nInstance policy: %s\n", build, policy)
	return err
}

func configuredCount(n int) string {
	if n == 0 {
		return "not set"
	}
	return fmt.Sprintf("%d configured", n)
}

func launchOption(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
