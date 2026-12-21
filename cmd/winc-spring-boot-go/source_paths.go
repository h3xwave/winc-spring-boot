package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var kotlinRoots = []string{"src/main/kotlin", "src/main/java"}

func (a app) sourcePaths() []string {
	name := strings.ReplaceAll(a.MainClass, ".", "/")
	paths := []string{filepath.FromSlash("src/main/java/" + name + ".java")}
	for _, root := range kotlinRoots {
		paths = append(paths, filepath.Join(root, name+".kt"))
		if stem, ok := strings.CutSuffix(name, "Kt"); ok {
			paths = append(paths, filepath.Join(root, stem+".kt"))
			// Kotlin uppercases an initial ASCII lowercase letter for file facades.
			i := strings.LastIndexByte(stem, '/') + 1
			if i < len(stem) && stem[i] >= 'A' && stem[i] <= 'Z' {
				lower := stem[:i] + strings.ToLower(stem[i:i+1]) + stem[i+1:]
				paths = append(paths, filepath.Join(root, lower+".kt"))
			}
		}
	}
	return paths
}

var (
	facadeName = regexp.MustCompile(`(?m)^\s*@file:\s*(?:kotlin\.jvm\.)?JvmName\s*\(\s*"([\pL_$][\pL\pN_$]*)"\s*\)`)
	kotlinPkg  = regexp.MustCompile(`(?m)^\s*package\s+([\pL\pN_$.]+)`)
	kotlinMain = regexp.MustCompile(`\bfun\s+main\s*\(|[{}]`)
	ignored    = regexp.MustCompile(`(?s)(` + facadeName.String() + `)|/\*.*?\*/|//[^\r\n]*|""".*?"""|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)
)

func activeFacade(module, file string) (string, error) {
	if !strings.EqualFold(filepath.Ext(file), ".kt") {
		return "", nil
	}
	for _, root := range kotlinRoots {
		if rel, err := filepath.Rel(filepath.Join(module, root), file); err != nil || !filepath.IsLocal(rel) {
			continue
		}
		data, err := os.ReadFile(file)
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		// Only a real top-level main belongs to a file facade. Examples in
		// documentation and methods inside a class must not override the path.
		code := ignored.ReplaceAllString(string(data), " $1 ")
		name := facadeName.FindStringSubmatch(code)
		if name == nil {
			return "", nil
		}
		depth := 0
		for _, token := range kotlinMain.FindAllString(code, -1) {
			switch token {
			case "{":
				depth++
			case "}":
				depth--
			default:
				if depth == 0 {
					if pkg := kotlinPkg.FindStringSubmatch(code); pkg != nil {
						return pkg[1] + "." + name[1], nil
					}
					return name[1], nil
				}
			}
		}
	}
	return "", nil
}

func matchActiveSource(module, file string, matches []app) ([]app, error) {
	name, err := activeFacade(module, file)
	if err != nil {
		return nil, err
	}
	var exact []app
	for _, a := range matches {
		if name != "" {
			if a.MainClass == name {
				exact = append(exact, a)
			}
			continue
		}
		for _, path := range a.sourcePaths() {
			// Rel respects platform path casing without folding Java identifiers.
			if rel, err := filepath.Rel(filepath.Join(module, path), file); err == nil && rel == "." {
				exact = append(exact, a)
				break
			}
		}
	}
	if len(exact) == 0 && name != "" {
		return nil, fmt.Errorf("active Kotlin main %s is not configured; choose an application explicitly", name)
	}
	return exact, nil
}
