package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type reuseCache struct {
	file, root, inputs string
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

func (m maven) reuseCache(a app) (reuseCache, error) {
	var c reuseCache
	root, err := filepath.EvalSymlinks(m.root)
	if err != nil {
		return c, err
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return c, err
	}
	dir := filepath.Join(base, "winc-spring-boot-go")
	if !filepath.IsAbs(dir) || within(root, dir) || within(m.root, dir) {
		return c, errors.New("expected a user cache outside the workspace")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return c, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil || within(root, dir) {
		return c, errors.New("untrusted user cache directory")
	}
	key := sha256.Sum256([]byte(root + "\x00" + a.ID))
	c.file = filepath.Join(dir, fmt.Sprintf("%x.cp", key))
	c.root = root
	c.inputs, err = c.buildInputs(m, a)
	return c, err
}

// Frame each file so that neither path boundaries nor same-size edits are lost.
func hashFile(h hash.Hash, path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("expected a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintf(h, "%q %d\n", path, st.Size())
	n, err := io.Copy(h, f)
	if err == nil && n != st.Size() {
		return errors.New("file changed during validation")
	}
	return err
}

func (c reuseCache) buildInputs(m maven, a app) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "v1 %q\n", []string{c.root, a.ID, a.Module, a.MainClass, a.MainSource, m.java, m.javaHome, m.mavenHome, m.classworlds, m.wrapper})
	fmt.Fprintf(h, "%q\n", a.MavenProfiles)
	for _, key := range []string{"MAVEN_ARGS", "MAVEN_OPTS", "JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS"} {
		fmt.Fprintf(h, "%q\n", os.Getenv(key))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if within(c.root, home) {
		return "", errors.New("refusing to scan a user home as a Maven workspace")
	}
	configs := []string{m.java, filepath.Join(home, ".m2", "settings.xml"), filepath.Join(home, ".m2", "toolchains.xml")}
	if a.MainSource != "" && !strings.HasPrefix(filepath.ToSlash(a.MainSource), "src/main/") {
		configs = append(configs, filepath.Join(c.root, a.Module, a.MainSource))
	}
	if m.mavenHome != "" {
		configs = append(configs, m.classworlds, filepath.Join(m.mavenHome, "bin", "m2.conf"),
			filepath.Join(m.mavenHome, "conf", "settings.xml"), filepath.Join(m.mavenHome, "conf", "toolchains.xml"))
	}
	for _, path := range configs {
		if err := hashFile(h, path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	// Include sibling reactor inputs as well as the selected module. Runtime
	// arguments in the launcher JSON deliberately do not affect the build.
	err = filepath.WalkDir(c.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "target", ".git", ".hg", ".idea", "node_modules", ".gradle":
				if path != c.root {
					return fs.SkipDir
				}
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if st, err := os.Stat(path); err != nil || st.IsDir() {
				return errors.New("cannot verify linked source trees")
			}
		}
		rel := filepath.ToSlash(path[len(c.root):])
		if d.Name() == "pom.xml" || strings.Contains(rel, "/src/main/") ||
			strings.HasPrefix(rel, "/.mvn/") || rel == "/mvnw" || rel == "/mvnw.cmd" {
			return hashFile(h, path)
		}
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func (c reuseCache) outputs(a app, cp string) (string, error) {
	h := sha256.New()
	paths := filepath.SplitList(cp)
	if len(paths) == 0 || strings.ContainsAny(cp, "\r\n\x00") {
		return "", errors.New("invalid classpath")
	}
	for i, path := range paths {
		if !filepath.IsAbs(path) {
			return "", errors.New("relative classpath entry")
		}
		st, err := os.Stat(path)
		if i == 0 {
			main := filepath.Join(path, strings.ReplaceAll(a.MainClass, ".", string(filepath.Separator))+".class")
			if st, err := os.Stat(main); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
				return "", errors.New("missing main class")
			}
		} else if errors.Is(err, fs.ErrNotExist) && filepath.Base(path) == "classes" && filepath.Base(filepath.Dir(path)) == "target" {
			// An empty reactor dependency can legitimately have no target/classes.
			module, resolveErr := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(path)))
			if resolveErr != nil || !within(c.root, module) {
				return "", errors.New("missing dependency outside workspace")
			}
			if pom, err := os.Stat(filepath.Join(module, "pom.xml")); err == nil && pom.Mode().IsRegular() {
				fmt.Fprintf(h, "missing %q\n", path)
				continue
			}
		}
		if err != nil {
			return "", err
		}
		if st.IsDir() {
			path, err = filepath.EvalSymlinks(path)
			if err != nil || path == c.root || !within(c.root, path) {
				return "", errors.New("expected a workspace output directory")
			}
		}
		err = filepath.WalkDir(path, func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			return hashFile(h, name)
		})
		if err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Check the payload before opening any paths from the cache. Only the classpath
// and digests are persisted, never arguments, environment or Maven settings.
func (c reuseCache) checksum(payload string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.inputs+payload)))
}

func (c reuseCache) load(a app) (string, error) {
	if st, err := os.Lstat(c.file); err != nil || !st.Mode().IsRegular() || st.Size() > 16<<20 {
		return "", errors.New("missing or invalid classpath cache")
	}
	b, err := os.ReadFile(c.file)
	if err != nil {
		return "", err
	}
	check, payload, ok := strings.Cut(string(b), "\n")
	want, cp, found := strings.Cut(payload, "\n")
	if !ok || !found || check != c.checksum(payload) {
		return "", errors.New("stale or damaged classpath cache")
	}
	got, err := c.outputs(a, cp)
	if err != nil || got != want {
		return "", errors.New("stale build output")
	}
	return cp, nil
}

func (c reuseCache) save(m maven, a app, cp string) error {
	inputs, err := c.buildInputs(m, a)
	if err != nil || inputs != c.inputs {
		return errors.New("build inputs changed during compilation")
	}
	outputs, err := c.outputs(a, cp)
	if err != nil {
		return err
	}
	payload := outputs + "\n" + cp
	f, err := os.CreateTemp(filepath.Dir(c.file), "build-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(c.checksum(payload) + "\n" + payload)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), c.file)
}
