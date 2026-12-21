package main

import (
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
	Root       string `json:"-"`
	Version    int    `json:"version"`
	DefaultApp string `json:"defaultApp"`
	Apps       []app  `json:"apps"`
}

type app struct {
	ID               string   `json:"id"`
	Label            string   `json:"label"`
	Module           string   `json:"module"`
	MainClass        string   `json:"mainClass"`
	WorkingDirectory string   `json:"workingDirectory"`
	Profiles         []string `json:"profiles"`
	MavenProfiles    []string `json:"mavenProfiles"`
	JVMArgs          []string `json:"jvmArgs"`
	Args             []string `json:"args"`
}

func readProject(root string) (*project, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(root, filepath.FromSlash(configFile))
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", file, err)
	}
	defer f.Close()

	p := &project{Root: root}
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(p); err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s must contain one JSON object", file)
	}
	if p.Version != 1 || len(p.Apps) == 0 {
		return nil, errors.New("launcher configuration requires version 1 and at least one app")
	}
	if st, err := os.Stat(filepath.Join(root, "pom.xml")); err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("Maven workspace has no pom.xml: %s", root)
	}
	seen := make(map[string]bool)
	for i := range p.Apps {
		a := &p.Apps[i]
		a.ID, a.Label, a.MainClass = strings.TrimSpace(a.ID), strings.TrimSpace(a.Label), strings.TrimSpace(a.MainClass)
		if a.ID == "" || seen[a.ID] || strings.ContainsAny(a.ID, "\t\r\n\x00") {
			return nil, fmt.Errorf("apps[%d] requires a unique single-line id", i)
		}
		if a.MainClass == "" || strings.HasPrefix(a.MainClass, "-") || strings.ContainsAny(a.MainClass, "/\\:; \t\r\n\x00") {
			return nil, fmt.Errorf("app %q requires a Java main class name", a.ID)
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
		for _, profile := range a.MavenProfiles {
			if profile == "" || strings.ContainsAny(profile, ", \t\r\n\x00") {
				return nil, fmt.Errorf("app %q requires one Maven profile per item", a.ID)
			}
		}
		seen[a.ID] = true
	}
	if p.DefaultApp != "" && !seen[p.DefaultApp] {
		return nil, fmt.Errorf("defaultApp %q is not in apps", p.DefaultApp)
	}
	return p, nil
}

func (p project) selectApp(id string, file string) (app, error) {
	if id != "" {
		for _, a := range p.Apps {
			if a.ID == id {
				return a, nil
			}
		}
		return app{}, fmt.Errorf("unknown application %q; use discover for configured ids", id)
	}
	if module, found := containingModule(p.Root, file); found {
		var matches []app
		for _, a := range p.Apps {
			rel, err := filepath.Rel(filepath.Join(p.Root, module), filepath.Join(p.Root, a.Module))
			if err == nil && rel == "." {
				matches = append(matches, a)
			}
		}
		if len(matches) > 1 {
			if !filepath.IsAbs(file) {
				file = filepath.Join(p.Root, file)
			}
			var exact []app
			for _, a := range matches {
				if a.matchesSource(filepath.Join(p.Root, module), file) {
					exact = append(exact, a)
				}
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
	if len(p.Apps) == 1 {
		return p.Apps[0], nil
	}
	return app{}, errors.New("no application selected; choose an application or set defaultApp")
}

func (a app) matchesSource(module, file string) bool {
	path, err := filepath.Rel(module, file)
	if err != nil {
		return false
	}
	path = filepath.ToSlash(path)
	name := strings.ReplaceAll(a.MainClass, ".", "/")
	return path == "src/main/java/"+name+".java" ||
		path == "src/main/kotlin/"+name+".kt" ||
		path == "src/main/kotlin/"+strings.TrimSuffix(name, "Kt")+".kt"
}

// Stop at the nearest Maven module. A non-runnable sibling must not be
// mistaken for a root application just because its directory is nested.
func containingModule(root, file string) (string, bool) {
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
		if st, err := os.Stat(filepath.Join(dir, "pom.xml")); err == nil && st.Mode().IsRegular() {
			return rel, true
		}
		if rel == "." || filepath.Dir(dir) == dir {
			return "", false
		}
	}
}
