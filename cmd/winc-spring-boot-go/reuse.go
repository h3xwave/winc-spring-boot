package main

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type reuseCache struct {
	file, root, inputs         string
	modules, roots, traceRoots []string
	before                     map[string]string
	activationUnsupported      bool
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

func openReuseCache(workspace string, resolvedTools tools, a app) (reuseCache, error) {
	var c reuseCache
	root, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return c, err
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return c, err
	}
	dir := filepath.Join(base, "winc-spring-boot-go")
	if !filepath.IsAbs(dir) || within(root, dir) || within(workspace, dir) {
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
	c.inputs, err = c.buildInputs(resolvedTools, a, &c.modules)
	return c, err
}

// Keep content checks for build definitions and source files. Large external
// artifacts and the Java executable use stat data rather than streaming bytes.
func stamp(h hash.Hash, path string, st fs.FileInfo) {
	fmt.Fprintf(h, "%q %d %d\n", path, st.Size(), st.ModTime().UnixNano())
}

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

func (c *reuseCache) buildInputs(resolvedTools tools, a app, modules *[]string) (string, error) {
	h := sha256.New()
	c.activationUnsupported = false
	fmt.Fprintf(h, "v4 %q\n", []string{c.root, a.ID, a.Module, a.MainClass, a.MainSource, resolvedTools.java, resolvedTools.javaHome, resolvedTools.mavenHome, resolvedTools.classworlds, resolvedTools.wrapper})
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
	java, err := os.Stat(resolvedTools.java)
	if err != nil {
		return "", err
	}
	stamp(h, resolvedTools.java, java)
	configs := []string{filepath.Join(home, ".m2", "settings.xml"), filepath.Join(home, ".m2", "toolchains.xml")}
	if a.MainSource != "" && !strings.HasPrefix(filepath.ToSlash(a.MainSource), "src/main/") {
		configs = append(configs, filepath.Join(c.root, a.Module, a.MainSource))
	}
	if resolvedTools.mavenHome != "" {
		configs = append(configs, resolvedTools.classworlds, filepath.Join(resolvedTools.mavenHome, "bin", "m2.conf"),
			filepath.Join(resolvedTools.mavenHome, "conf", "settings.xml"), filepath.Join(resolvedTools.mavenHome, "conf", "toolchains.xml"))
	}
	for _, path := range configs {
		if err := hashFile(h, path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		} else if err == nil && filepath.Base(path) == "settings.xml" {
			c.profileInputs(h, path, false)
		}
	}
	// Watch reactor definitions, not every module's source tree. Source roots
	// are selected using the effective model and actual classpath below.
	err = filepath.WalkDir(c.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "target", ".git", ".hg", ".idea", "node_modules", ".gradle", "src":
				if path != c.root {
					return fs.SkipDir
				}
			}
			return nil
		}
		rel := filepath.ToSlash(path[len(c.root):])
		if modules != nil && d.Name() == "pom.xml" {
			*modules = append(*modules, filepath.Dir(path))
		}
		if d.Name() == "pom.xml" {
			c.profileInputs(h, path, true)
		}
		if d.Name() == "pom.xml" ||
			strings.HasPrefix(rel, "/.mvn/") || rel == "/mvnw" || rel == "/mvnw.cmd" {
			return hashFile(h, path)
		}
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

// Fingerprint only profile inputs Maven can read outside the CLI options.
// Values go to the digest, not the cache payload or diagnostics.
func (c *reuseCache) profileInputs(h hash.Hash, path string, localPOM bool) {
	if localPOM {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || !within(c.root, resolved) {
			c.activationUnsupported = true
			return
		}
	}
	var model struct {
		Profiles []struct {
			Property string `xml:"activation>property>name"`
			Exists   string `xml:"activation>file>exists"`
			Missing  string `xml:"activation>file>missing"`
		} `xml:"profiles>profile"`
	}
	b, err := os.ReadFile(path)
	if err != nil || xml.Unmarshal(b, &model) != nil {
		c.activationUnsupported = true
		return
	}
	for _, profile := range model.Profiles {
		name := strings.TrimPrefix(strings.TrimSpace(profile.Property), "!")
		if strings.Contains(name, "${") {
			c.activationUnsupported = true
		}
		if strings.HasPrefix(name, "env.") {
			name = strings.TrimPrefix(name, "env.")
			if runtime.GOOS == "windows" {
				name = strings.ToUpper(name)
			}
			value, present := os.LookupEnv(name)
			fmt.Fprintf(h, "profile env %q %t %q\n", name, present, value)
		}
		for _, raw := range []string{profile.Exists, profile.Missing} {
			probe := strings.TrimSpace(raw)
			if probe == "" {
				continue
			}
			// Support literal, workspace-local POM paths; interpolated or
			// external probes are not safe to infer without Maven.
			if !localPOM || strings.Contains(probe, "${") || !filepath.IsLocal(probe) {
				c.activationUnsupported = true
				continue
			}
			probe = filepath.Join(filepath.Dir(path), probe)
			resolved, err := filepath.EvalSymlinks(probe)
			switch {
			case err == nil && within(c.root, resolved):
				fmt.Fprintf(h, "profile file %q present\n", probe)
			case errors.Is(err, fs.ErrNotExist):
				fmt.Fprintf(h, "profile file %q absent\n", probe)
			default:
				c.activationUnsupported = true
			}
		}
	}
}

// Only the launch module has an effective model. Avoid assuming default inputs
// for a reactor dependency with a custom build (including profile overrides).
func (c reuseCache) siblingInputs(module string) (string, error) {
	seen := make(map[string]bool)
	for path := filepath.Join(module, "pom.xml"); within(c.root, path); {
		if seen[path] {
			return "", errors.New("cyclic parent POM")
		}
		seen[path] = true
		b, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		var pom struct {
			effectiveProject
			Profiles []effectiveProject `xml:"profiles>profile"`
			Parent   *struct {
				Relative *string `xml:"relativePath"`
			} `xml:"parent"`
		}
		if err := xml.Unmarshal(b, &pom); err != nil {
			return "", err
		}
		for _, model := range append(pom.Profiles, pom.effectiveProject) {
			if model.Source != "" || len(model.Resources) != 0 {
				return "", errors.New("cannot verify custom dependency source roots")
			}
		}
		if pom.Parent == nil {
			break
		}
		rel := "../pom.xml"
		if pom.Parent.Relative != nil {
			rel = strings.TrimSpace(*pom.Parent.Relative)
			if rel == "" {
				break
			}
		}
		path = filepath.Join(filepath.Dir(path), rel)
		if st, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			break // external parents are not tracked
		} else if err == nil && st.IsDir() {
			path = filepath.Join(path, "pom.xml")
		}
	}
	return filepath.Join(module, "src", "main"), nil
}

// Maven only exposes the resolved reactor classpath after compilation. Take a
// metadata inventory for potential dependencies, but never read their contents
// unless they occur on that classpath. Reuse needs no pre-compile inventory.
func (c *reuseCache) beforeCompile(a app, roots ...string) error {
	c.before = make(map[string]string)
	module := filepath.Join(c.root, a.Module)
	for _, sibling := range c.modules {
		if sibling != module {
			dir := filepath.Join(sibling, "src", "main")
			if digest, err := c.sourceDigest(dir, false); err == nil {
				c.before[dir] = digest
			}
		}
	}
	standard := filepath.Join(module, "src", "main")
	c.roots = []string{standard}
	c.traceRoots = nil
	for _, dir := range roots {
		if dir == "" {
			continue
		}
		c.traceRoots = append(c.traceRoots, filepath.Clean(dir))
		if !within(standard, dir) {
			c.roots = append(c.roots, filepath.Clean(dir))
		}
	}
	if len(c.traceRoots) == 0 {
		c.traceRoots = c.roots
	}
	for _, dir := range c.roots {
		digest, err := c.sourceDigest(dir, true)
		if err != nil {
			return err
		}
		c.before[dir] = digest
	}
	return nil
}

func (c reuseCache) sourceDigest(dir string, content bool) (string, error) {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) || dir == c.root || !within(c.root, dir) {
		return "", errors.New("unbounded source or resource directory")
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "absent", nil
	}
	if err != nil || resolved != dir {
		return "", errors.New("cannot verify linked inputs")
	}
	h := sha256.New()
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		st, err := d.Info()
		if err != nil || !st.Mode().IsRegular() {
			return errors.New("source unavailable or non-regular")
		}
		if content {
			return hashFile(h, path)
		}
		stamp(h, path, st)
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func (c reuseCache) outputs(a app, cp string) (string, error) {
	h := sha256.New()
	for _, dir := range c.roots {
		digest, err := c.sourceDigest(dir, true)
		if err != nil || c.before != nil && c.before[dir] != digest {
			return "", errors.New("source or resource tree changed during compilation")
		}
		fmt.Fprintf(h, "%q %s\n", dir, digest)
	}
	paths := filepath.SplitList(cp)
	if len(paths) == 0 || strings.ContainsAny(cp, "\r\n\x00") {
		return "", errors.New("invalid classpath")
	}
	for i, path := range paths {
		if !filepath.IsAbs(path) {
			return "", errors.New("relative classpath entry")
		}
		st, err := os.Stat(path)
		if i > 0 && err == nil && st.Mode().IsRegular() && !within(c.root, path) && strings.EqualFold(filepath.Ext(path), ".jar") {
			stamp(h, path, st)
			continue
		}
		if i > 0 && (errors.Is(err, fs.ErrNotExist) || err == nil && st.IsDir()) {
			module, resolveErr := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(path)))
			if resolveErr != nil || !within(c.root, module) || filepath.Base(filepath.Dir(path)) != "target" {
				return "", errors.New("cannot locate dependency module")
			}
			src, srcErr := c.siblingInputs(module)
			if srcErr != nil {
				return "", srcErr
			}
			if c.before != nil {
				if digest, err := c.sourceDigest(src, false); err != nil || c.before[src] != digest {
					return "", errors.New("dependency inputs changed during compilation")
				}
			}
			digest, err := c.sourceDigest(src, true)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(h, "%q %s\n", src, digest)
		}
		if i == 0 {
			main := filepath.Join(path, strings.ReplaceAll(a.MainClass, ".", string(filepath.Separator))+".class")
			if st, err := os.Stat(main); err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
				return "", errors.New("missing main class")
			}
		} else if errors.Is(err, fs.ErrNotExist) && filepath.Base(path) == "classes" && filepath.Base(filepath.Dir(path)) == "target" {
			// An empty reactor dependency can legitimately have no target/classes.
			fmt.Fprintf(h, "missing %q\n", path)
			continue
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

// Verify the payload before opening any paths. Never persist the Maven model.
func (c reuseCache) checksum(payload string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.inputs+payload)))
}

func (c reuseCache) load(a app) (string, error) {
	if c.activationUnsupported {
		return "", errors.New("cannot verify Maven profile activation")
	}
	if st, err := os.Lstat(c.file); err != nil || !st.Mode().IsRegular() || st.Size() > 16<<20 {
		return "", errors.New("missing or invalid classpath cache")
	}
	b, err := os.ReadFile(c.file)
	if err != nil {
		return "", err
	}
	check, payload, ok := strings.Cut(string(b), "\n")
	want, rest, found := strings.Cut(payload, "\n")
	encoded, cp, split := strings.Cut(rest, "\n")
	if !ok || !found || !split || check != c.checksum(payload) || json.Unmarshal([]byte(encoded), &c.roots) != nil || len(c.roots) == 0 {
		return "", errors.New("stale or damaged classpath cache")
	}
	c.before = nil
	got, err := c.outputs(a, cp)
	if err != nil || got != want {
		return "", errors.New("stale build output")
	}
	return cp, nil
}

func (c reuseCache) save(resolvedTools tools, a app, cp string) error {
	inputs, err := c.buildInputs(resolvedTools, a, nil)
	if c.activationUnsupported {
		return errors.New("cannot verify Maven profile activation")
	}
	if c.before == nil || err != nil || inputs != c.inputs {
		return errors.New("build inputs changed during compilation")
	}
	outputs, err := c.outputs(a, cp)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(c.roots)
	if err != nil {
		return err
	}
	payload := outputs + "\n" + string(encoded) + "\n" + cp
	return writeCache(c.file, c.checksum(payload)+"\n"+payload)
}

func writeCache(path, data string) error {
	f, err := os.CreateTemp(filepath.Dir(path), "build-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(data)
	if closeErr := f.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

var errBuildInputsChanged = errors.New("source or resource inputs changed during build; run Maven clean separately, then run again")

type sourceRecord struct {
	Output string
	Roots  map[string][]string
}

func (c reuseCache) sourceNames(dir string) ([]string, error) {
	resolved, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) && dir != c.root && within(c.root, dir) {
		return nil, nil
	}
	if err != nil || resolved != dir || dir == c.root || !within(c.root, dir) {
		return nil, errors.New("cannot verify source directory")
	}
	var names []string
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		names = append(names, path)
		return nil
	})
	return names, err
}

func (c reuseCache) guardDeletedSources() error {
	path := c.file + ".sources"
	recover := func() error {
		return fmt.Errorf("cannot read the previous Maven source inventory; run Maven clean separately, then remove only the invalid inventory %q and run again", path)
	}
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > 16<<20 {
		return recover()
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return recover()
	}
	var records []sourceRecord
	if err := json.Unmarshal(b, &records); err != nil {
		return recover()
	}
	for _, record := range records {
		output, err := filepath.EvalSymlinks(record.Output)
		if errors.Is(err, fs.ErrNotExist) {
			continue // Maven clean or manual removal cleared the old output.
		}
		if err != nil || output != record.Output || output == c.root || !within(c.root, output) {
			return errors.New("cannot verify the previous Maven output directory")
		}
		entries, err := os.ReadDir(output)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			continue
		}
		for root, old := range record.Roots {
			names, err := c.sourceNames(root)
			if err != nil {
				return err
			}
			present := make(map[string]bool, len(names))
			for _, name := range names {
				present[name] = true
			}
			for _, name := range old {
				if !present[name] {
					return errors.New("a source or resource was removed and the previous Maven output still exists; run Maven clean separately, then run again")
				}
			}
		}
	}
	return nil
}

func (c reuseCache) recordSources(cp string) error {
	var records []sourceRecord
	for i, output := range filepath.SplitList(cp) {
		if !within(c.root, output) || output == c.root {
			continue
		}
		dirs := c.traceRoots
		if i > 0 {
			if filepath.Base(filepath.Dir(output)) != "target" || filepath.Base(output) != "classes" {
				continue
			}
			src, err := c.siblingInputs(filepath.Dir(filepath.Dir(output)))
			if err != nil {
				continue // Not a supported reactor input layout.
			}
			dirs = []string{src}
		}
		record := sourceRecord{Output: filepath.Clean(output), Roots: make(map[string][]string)}
		for _, dir := range dirs {
			names, err := c.sourceNames(dir)
			if err != nil {
				return err
			}
			digestPath := dir
			if i == 0 && within(c.roots[0], dir) {
				digestPath = c.roots[0]
			}
			digest, err := c.sourceDigest(digestPath, i == 0)
			if err != nil || c.before[digestPath] != digest {
				return errBuildInputsChanged
			}
			record.Roots[dir] = names
		}
		records = append(records, record)
	}
	data, err := json.Marshal(records)
	if err != nil {
		return err
	}
	if len(data) > 16<<20 {
		return errors.New("source inventory is too large to verify")
	}
	return writeCache(c.file+".sources", string(data))
}
