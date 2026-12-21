package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var kotlinRoots = []string{"src/main/kotlin", "src/main/java"}

func (a app) sourcePaths() []string {
	if a.MainSource != "" {
		return []string{a.MainSource}
	}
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

func activeKotlinMains(module, file string) ([]string, error) {
	if !strings.EqualFold(filepath.Ext(file), ".kt") {
		return nil, nil
	}
	for _, root := range kotlinRoots {
		if rel, err := filepath.Rel(filepath.Join(module, root), file); err != nil || !filepath.IsLocal(rel) {
			continue
		}
		code, err := readSource(file)
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if runtime.GOOS == "windows" {
			// The facade name depends on the actual casing, not the editor's path.
			file, err = filepath.EvalSymlinks(file)
			if err != nil {
				return nil, err
			}
		}
		return mainClasses(file, code), nil
	}
	return nil, nil
}

func matchActiveSource(module, file string, matches []app) ([]app, error) {
	names, err := activeKotlinMains(module, file)
	if err != nil {
		return nil, err
	}
	var exact []app
	for _, a := range matches {
		if len(names) != 0 {
			if !slices.Contains(names, a.MainClass) {
				continue
			}
			if a.MainSource == "" {
				exact = append(exact, a)
				continue
			}
		}
		for _, path := range a.sourcePaths() {
			// Rel respects platform path casing without folding Java identifiers.
			if rel, err := filepath.Rel(filepath.Join(module, path), file); err == nil && rel == "." {
				exact = append(exact, a)
				break
			}
		}
	}
	if len(exact) == 0 && len(names) != 0 {
		return nil, fmt.Errorf("active Kotlin main %s is not configured; choose an application explicitly", strings.Join(names, ", "))
	}
	return exact, nil
}
