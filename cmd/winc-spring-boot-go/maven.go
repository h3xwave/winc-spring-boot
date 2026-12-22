package main

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	classpathGoal = "org.apache.maven.plugins:maven-dependency-plugin:3.7.0:build-classpath"
	outputGoal    = "org.apache.maven.plugins:maven-help-plugin:3.4.1:evaluate"
)

type tools struct {
	java, javaHome, mavenHome, classworlds string
	wrapper, mvnd                          string
	wrapperNeedsShell                      bool
}

func resolveJava(configured string) (tools, error) {
	javaName := "java"
	if runtime.GOOS == "windows" {
		javaName = "java.exe"
	}
	if configured == "" {
		configured = os.Getenv("JAVA_HOME")
	}
	t := tools{javaHome: configured}
	var err error
	if t.javaHome != "" {
		t.javaHome, err = filepath.Abs(t.javaHome)
		if err != nil {
			return t, err
		}
		t.java = filepath.Join(t.javaHome, "bin", javaName)
		if st, err := os.Stat(t.java); err != nil || !st.Mode().IsRegular() {
			return t, fmt.Errorf("JAVA_HOME does not contain %s: %s", javaName, t.javaHome)
		}
	} else if t.java, err = exec.LookPath(javaName); err != nil {
		return t, fmt.Errorf("install a JDK or set JAVA_HOME: %w", err)
	}
	return t, nil
}

func binaries(root string) (tools, error) { return binariesWithJava(root, "") }

func binariesWithJava(root, configured string) (tools, error) {
	t, err := resolveJava(configured)
	if err != nil {
		return t, err
	}
	mavenName, wrapperName := "mvn", "mvnw"
	if runtime.GOOS == "windows" {
		mavenName, wrapperName = "mvn.cmd", "mvnw.cmd"
	}
	// Opt in explicitly: installing mvnd never silently overrides a pinned wrapper.
	switch runner := os.Getenv("WINC_MAVEN_RUNNER"); runner {
	case "", "maven":
	case "mvnd":
		name := "mvnd"
		if runtime.GOOS == "windows" {
			name = "mvnd.exe"
		}
		t.mvnd, err = exec.LookPath(name)
		if err != nil {
			return t, fmt.Errorf("WINC_MAVEN_RUNNER=mvnd: install %s on PATH: %w", name, err)
		}
		return t, nil
	default:
		return t, fmt.Errorf("unknown WINC_MAVEN_RUNNER %q; use maven or mvnd", runner)
	}
	// Only an absent wrapper permits global Maven, not a broken symlink.
	wrapper := filepath.Join(root, wrapperName)
	if _, err := os.Lstat(wrapper); !errors.Is(err, fs.ErrNotExist) {
		st, err := os.Stat(wrapper)
		if err != nil {
			return t, fmt.Errorf("inspect Maven wrapper: %w", err)
		}
		if !st.Mode().IsRegular() {
			return t, fmt.Errorf("Maven wrapper is not a regular file: %s", wrapper)
		}
		t.wrapper = wrapper
		t.wrapperNeedsShell = st.Mode()&0o111 == 0
		return t, nil
	}
	t.mavenHome = os.Getenv("MAVEN_HOME")
	if t.mavenHome == "" {
		t.mavenHome = os.Getenv("M2_HOME")
	}
	if t.mavenHome == "" {
		mvn, err := exec.LookPath(mavenName)
		if err != nil {
			return t, errors.New("install Apache Maven 3 and set MAVEN_HOME (or add its bin directory to PATH)")
		}
		mvn, err = filepath.EvalSymlinks(mvn)
		if err != nil {
			return t, fmt.Errorf("resolve Maven path: %w", err)
		}
		t.mavenHome = filepath.Dir(filepath.Dir(mvn))
	}
	t.mavenHome, err = filepath.Abs(t.mavenHome)
	if err != nil {
		return t, err
	}
	// Homebrew installs its wrapper in bin/ but the distribution in libexec/.
	if _, err := os.Stat(filepath.Join(t.mavenHome, "boot")); errors.Is(err, fs.ErrNotExist) {
		if st, err := os.Stat(filepath.Join(t.mavenHome, "libexec", "boot")); err == nil && st.IsDir() {
			t.mavenHome = filepath.Join(t.mavenHome, "libexec")
		}
	}
	boot := filepath.Join(t.mavenHome, "boot")
	entries, err := os.ReadDir(boot)
	if err != nil {
		return t, fmt.Errorf("read Maven 3 installation boot folder: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "plexus-classworlds-") && strings.HasSuffix(e.Name(), ".jar") {
			if t.classworlds != "" {
				return t, fmt.Errorf("multiple Maven bootstrap JARs in %s", boot)
			}
			t.classworlds = filepath.Join(boot, e.Name())
		}
	}
	if t.classworlds == "" {
		return t, fmt.Errorf("MAVEN_HOME must point at an installed Maven 3 distribution: %s", t.mavenHome)
	}
	if _, err := os.Stat(filepath.Join(t.mavenHome, "bin", "m2.conf")); err != nil {
		return t, fmt.Errorf("Maven installation does not contain bin/m2.conf: %w", err)
	}
	return t, nil
}

type maven struct {
	tools
	root                string
	settings            *mavenSettings
	jvm, opts, extraEnv []string
	stdout              io.Writer
	stderr              io.Writer
}

func newMaven(t tools, root string, stdout, stderr io.Writer) (maven, error) {
	m := maven{tools: t, root: root, stdout: stdout, stderr: stderr}
	if t.wrapper != "" || t.mvnd != "" {
		return m, nil // The external launcher owns option parsing.
	}
	jvmFile := filepath.Join(root, ".mvn", "jvm.config")
	b, err := os.ReadFile(jvmFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return m, fmt.Errorf("read Maven JVM configuration: %w", err)
	}
	for _, input := range []string{string(b), os.Getenv("MAVEN_OPTS")} {
		args, err := optionWords(input)
		if err != nil {
			return m, fmt.Errorf("Maven JVM options: %w", err)
		}
		m.jvm = append(m.jvm, args...)
	}
	m.opts, err = optionWords(os.Getenv("MAVEN_ARGS"))
	if err != nil {
		return m, fmt.Errorf("MAVEN_ARGS: %w", err)
	}
	return m, nil
}

func commandProcessor() string {
	if path := os.Getenv("ComSpec"); filepath.IsAbs(path) && strings.EqualFold(filepath.Base(path), "cmd.exe") {
		return path
	}
	if root := os.Getenv("SystemRoot"); filepath.IsAbs(root) {
		return filepath.Join(root, "System32", "cmd.exe")
	}
	return ""
}

func (m maven) command(ctx context.Context, args ...string) error {
	if m.settings != nil && m.settings.Offline {
		args = append([]string{"--offline"}, args...)
	}
	args = append([]string{"-B", "-ntp"}, args...)
	env := append(m.environment(), m.extraEnv...)
	var cmd *exec.Cmd
	switch {
	case m.mvnd != "":
		cmd = exec.CommandContext(ctx, m.mvnd, args...)
	case m.wrapper == "":
		cmd = m.bootstrap(ctx, args)
	case runtime.GOOS == "windows":
		// cmd parses batch arguments again, splitting even on '=' and ','.
		// Keep the command fixed and quote each validated argument separately.
		const unsafe = "\x00\r\n\"&|<>^%!()"
		if strings.ContainsAny(m.root, unsafe) || strings.HasPrefix(m.root, `\\`) {
			return fmt.Errorf("unsupported mvnw.cmd workspace path: %q", m.root)
		}
		if strings.Contains(m.root, "'") {
			// cmd accepts apostrophes, but Maven's only-script 3.3.4 embeds the
			// wrapper's own path directly in single-quoted PowerShell source.
			script, err := os.ReadFile(m.wrapper)
			if err != nil {
				return err
			}
			text := strings.ToLower(string(script))
			if strings.Contains(text, `'%~dp0'`) || strings.Contains(text, `'%~f0'`) {
				return errors.New("mvnw.cmd embeds its path in single-quoted PowerShell code; use a workspace path without apostrophes")
			}
		}
		for _, arg := range args {
			if strings.ContainsAny(arg, unsafe) || strings.HasSuffix(arg, `\`) {
				return fmt.Errorf("unsupported mvnw.cmd argument: %q", arg)
			}
		}
		quoted := `"` + strings.Join(args, `" "`) + `"`
		if len(`.\mvnw.cmd `)+len(quoted) > 8191 { // cmd silently drops oversized environment variables.
			return errors.New("mvnw.cmd arguments exceed the cmd.exe command line limit")
		}
		processor := commandProcessor()
		if processor == "" {
			return errors.New("set ComSpec or SystemRoot to locate cmd.exe by absolute path")
		}
		env = append(env, "WINC_MAVEN_ARGS="+quoted)
		cmd = exec.CommandContext(ctx, processor, "/d", "/v:off", "/c", `.\mvnw.cmd`, "%WINC_MAVEN_ARGS%")
	case m.wrapperNeedsShell:
		cmd = exec.CommandContext(ctx, "/bin/sh", append([]string{m.wrapper}, args...)...)
	default:
		cmd = exec.CommandContext(ctx, m.wrapper, args...)
	}
	cmd.Dir, cmd.Stdout, cmd.Stderr = m.root, m.stdout, m.stderr
	cmd.Stdin, cmd.Env = os.Stdin, env
	err := runProcess(ctx, cmd)
	if err != nil && m.wrapper != "" {
		return fmt.Errorf("%s: %w", m.wrapper, err)
	}
	return err
}

// Use the installed Maven 3 distribution without executing its shell scripts.
func (m maven) bootstrap(ctx context.Context, args []string) *exec.Cmd {
	all := append([]string{}, m.jvm...)
	all = append(all, "-classpath", m.classworlds,
		"-Dclassworlds.conf="+filepath.Join(m.mavenHome, "bin", "m2.conf"),
		"-Dmaven.home="+m.mavenHome,
		"-Dlibrary.jansi.path="+filepath.Join(m.mavenHome, "lib", "jansi-native"),
		"-Dmaven.multiModuleProjectDirectory="+m.root,
		"org.codehaus.plexus.classworlds.launcher.Launcher")
	all = append(all, m.opts...)
	all = append(all, args...)
	return exec.CommandContext(ctx, m.java, all...)
}

func (t tools) environment() []string {
	env := os.Environ()
	if t.javaHome != "" {
		env = append(env, "JAVA_HOME="+t.javaHome)
	}
	if t.mavenHome != "" {
		env = append(env, "MAVEN_HOME="+t.mavenHome)
	}
	return env
}

// Read common argument-file quoting, without evaluating expansions or shell
// operators. The app's JSON args already arrive as individual arguments.
func optionWords(s string) ([]string, error) {
	var words []string
	var word strings.Builder
	var quote byte
	started := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' && i+1 < len(s) && s[i+1] == '"' {
				word.WriteByte('"')
				i++
			} else {
				word.WriteByte(c)
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote, started = c, true
		case ' ', '\t', '\r', '\n':
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteByte(c)
			started = true
		}
	}
	if quote != 0 {
		return nil, errors.New("unclosed quote")
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}

func launch(ctx context.Context, root string, app app, mode string, stdout, stderr io.Writer) error {
	module := filepath.Join(root, app.Module)
	if st, err := os.Stat(filepath.Join(module, "pom.xml")); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("application %q module has no pom.xml: %s", app.ID, module)
	}
	t, err := binariesWithJava(root, app.JavaHome)
	if err != nil {
		return err
	}
	m, err := newMaven(t, root, stdout, stderr)
	if err != nil {
		return err
	}
	m.settings = app.maven
	var build, profile []string
	if app.Module != "." {
		build = append(build, "-pl", "./"+filepath.ToSlash(app.Module), "-am")
	}
	if len(app.MavenProfiles) != 0 {
		profile = append(profile, "-P", strings.Join(app.MavenProfiles, ","))
	}
	build = append(build, profile...)
	if mode == "compile-reload" {
		// DevTools watches class directories in the already running application.
		return m.command(ctx, append(build, "compile")...)
	}
	runDir := app.WorkingDirectory
	if runDir == "" {
		runDir = module
	} else if !filepath.IsAbs(runDir) {
		runDir = filepath.Join(root, runDir)
	}
	if st, err := os.Stat(runDir); err != nil || !st.IsDir() {
		return fmt.Errorf("application working directory does not exist: %s", runDir)
	}
	temp, err := os.MkdirTemp("", "winc-spring-go-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)

	cache, cacheErr := openReuseCache(root, t, app)
	if mode == "reuse" {
		if cacheErr == nil {
			if cp, err := cache.load(app); errors.Is(err, errRemovedResource) {
				return fmt.Errorf("%w (or use normal Run to re-evaluate current Maven resources)", err)
			} else if err == nil {
				if err := validateMainSource(module, app); err != nil {
					return err
				}
				return runJava(ctx, t, app, runDir, temp, cp, stdout, stderr)
			}
		}
		return errors.New("no valid cached Maven build; use run to rebuild before reuse")
	}

	// Maven's reactor resolves the workspace dependencies when compile and the
	// classpath goal run together. Separate per-run files avoid reusing old JAR
	// lists or mixing exports from simultaneous calls.
	export := "." + filepath.Base(temp) + ".classpath"
	var model effectiveProject
	var runtimeCP []byte
	var observed bool
	if cacheErr == nil && m.supportsModelObserver() {
		if record, err := cache.readBuildRecord(); err == nil {
			// The previous record supplies root hints only; Maven still
			// compiles and exports the current model on every normal Run.
			observed = cache.beforeCompile(app, record.roots...) == nil
		}
	}
	if observed {
		model, runtimeCP, err = m.observedBuild(ctx, module, temp, export, profile, build)
		if err == nil {
			cacheErr = cache.confirmModelRoots(app, model.inputRoots())
		}
	} else {
		model, runtimeCP, err = m.separateBuild(ctx, module, temp, export, profile, build, func(model effectiveProject) {
			if cacheErr == nil {
				cacheErr = cache.beforeCompile(app, model.inputRoots()...)
			}
		})
	}
	// Release classpath exports before the application starts, even on error.
	cleanReactorExports(root, export)
	if err != nil {
		return err
	}
	classes, deps, err := model.classpath(runtimeCP)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(classes) {
		return fmt.Errorf("Maven did not return an absolute output directory: %q", classes)
	}
	if err := validateMainSource(module, app); err != nil {
		return err
	}
	if err := validateMainOutput(classes, app); err != nil {
		return err
	}
	cp := classes
	if deps != "" {
		cp += string(os.PathListSeparator) + deps
	}
	if cache.file != "" {
		records, err := cache.readResources()
		if err == nil {
			err = cache.recordResources(cp, model.Resources, records)
		}
		if errors.Is(err, errRemovedResource) {
			return err
		}
		if cacheErr == nil {
			cacheErr = err
		}
		if cacheErr == nil {
			cacheErr = cache.save(t, app, cp)
		}
	}
	if cacheErr != nil {
		fmt.Fprintf(stderr, "[Spring Boot] Fast restart unavailable: %v\n", cacheErr)
	}
	return runJava(ctx, t, app, runDir, temp, cp, stdout, stderr)
}

// effectiveModel reads the selected module with the same Maven profiles as
// the compile. The model is parsed and removed before starting the application.
func (m maven) effectiveModel(ctx context.Context, module, temp string, profiles []string) (effectiveProject, error) {
	var model effectiveProject
	outputFile := filepath.Join(temp, "project.xml")
	evaluate := []string{"-N"}
	if !samePath(m.root, module) {
		rel, err := filepath.Rel(m.root, module)
		if err != nil {
			return model, err
		}
		// Start at the same reactor root as compile; evaluate only this module.
		evaluate = []string{"-pl", "./" + filepath.ToSlash(rel)}
	}
	evaluate = append(evaluate, profiles...)
	evaluate = append(evaluate, m.settings.goal(outputGoal), "-Dexpression=project", "-Doutput="+outputFile)
	if err := m.command(ctx, evaluate...); err != nil {
		return model, m.settings.buildError("Maven project lookup", outputGoal, err)
	}
	defer os.Remove(outputFile)
	return readEffectiveModel(outputFile)
}

func readEffectiveModel(path string) (effectiveProject, error) {
	var model effectiveProject
	b, err := os.ReadFile(path)
	if err != nil {
		return model, fmt.Errorf("read Maven project: %w", err)
	}
	if err := xml.Unmarshal(b, &model); err != nil {
		return model, fmt.Errorf("parse Maven project: %w", err)
	}
	return model, nil
}

func (m maven) separateBuild(ctx context.Context, module, temp, export string, profile, build []string, before func(effectiveProject)) (effectiveProject, []byte, error) {
	start := time.Now()
	model, err := m.effectiveModel(ctx, module, temp, profile)
	if err != nil {
		return model, nil, err
	}
	modelElapsed := time.Since(start)
	if before != nil {
		before(model)
	}
	start = time.Now()
	cp, err := m.compileClasspath(ctx, module, export, build)
	if os.Getenv("WINC_MAVEN_TIMINGS") == "1" {
		fmt.Fprintf(m.stderr, "[Spring Boot] Maven model=%s compile+classpath=%s invocations=2\n", modelElapsed.Round(time.Millisecond), time.Since(start).Round(time.Millisecond))
	}
	return model, cp, err
}

func (m maven) compileClasspath(ctx context.Context, module, export string, build []string) ([]byte, error) {
	build = append(build, "compile", m.settings.goal(classpathGoal), "-DincludeScope=runtime",
		"-Dmdep.outputFile=target/"+export, "-Dmdep.regenerateFile=true", "-DoutputEncoding=UTF-8")
	if err := m.command(ctx, build...); err != nil {
		return nil, m.settings.buildError("Maven compile/classpath export", classpathGoal, err)
	}
	cp, err := os.ReadFile(filepath.Join(module, "target", export))
	if err != nil {
		return nil, fmt.Errorf("Maven did not export the selected module's classpath: %w", err)
	}
	return cp, nil
}

func runJava(ctx context.Context, t tools, app app, runDir, temp, cp string, stdout, stderr io.Writer) error {
	argv := append([]string{}, app.JVMArgs...)
	if runtime.GOOS == "windows" {
		argfile := filepath.Join(temp, "java-classpath.args")
		if err := writeClasspathArgfile(argfile, cp); err != nil {
			return fmt.Errorf("write Java classpath argument file: %w", err)
		}
		argv = append(argv, "@"+argfile)
	} else {
		argv = append(argv, "-classpath", cp)
	}
	argv = append(argv, app.MainClass)
	argv = append(argv, app.Args...)
	env := t.environment()
	for key, value := range app.Env {
		env = append(env, key+"="+value)
	}
	if len(app.Profiles) != 0 {
		env = append(env, "SPRING_PROFILES_ACTIVE="+strings.Join(app.Profiles, ","))
	}
	fmt.Fprintf(stdout, "[Spring Boot] %s | module: %s | main: %s\n", app.ID, filepath.ToSlash(app.Module), app.MainClass)
	cmd := exec.CommandContext(ctx, t.java, argv...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = runDir, env, stdout, stderr
	cmd.Stdin = os.Stdin
	if err := runProcess(ctx, cmd); err != nil {
		return fmt.Errorf("Java application exited: %w", err)
	}
	return nil
}

type mavenResource struct {
	Directory  string   `xml:"directory"`
	TargetPath string   `xml:"targetPath"`
	Filtering  bool     `xml:"filtering"`
	Includes   []string `xml:"includes>include"`
	Excludes   []string `xml:"excludes>exclude"`
}

type effectiveProject struct {
	Classes   string          `xml:"build>outputDirectory"`
	Source    string          `xml:"build>sourceDirectory"`
	Resources []mavenResource `xml:"build>resources>resource"`
	Deps      []struct {
		Scope string `xml:"scope"`
		Path  string `xml:"systemPath"`
	} `xml:"dependencies>dependency"`
}

func (project effectiveProject) inputRoots() []string {
	roots := []string{project.Source}
	for _, resource := range project.Resources {
		roots = append(roots, resource.Directory)
	}
	return roots
}

func (project effectiveProject) classpath(runtimeCP []byte) (string, string, error) {
	var entries []string
	if cp := strings.TrimRight(string(runtimeCP), "\r\n"); cp != "" {
		entries = append(entries, cp)
	}
	for _, dep := range project.Deps {
		if dep.Scope == "system" {
			if !filepath.IsAbs(dep.Path) {
				return "", "", fmt.Errorf("Maven did not return an absolute systemPath: %q", dep.Path)
			}
			entries = append(entries, dep.Path)
		}
	}
	return project.Classes, strings.Join(entries, string(os.PathListSeparator)), nil
}

func cleanReactorExports(root, name string) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		switch d.Name() {
		case "target":
			if path != root {
				_ = os.Remove(filepath.Join(path, name))
				return fs.SkipDir
			}
		case ".git", ".hg", ".idea", "node_modules", ".gradle":
			if path != root {
				return fs.SkipDir
			}
		}
		return nil
	})
}
