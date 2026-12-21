package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type discoveryPOM struct {
	XMLName    xml.Name `xml:"project"`
	Packaging  string   `xml:"packaging"`
	Modules    []string `xml:"modules>module"`
	Properties struct {
		Values []struct {
			XMLName xml.Name
			Value   string `xml:",chardata"`
		} `xml:",any"`
	} `xml:"properties"`
	Plugins []struct {
		Artifact string `xml:"artifactId"`
		Main     string `xml:"configuration>mainClass"`
	} `xml:"build>plugins>plugin"`
}

func (p discoveryPOM) declaredMain() string {
	props := make(map[string]string)
	for _, v := range p.Properties.Values {
		props[v.XMLName.Local] = strings.TrimSpace(v.Value)
	}
	name := props["start-class"]
	for _, plugin := range p.Plugins {
		if strings.TrimSpace(plugin.Artifact) == "spring-boot-maven-plugin" && strings.TrimSpace(plugin.Main) != "" {
			name = strings.TrimSpace(plugin.Main)
			break
		}
	}
	// shortcut: resolve one local property; use explicit config for inherited or profile-dependent values.
	if strings.HasPrefix(name, "${") && strings.HasSuffix(name, "}") {
		name = props[name[2:len(name)-1]]
	}
	return name
}

// Follow the reactor rather than treating every nested pom.xml (including
// examples and build outputs) as an application that Maven can run with -pl.
func discoverMaven(root string) ([]app, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	var apps []app
	seen := make(map[string]bool)
	modules := []string{"."}
	for len(modules) != 0 {
		module := modules[0]
		modules = modules[1:]
		dir, err := filepath.EvalSymlinks(filepath.Join(root, module))
		if err != nil {
			return nil, err
		}
		if rel, err := filepath.Rel(realRoot, dir); err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("Maven module %q outside workspace", module)
		}
		if seen[dir] {
			continue
		}
		seen[dir] = true
		file := filepath.Join(dir, "pom.xml")
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var pom discoveryPOM
		if err := xml.Unmarshal(b, &pom); err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}
		for _, child := range pom.Modules {
			child = filepath.FromSlash(strings.TrimSpace(child))
			path := filepath.Join(module, child)
			if filepath.Base(path) == "pom.xml" {
				path = filepath.Dir(path)
			}
			if child == "" || filepath.IsAbs(child) || !filepath.IsLocal(path) {
				return nil, fmt.Errorf("invalid module %q in %s", child, file)
			}
			modules = append(modules, path)
		}
		if strings.TrimSpace(pom.Packaging) != "pom" {
			found, err := discoverModule(root, module, pom.declaredMain())
			if err != nil {
				return nil, err
			}
			apps = append(apps, found...)
		}
	}
	return apps, nil
}

var springBoot = regexp.MustCompile(`@(?:org\.springframework\.boot\.(?:autoconfigure\.)?)?` +
	`(?:SpringBootApplication|SpringBootConfiguration|EnableAutoConfiguration)\b|` +
	`\bSpringApplication\s*\.\s*run\s*\(|\bnew\s+SpringApplication(?:Builder)?\s*\(|\brunApplication\s*<`)

func discoverModule(root, module, declared string) ([]app, error) {
	if !filepath.IsLocal(module) || strings.ContainsAny(module, "\t\r\n\x00") {
		return nil, fmt.Errorf("invalid application module %q", module)
	}
	dir := filepath.Join(root, module)
	var apps []app
	seen := make(map[string]bool)
	add := func(name, source string) {
		if !seen[name] {
			seen[name] = true
			id := filepath.ToSlash(module) + ":" + name
			apps = append(apps, app{ID: id, Module: module, MainClass: name, MainSource: source})
		}
	}
	for _, lang := range []string{"java", "kotlin"} {
		base := filepath.Join(dir, "src", "main", lang)
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == base && errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if !d.Type().IsRegular() || !isSource(path) {
				return nil
			}
			code, err := readSource(path)
			if err != nil {
				return err
			}
			for _, name := range discoverSourceMains(path, code, declared) {
				if declared == "" || declared == name {
					rel, err := filepath.Rel(dir, path)
					if err != nil {
						return err
					}
					add(name, rel)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if declared != "" && len(apps) == 0 {
		add(declared, "")
	}
	return apps, nil
}

// A Java source file can declare several unrelated top-level classes. A
// Spring marker in one declaration does not make the other classes Boot apps.
func discoverSourceMains(path, code, declared string) []string {
	if declared == "" {
		if strings.EqualFold(filepath.Ext(path), ".java") {
			return javaEntries(code, false, true)
		}
		if !springBoot.MatchString(code) {
			return nil
		}
	}
	return mainClasses(path, code)
}
