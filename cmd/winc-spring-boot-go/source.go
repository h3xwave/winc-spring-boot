package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const identifier = `[\pL_$][\pL\pN\pM_$]*`
const qualifiedName = identifier + `(?:\.` + identifier + `)*`

var (
	className    = regexp.MustCompile(`^` + qualifiedName + `$`)
	pkgName      = regexp.MustCompile(`\bpackage\s+(` + qualifiedName + `)`)
	javaIgnored  = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\r\n]*|""".*?"""|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)
	entryPattern = regexp.MustCompile(`\b(?:class|interface|enum|record|object)\s+(` + identifier + `)((?:\s*<[^;{}]*>)?\s+extends\s+)?|` +
		`\bstatic\b[^;{}]*?\bvoid\s+main\s*\(|` +
		`@(?:kotlin\.jvm\.)?JvmStatic\b|\bcompanion\s+object\b|\bfun\s+main\s*\(|[{}]`)
)

func isSource(path string) bool {
	return filepath.Ext(path) == ".java" || filepath.Ext(path) == ".kt"
}

func readSource(path string) (string, error) {
	b, err := os.ReadFile(path)
	// A configured Java subclass can inherit main without naming it here.
	if err != nil || (!bytes.Contains(b, []byte("main")) && !bytes.Contains(b, []byte("extends"))) {
		return "", err
	}
	if strings.EqualFold(filepath.Ext(path), ".kt") {
		return kotlinCode(string(b)), nil
	}
	return javaIgnored.ReplaceAllString(string(b), " "), nil
}

// shortcut: use a language parser if support expands beyond conventional
// top-level classes, Kotlin file facades and companion objects.
func mainClasses(path string, code string) []string {
	return entryClasses(path, code, false)
}

func entryClasses(path, code string, allowInherited bool) []string {
	var pkg, owner string
	if m := pkgName.FindStringSubmatch(code); m != nil {
		pkg = m[1] + "."
	}
	kotlin := filepath.Ext(path) == ".kt"
	var mains []string
	depth, jvmStatic, companion := 0, false, false
	for _, token := range entryPattern.FindAllStringSubmatch(code, -1) {
		switch {
		case token[0] == "{":
			depth++
		case token[0] == "}":
			depth--
			if depth <= 1 {
				companion, jvmStatic = false, false
			}
			if depth == 0 {
				owner = ""
			}
		case token[1] != "":
			if depth == 0 {
				owner = token[1]
				// Only a configured Java class may defer inherited main lookup to
				// the JVM. Extending a class is not enough for auto-discovery.
				if allowInherited && !kotlin && token[2] != "" && strings.HasPrefix(token[0], "class") {
					mains = append(mains, pkg+owner)
				}
			}
		case token[0][0] == '@':
			jvmStatic = true
		case strings.HasPrefix(token[0], "companion"):
			companion = depth == 1
		case kotlin && strings.HasPrefix(token[0], "fun"):
			if depth == 0 {
				stem := strings.TrimSuffix(filepath.Base(path), ".kt")
				if stem != "" && stem[0] >= 'a' && stem[0] <= 'z' {
					stem = strings.ToUpper(stem[:1]) + stem[1:]
				}
				name := stem + "Kt"
				if m := fileName.FindStringSubmatch(code); m != nil {
					name = m[1]
				}
				mains = append(mains, pkg+name)
			} else if jvmStatic && owner != "" && (depth == 1 || depth == 2 && companion) {
				mains = append(mains, pkg+owner)
			}
			jvmStatic = false
		case !kotlin && depth == 1 && owner != "":
			mains = append(mains, pkg+owner)
		}
	}
	return mains
}

// Check after compile so that generated sources exist. Incremental builds may
// leave the old .class behind even after the file, class or package is renamed.
func validateMainSource(module string, app app) error {
	for _, rel := range app.sourcePaths() {
		path := filepath.Join(module, rel)
		code, err := readSource(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read main source: %w", err)
		}
		if slices.Contains(entryClasses(path, code, true), app.MainClass) {
			return nil
		}
	}
	// @file:JvmName can give a facade a name unrelated to its filename. Search
	// just the two package directories, never an entire project or custom path.
	if app.MainSource == "" {
		pkg := filepath.Dir(strings.ReplaceAll(app.MainClass, ".", "/"))
		for _, root := range kotlinRoots {
			dir := filepath.Join(module, root, pkg)
			entries, err := os.ReadDir(dir)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			for _, entry := range entries {
				if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".kt" {
					continue
				}
				path := filepath.Join(dir, entry.Name())
				code, err := readSource(path)
				if err != nil {
					return err
				}
				if fileName.MatchString(code) && slices.Contains(mainClasses(path, code), app.MainClass) {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("no matching main source for %s in %s; check mainClass or set mainSource", app.MainClass, module)
}

// Check presence, not freshness: Maven may legitimately reuse existing bytecode.
func validateMainOutput(classes string, app app) error {
	path := filepath.Join(classes, strings.ReplaceAll(app.MainClass, ".", "/")+".class")
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("missing compiled main class %s: %s", app.MainClass, path)
	}
	return nil
}
