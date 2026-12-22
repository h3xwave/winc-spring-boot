package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const configFile = ".winc/spring-boot-go.json"

type project struct {
	Root          string                `json:"-"`
	Gradle        bool                  `json:"-"`
	Version       int                   `json:"version"`
	DefaultApp    string                `json:"defaultApp,omitempty"`
	JavaHome      string                `json:"javaHome,omitempty"`
	Maven         *mavenSettings        `json:"maven,omitempty"`
	Apps          []app                 `json:"apps"`
	Launches      []launchConfiguration `json:"launchConfigurations,omitempty"`
	DefaultLaunch string                `json:"defaultLaunch,omitempty"`
}

type app struct {
	JavaHome  string            `json:"javaHome,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	EnvFile   string            `json:"envFile,omitempty"`
	DebugPort int               `json:"debugPort,omitempty"`
	maven     *mavenSettings

	ID               string   `json:"id"`
	Label            string   `json:"label"`
	Module           string   `json:"module"`
	MainClass        string   `json:"mainClass"`
	MainSource       string   `json:"mainSource,omitempty"`
	WorkingDirectory string   `json:"workingDirectory,omitempty"`
	Profiles         []string `json:"profiles,omitempty"`
	MavenProfiles    []string `json:"mavenProfiles,omitempty"`
	JVMArgs          []string `json:"jvmArgs,omitempty"`
	Args             []string `json:"args"`
}

func readConfig(file string, p *project) error {
	f, err := os.Open(file)
	if err != nil {
		return fmt.Errorf("open %s: %w", file, err)
	}
	defer f.Close()

	reader := bufio.NewReader(f)
	if prefix, _ := reader.Peek(3); bytes.Equal(prefix, []byte{0xef, 0xbb, 0xbf}) {
		_, _ = reader.Discard(3)
	}
	d := json.NewDecoder(reader)
	d.DisallowUnknownFields()
	if err := d.Decode(p); err != nil {
		return fmt.Errorf("parse %s: %w", file, err)
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s must contain one JSON object", file)
	}
	if p.Version != 1 || len(p.Apps) == 0 {
		return errors.New("launcher configuration requires version 1 and at least one app")
	}
	return nil
}

func readProject(root string) (*project, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	p := &project{Root: root}
	if st, err := os.Stat(filepath.Join(root, "pom.xml")); err != nil || !st.Mode().IsRegular() {
		if !isGradleRoot(root) {
			return nil, fmt.Errorf("no Maven or Gradle build at %s", root)
		}
		p.Gradle = true
	}
	file := filepath.Join(root, filepath.FromSlash(configFile))
	// A dangling config symlink is a broken configuration, not permission to scan.
	if _, err := os.Lstat(file); errors.Is(err, os.ErrNotExist) {
		if p.Gradle {
			p.Apps, err = discoverGradle(root)
		} else {
			p.Apps, err = discoverMaven(root)
		}
		if err != nil {
			return nil, err
		}
		if len(p.Apps) == 0 {
			return nil, fmt.Errorf("no Spring Boot application found; configure %s", configFile)
		}
	} else if err := readConfig(file, p); err != nil {
		return nil, err
	}
	if err := p.Maven.validate(); err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	for i := range p.Apps {
		a := &p.Apps[i]
		a.ID, a.Label, a.MainClass = strings.TrimSpace(a.ID), strings.TrimSpace(a.Label), strings.TrimSpace(a.MainClass)
		if a.ID == "" || seen[a.ID] || strings.ContainsAny(a.ID, "\t\r\n\x00") {
			return nil, fmt.Errorf("apps[%d] requires a unique single-line id", i)
		}
		if !className.MatchString(a.MainClass) {
			return nil, fmt.Errorf("app %q requires a Java main class name", a.ID)
		}
		if a.MainSource != "" {
			a.MainSource = filepath.Clean(filepath.FromSlash(a.MainSource))
			if !filepath.IsLocal(a.MainSource) || !isSource(a.MainSource) {
				return nil, fmt.Errorf("app %q mainSource must be a .java or .kt path relative to its module", a.ID)
			}
		}
		if a.Label == "" {
			a.Label = a.ID
		}
		if strings.ContainsAny(a.Label, "\t\r\n\x00") {
			return nil, fmt.Errorf("app %q label must be one line", a.ID)
		}
		a.Module = filepath.Clean(filepath.FromSlash(a.Module))
		if !filepath.IsLocal(a.Module) {
			return nil, fmt.Errorf("app %q module must be relative to the workspace", a.ID)
		}
		if a.JavaHome == "" {
			a.JavaHome = p.JavaHome
		}
		if a.JavaHome != "" && !filepath.IsAbs(a.JavaHome) {
			a.JavaHome = filepath.Join(root, a.JavaHome)
		}
		if err := validateAppOptions(*a); err != nil {
			return nil, err
		}
		a.maven = p.Maven
		seen[a.ID] = true
	}
	if p.DefaultApp != "" && !seen[p.DefaultApp] {
		return nil, fmt.Errorf("defaultApp %q is not in apps", p.DefaultApp)
	}
	if err := p.validateLaunches(); err != nil {
		return nil, err
	}
	return p, nil
}

func validateAppOptions(a app) error {
	for _, profile := range a.MavenProfiles {
		if profile == "" || strings.ContainsAny(profile, ", \t\r\n\x00") {
			return fmt.Errorf("app %q requires one Maven profile per item", a.ID)
		}
	}
	if a.DebugPort != 0 && (a.DebugPort < 1024 || a.DebugPort > 65535) {
		return fmt.Errorf("app %q debugPort must be between 1024 and 65535", a.ID)
	}
	if err := validateAppEnv(a.Env); err != nil {
		return fmt.Errorf("app %q: %w", a.ID, err)
	}
	if a.EnvFile != "" && !filepath.IsLocal(filepath.FromSlash(a.EnvFile)) {
		return fmt.Errorf("app %q envFile must be relative to the workspace", a.ID)
	}
	return nil
}

func (p project) selectApp(id string, file string) (app, error) {
	if id != "" {
		for _, a := range p.Apps {
			if a.ID == id {
				return a, nil
			}
		}
		return app{}, fmt.Errorf("unknown application %q; use discover for available ids", id)
	}
	if module, found := p.containingModule(file); found {
		var matches []app
		for _, a := range p.Apps {
			if samePath(filepath.Join(p.Root, module), filepath.Join(p.Root, a.Module)) {
				matches = append(matches, a)
			}
		}
		if isSource(file) {
			if !filepath.IsAbs(file) {
				file = filepath.Join(p.Root, file)
			}
			exact, err := matchActiveSource(filepath.Join(p.Root, module), file, matches)
			if err != nil {
				return app{}, err
			}
			if len(exact) != 0 {
				matches = exact
			}
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
		if len(matches) > 1 {
			for _, a := range matches {
				if a.ID == p.DefaultApp {
					return a, nil
				}
			}
			return app{}, errors.New("multiple applications in the current module; choose an application explicitly")
		}
	}
	if p.DefaultApp != "" {
		return p.selectApp(p.DefaultApp, "")
	}
	if len(p.Apps) == 1 && (!p.Gradle || file == "") {
		return p.Apps[0], nil
	}
	return app{}, errors.New("no application selected; choose an application or set defaultApp")
}

func samePath(a, b string) bool {
	rel, err := filepath.Rel(a, b)
	return err == nil && rel == "."
}

// Stop at the nearest module. A non-runnable sibling must not be
// mistaken for a root application just because its directory is nested.
func (p project) containingModule(file string) (string, bool) {
	root := p.Root
	if file == "" {
		return "", false
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		rel, err := filepath.Rel(root, dir)
		if err != nil || !filepath.IsLocal(rel) {
			return "", false
		}
		if p.Gradle {
			// A nested directory can be a project with no build file. Don't
			// assign arbitrary descendants to the first runnable ancestor.
			known := isGradleRoot(dir)
			for _, a := range p.Apps {
				if !samePath(filepath.Join(root, a.Module), dir) {
					continue
				}
				known = true
				if a.MainSource != "" && samePath(filepath.Join(dir, a.MainSource), file) {
					return rel, true
				}
			}
			if known {
				return rel, dir == filepath.Dir(file) || within(filepath.Join(dir, "src"), file)
			}
		} else if st, err := os.Stat(filepath.Join(dir, "pom.xml")); err == nil && st.Mode().IsRegular() {
			return rel, true
		}
		if rel == "." || filepath.Dir(dir) == dir {
			return "", false
		}
	}
}
