package main

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	b, err := os.ReadFile(file)
	if err != nil {
		return "", "", "", err
	}
	name := strings.TrimSuffix(filepath.Base(file), ".java")
	if m := pkgName.FindStringSubmatch(javaIgnored.ReplaceAllString(string(b), " ")); m != nil {
		name = m[1] + "." + name
	}
	if !className.MatchString(name) {
		return "", "", "", fmt.Errorf("not a Java test class name: %q", name)
	}
	return root, module, name, nil
}

func runCurrentTest(ctx context.Context, root, file string, out, stderr io.Writer) error {
	root, module, name, err := currentTest(root, file)
	if err != nil {
		return err
	}
	t, err := binaries(root)
	if err != nil {
		return err
	}
	m, err := newMaven(t, root, out, stderr)
	if err != nil {
		return err
	}
	args := []string{"-Dtest=" + name, "-DskipTests=false", "-Dmaven.test.skip=false"}
	if module == "." {
		// A root aggregation build should not run unrelated modules' tests.
		return m.command(ctx, append(args, "-N", "test")...)
	}
	// Build current reactor dependencies without installing them in ~/.m2;
	// a dependency module need not contain the requested class. Check the
	// selected module's report so a green upstream build alone is not a pass.
	report := filepath.Join(root, module, "target", "surefire-reports", "TEST-"+name+".xml")
	before, err := os.Stat(report)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	args = append(args, "-pl", "./"+filepath.ToSlash(module), "-am", "-Dsurefire.failIfNoSpecifiedTests=false", "test")
	if err := m.command(ctx, args...); err != nil {
		return err
	}
	after, err := os.Stat(report)
	if err != nil || !after.Mode().IsRegular() || (before != nil && os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())) {
		return fmt.Errorf("Maven finished but no fresh Surefire report for %s was found at %s; check the selected class and XML report settings", name, report)
	}
	return nil
}
