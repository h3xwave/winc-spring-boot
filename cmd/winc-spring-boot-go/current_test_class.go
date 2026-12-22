package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The menu is also useful in a library module without a discoverable Boot main.
// Maven/Surefire supports a fully qualified class selector; do not accept a
// glob, guess by bare basename, or run every test when no source is selected.
func currentTest(root, file string) (string, string, string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", "", "", err
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", "", err
	}
	file, err = filepath.EvalSymlinks(file)
	if err != nil {
		return "", "", "", err
	}
	if st, err := os.Stat(filepath.Join(root, "pom.xml")); err != nil || !st.Mode().IsRegular() {
		return "", "", "", errors.New("run current test class requires a Maven workspace")
	}
	module, ok := (project{Root: root}).containingModule(file)
	src := filepath.Join(root, module, "src", "test", "java")
	rel, err := filepath.Rel(src, file)
	if !ok || err != nil || !filepath.IsLocal(rel) || filepath.Ext(file) != ".java" {
		return "", "", "", errors.New("select a saved Java test under a Maven module's src/test/java")
	}
	name, err := testClassName(file)
	return root, module, name, err
}

func testClassName(file string) (string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	name := strings.TrimSuffix(filepath.Base(file), ".java")
	if m := pkgName.FindStringSubmatch(javaIgnored.ReplaceAllString(string(b), " ")); m != nil {
		name = m[1] + "." + name
	}
	if !className.MatchString(name) {
		return "", fmt.Errorf("not a Java test class name: %q", name)
	}
	return name, nil
}

// Surefire -Dtest applies to every -am module. Avoid executing another
// module's tests by accident: detect a second matching source in conventional
// Maven test trees before dispatch. Only a colliding filename is opened.
func otherTestModules(root, selected, name string) ([]string, error) {
	var result []string
	simple := name[strings.LastIndexByte(name, '.')+1:] + ".java"
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "src", "target", "build", ".git", ".hg", ".gradle", ".idea", "node_modules":
				if path != root {
					return fs.SkipDir
				}
			}
		} else if d.Name() == "pom.xml" && !samePath(filepath.Dir(path), selected) {
			module := filepath.Dir(path)
			base := filepath.Join(module, "src", "test", "java")
			return filepath.WalkDir(base, func(f string, e fs.DirEntry, err error) error {
				if f == base && errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				if err != nil {
					return err
				}
				if !e.Type().IsRegular() || e.Name() != simple {
					return nil
				}
				n, err := testClassName(f)
				if err == nil && n == name {
					result = append(result, module)
					return fs.SkipAll
				}
				return err
			})
		}
		return nil
	})
	return result, err
}

// Tests need build settings, not the app's runtime secrets or JDWP options.
func testBuildSettings(root, module string) (app, error) {
	if _, err := os.Lstat(filepath.Join(root, configFile)); errors.Is(err, fs.ErrNotExist) {
		return app{}, nil
	} else if err != nil {
		return app{}, err
	}
	p, err := readProject(root)
	if err != nil {
		return app{}, err
	}
	var only *app
	n := 0
	for i := range p.Apps {
		a := &p.Apps[i]
		if !samePath(filepath.Join(root, a.Module), filepath.Join(root, module)) {
			continue
		}
		if a.ID == p.DefaultApp {
			return *a, nil
		}
		n++
		only = a
	}
	if n == 1 {
		return *only, nil
	}
	home := p.JavaHome
	if home != "" && !filepath.IsAbs(home) {
		home = filepath.Join(root, home)
	}
	return app{JavaHome: home, maven: p.Maven}, nil
}

func runCurrentTest(ctx context.Context, root, file string, out, stderr io.Writer) error {
	root, module, name, err := currentTest(root, file)
	if err != nil {
		return err
	}
	build, err := testBuildSettings(root, module)
	if err != nil {
		return err
	}
	t, err := binariesWithJava(root, build.JavaHome)
	if err != nil {
		return err
	}
	m, err := newMaven(t, root, out, stderr)
	if err != nil {
		return err
	}
	m.settings = build.maven
	args := []string{"-Dtest=" + name, "-DskipTests=false", "-Dmaven.test.skip=false"}
	if len(build.MavenProfiles) != 0 {
		args = append(args, "-P", strings.Join(build.MavenProfiles, ","))
	}
	if module == "." {
		// A root aggregation build should not run unrelated modules' tests.
		args = append(args, "-N")
	} else {
		args = append(args, "-pl", "./"+filepath.ToSlash(module), "-am", "-Dsurefire.failIfNoSpecifiedTests=false")
		others, err := otherTestModules(root, filepath.Join(root, module), name)
		if err != nil {
			return err
		}
		if len(others) != 0 {
			return fmt.Errorf("ambiguous Maven test %s also exists in %s; no tests were started", name, strings.Join(others, ", "))
		}
	}
	// Build current reactor dependencies without installing them in ~/.m2;
	// a dependency module need not contain the requested class. Check the
	// selected module's report so a green upstream build alone is not a pass.
	report := filepath.Join(root, module, "target", "surefire-reports", "TEST-"+name+".xml")
	before, err := os.Stat(report)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	args = append(args, "test")
	if err := m.command(ctx, args...); err != nil {
		return err
	}
	after, err := os.Stat(report)
	if err != nil || !after.Mode().IsRegular() || (before != nil && os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())) {
		return fmt.Errorf("Maven finished but no fresh Surefire report for %s was found at %s; check the selected class and XML report settings", name, report)
	}
	return nil
}
