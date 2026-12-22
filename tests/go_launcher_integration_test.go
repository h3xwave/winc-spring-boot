//go:build integration

package tests

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGoLauncher(t *testing.T) {
	repo, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	// go test runs in tests/, but CI supplies paths relative to the checkout.
	pathEnv := func(key string) string {
		path := os.Getenv(key)
		if path != "" && !filepath.IsAbs(path) {
			return filepath.Join(repo, path)
		}
		return path
	}
	// Maven compares reactor paths against canonical project directories. Expand
	// Windows 8.3 temp aliases and macOS /var before passing any -pl paths.
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repo, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Version     string
		Contributes struct {
			Commands []struct {
				ID   string
				Args []string
			}
			Inputs []struct{ Key, Placeholder string }
		}
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	binary := pathEnv("WINC_TEST_BINARY")
	if binary == "" {
		binary = filepath.Join(base, "bin", "winc-spring-boot-go")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		run(t, repo, "go", "build", "-ldflags", "-X main.launcherVersion="+manifest.Version, "-o", binary, "./cmd/winc-spring-boot-go")
	}
	version := strings.TrimSpace(run(t, filepath.Dir(binary), binary, "--version"))
	if want := "winc-spring-boot-go " + manifest.Version; version != want {
		t.Fatalf("launcher version %q; want %q", version, want)
	}

	root, local := filepath.Join(base, "reactor root"), filepath.Join(base, "Maven local")
	createProject(t, root)
	if seed := pathEnv("WINC_TEST_SEED_REPO"); seed != "" {
		// Do not copy symlinks that could redirect Maven writes into the seed.
		if err := os.CopyFS(local, struct{ fs.FS }{os.DirFS(seed)}); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("LOCALAPPDATA", base)
	t.Setenv("XDG_CACHE_HOME", base)
	if runtime.GOOS == "darwin" {
		t.Setenv("HOME", base)
	}
	t.Setenv("MAVEN_ARGS", "")
	t.Setenv("WINC_FIXTURE_PROFILE", "")
	t.Setenv("WINC_MAVEN_TIMINGS", "1")
	t.Setenv("WINC_TEST_EXTRA_RESOURCE_ROOT", filepath.Join(root, "app space/optional resources"))
	t.Setenv("MAVEN_OPTS", `-Dmaven.repo.local="`+local+`"`)
	seedMaven(t, root, local)
	installed := filepath.Join(local, "org/wincfixture/lib/1.0.0/lib-1.0.0.jar")
	old := installedMarker(t, installed)
	if !bytes.Contains(old, []byte("OLD")) || bytes.Contains(old, []byte("NEW")) {
		t.Fatal("local dependency is not OLD")
	}
	if err := os.RemoveAll(filepath.Join(root, "lib/target")); err != nil {
		t.Fatal(err)
	}
	writeMarker(t, root, "NEW")

	discovered := run(t, root, binary, "discover", "--root", root)
	if !slices.Contains(strings.Split(discovered, "\n"), "app\tFixture App") {
		t.Fatalf("missing configured app:\n%s", discovered)
	}
	// Use the literal dialog hint and real manifest arguments. This exercises
	// the contract with Winc, not the editor's UI or its variable resolver.
	var example string
	for _, input := range manifest.Contributes.Inputs {
		if input.Key == "jvmArgs" {
			example = input.Placeholder
		}
	}
	actionWithSelection := func(name, port, selection, suspend string) []string {
		t.Helper()
		r := strings.NewReplacer("${project:root}", root, "${file:path}", filepath.Join(root, appSource),
			"${input:configuration}", selection, "${input:jvmArgs}", example, "${setting:debugPort}", port, "${setting:debugSuspend}", suspend)
		for _, command := range manifest.Contributes.Commands {
			if command.ID == name {
				args := slices.Clone(command.Args)
				for i := range args {
					args[i] = r.Replace(args[i])
				}
				return args
			}
		}
		t.Fatalf("missing command %s", name)
		return nil
	}
	action := func(name, port string) []string {
		return actionWithSelection(name, port, "app:app", "false")
	}
	output := run(t, root, binary, action("run-selected", "")...)
	lines := strings.Split(output, "\n")
	for _, want := range []string{
		"WINC_TEST_VERSION=NEW", "WINC_TEST_PROFILES=fixture",
		"WINC_TEST_RESOURCE=OLD", "WINC_TEST_DEPENDENCY=false",
		"WINC_TEST_JVM=one property value", "WINC_TEST_ARGS=first|one value|",
		"WINC_TEST_LABEL=two words", "WINC_TEST_APP_ENV=runtime only",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("missing marker %q:\n%s", want, output)
		}
	}
	var paths []string
	for _, line := range lines {
		if path, ok := strings.CutPrefix(line, "WINC_TEST_CWD="); ok {
			paths = append(paths, path)
		}
	}
	if len(paths) != 1 {
		t.Fatalf("expected one working directory:\n%s", output)
	}
	got, err := os.Stat(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if want, err := os.Stat(filepath.Join(root, "run here")); err != nil || !os.SameFile(got, want) {
		t.Fatalf("wrong application working directory: %s", paths[0])
	}
	if info, err := os.Stat(filepath.Join(root, "app space/target/custom classes/demo/App.class")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("missing application class in custom Maven output: %v\n%s", err, output)
	}
	if _, err := os.Stat(filepath.Join(root, "empty/target/classes")); !os.IsNotExist(err) {
		t.Fatalf("empty module should have no classes directory: %v", err)
	}
	if !bytes.Equal(installedMarker(t, installed), old) {
		t.Fatal("launch overwrote the installed OLD JAR")
	}
	t.Run("managed restart and stop", func(t *testing.T) { checkManagedRestart(t, root, binary, action) })
	reused := run(t, root, binary, "reuse", "--root", root, "--app", "app")
	if !strings.Contains(reused, "WINC_TEST_VERSION=NEW") || strings.Contains(reused, "[INFO] BUILD SUCCESS") {
		t.Fatalf("expected reuse without Maven: %s", reused)
	}
	rejectReuse := func(reason string) {
		t.Helper()
		cmd := exec.Command(binary, "reuse", "--root", root, "--app", "app")
		if out, err := cmd.CombinedOutput(); err == nil || !bytes.Contains(out, []byte("use run to rebuild")) {
			t.Fatalf("accepted stale %s: %v %s", reason, err, out)
		}
	}
	write(t, root, "app space/extra resources/message.txt", "NEW")
	rejectReuse("custom resource")
	if out := run(t, root, binary, action("run", "")...); !strings.Contains(out, "WINC_TEST_RESOURCE=NEW") || !strings.Contains(out, "WINC_TEST_LABEL=null") {
		t.Fatalf("toolbar Run did not refresh the resource or inherited dialog options: %s", out)
	}
	write(t, root, "app space/custom java/demo/Helper.java", "package demo; class Helper { int updated; }")
	rejectReuse("custom source")
	write(t, root, "app space/custom java/demo/Helper.java", "package demo; class Helper {}")
	writeMarker(t, root, "CHANGED")
	rejectReuse("reactor dependency")
	compiled := run(t, root, binary, "compile-reload", "--root", root, "--app", "app")
	marker, err := os.ReadFile(filepath.Join(root, "lib/target/classes/samplelib/Marker.class"))
	if err != nil || !bytes.Contains(marker, []byte("CHANGED")) || strings.Contains(compiled, "WINC_TEST_VERSION=") {
		t.Fatalf("expected updated classes without a second launch: %v %s", err, compiled)
	}
	// An explicitly excluded file has never been copied to the active classpath.
	if _, err := os.Stat(filepath.Join(root, "app space/target/custom classes/README.md")); !os.IsNotExist(err) {
		t.Fatalf("fixture excluded resource unexpectedly copied: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "app space/extra resources/README.md")); err != nil {
		t.Fatal(err)
	}
	run(t, root, binary, "run", "--root", root, "--app", "app")

	// Two byte-identical candidates for one target are not unique provenance.
	// The first root's candidate is explicitly excluded; the second root
	// actually supplies the resource and remains after the excluded copy goes.
	// A resource previously unique to the first root also moves to the second.
	shared := filepath.Join(root, "app space/target/custom classes/shared.txt")
	if data, err := os.ReadFile(shared); err != nil || string(data) != "shared marker" {
		t.Fatalf("missing resource from the second root: %q %v", data, err)
	}
	if err := os.Remove(filepath.Join(root, "app space/extra resources/shared.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "app space/extra resources/moved.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "app space/other resources/moved.txt", "same bytes")
	run(t, root, binary, "run", "--root", root, "--app", "app")
	if data, err := os.ReadFile(filepath.Join(root, "app space/target/custom classes/moved.txt")); err != nil || string(data) != "same bytes" {
		t.Fatalf("the newly moved source must supply the resource: %q %v", data, err)
	}
	if data, err := os.ReadFile(shared); err != nil || string(data) != "shared marker" {
		t.Fatalf("the other root must still supply the resource: %q %v", data, err)
	}

	// Adding identical bytes under an explicitly excluded path cannot take
	// ownership from the removed source in the other root.
	const retired = "nested/directory/retired1.txt"
	producer := filepath.Join("app space/other resources", retired)
	stale := filepath.Join(root, "app space/target/custom classes", retired)
	if data, err := os.ReadFile(stale); err != nil || string(data) != "retired marker" {
		t.Fatalf("missing previously copied nested resource: %q %v", data, err)
	}
	if err := os.Remove(filepath.Join(root, producer)); err != nil {
		t.Fatal(err)
	}
	write(t, root, filepath.Join("app space/extra resources", retired), "retired marker")
	if out, err := exec.Command(binary, "run", "--root", root, "--app", "app").CombinedOutput(); err == nil ||
		!bytes.Contains(out, []byte("Maven clean separately")) ||
		!bytes.Contains(out, []byte("retired1.txt")) || bytes.Contains(out, []byte("WINC_TEST_VERSION=")) {
		t.Fatalf("excluded source must not clear stale output: %v %s", err, out)
	}
	write(t, root, producer, "retired marker")

	// An ordinary Maven compile does not remove orphaned copied resources.
	const removedResource = "app space/extra resources/discard.txt"
	if err := os.Remove(filepath.Join(root, removedResource)); err != nil {
		t.Fatal(err)
	}
	removed := exec.Command(binary, "reuse", "--root", root, "--app", "app")
	if out, err := removed.CombinedOutput(); err == nil ||
		!bytes.Contains(out, []byte("Maven clean separately")) || bytes.Contains(out, []byte("WINC_TEST_VERSION=")) {
		t.Fatalf("expected clean guidance directly from reuse: %v %s", err, out)
	}
	refused := exec.Command(binary, "run", "--root", root, "--app", "app")
	if out, err := refused.CombinedOutput(); err == nil ||
		!bytes.Contains(out, []byte("Maven clean separately")) || bytes.Contains(out, []byte("WINC_TEST_VERSION=")) {
		t.Fatalf("expected stale-output refusal before launch: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "app space/target/custom classes/discard.txt")); err != nil {
		t.Fatalf("launcher should not delete the stale output on behalf of the user: %v", err)
	}
	// A Maven profile with an independent classes directory is not affected.
	cfg := filepath.Join(root, ".winc/spring-boot-go.json")
	original, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	prod := bytes.Replace(original, []byte(`"mavenProfiles": []`), []byte(`"mavenProfiles": ["independent-output"]`), 1)
	if bytes.Equal(prod, original) {
		t.Fatal("fixture config has no default Maven profile marker")
	}
	if err := os.WriteFile(cfg, prod, 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, root, binary, "run", "--root", root, "--app", "app")
	if _, err := os.Stat(filepath.Join(root, "app space/target/prod classes/demo/App.class")); err != nil {
		t.Fatalf("profile did not use its independent output: %v", err)
	}
	if err := os.WriteFile(cfg, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(binary, "run", "--root", root, "--app", "app").CombinedOutput(); err == nil ||
		!bytes.Contains(out, []byte("Maven clean separately")) {
		t.Fatalf("switching back must keep the stale original output receipt: %v %s", err, out)
	}
	// Simulate the user explicitly clearing the Maven output directory.
	if err := os.RemoveAll(filepath.Join(root, "app space/target")); err != nil {
		t.Fatal(err)
	}
	run(t, root, binary, "run", "--root", root, "--app", "app")
	if _, err := os.Stat(filepath.Join(root, "app space/target/custom classes/discard.txt")); !os.IsNotExist(err) {
		t.Fatalf("deleted resource reappeared after clean: %v", err)
	}
	run(t, root, binary, "reuse", "--root", root, "--app", "app")

	// Maven itself should resolve a different classpath after activation.
	t.Setenv("WINC_FIXTURE_PROFILE", "on")
	rejectReuse("environment-activated Maven profile")
	if out := run(t, root, binary, "run", "--root", root, "--app", "app"); !strings.Contains(out, "WINC_TEST_DEPENDENCY=true") {
		t.Fatalf("Maven did not activate the environment-selected dependency: %s", out)
	}
	if out := run(t, root, binary, "reuse", "--root", root, "--app", "app"); !strings.Contains(out, "WINC_TEST_DEPENDENCY=true") {
		t.Fatalf("reuse did not use the rebuilt classpath: %s", out)
	}

	t.Run("named launch configurations reach the same JVM entry", func(t *testing.T) {
		configPath := ".winc/spring-boot-go.json"
		raw, err := os.ReadFile(filepath.Join(root, configPath))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { write(t, root, configPath, string(raw)) })
		var config map[string]any
		if err := json.Unmarshal(raw, &config); err != nil {
			t.Fatal(err)
		}
		portListener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := portListener.Addr().(*net.TCPAddr).Port
		portListener.Close()
		config["defaultLaunch"] = "local"
		config["launchConfigurations"] = []map[string]any{
			{"id": "local", "name": "Local development", "app": "app",
				"beforeLaunch": "reuse", "jvmArgs": []string{"-Dwinc.test.jvm=local value"}, "args": []string{"local app arg"},
				"springProfiles": []string{"local"}},
			{"id": "remote", "name": "Rule test", "app": "app", "debugPort": port, "debugSuspend": false,
				"jvmArgs": []string{"-Dwinc.test.jvm=testing value"}, "args": []string{"test app arg"},
				"springProfiles": []string{"testing"}, "env": map[string]string{"WINC_APP_ONLY": "second runtime"}},
		}
		b, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		write(t, root, configPath, string(b))
		list := run(t, root, binary, "configurations", "--root", root)
		if !strings.HasPrefix(list, "launch:local\tLocal development\n") || !strings.Contains(list, "app:app\tFixture App") {
			t.Fatalf("default and legacy entry missing from actual picker: %s", list)
		}
		output := run(t, root, binary, actionWithSelection("run-selected", "", "launch:local", "false")...)
		if strings.Contains(output, "BUILD SUCCESS") || strings.Contains(output, "Listening for transport") ||
			!strings.Contains(output, "WINC_TEST_JVM=local value") || !strings.Contains(output, "WINC_TEST_ARGS=local app arg") ||
			!strings.Contains(output, "WINC_TEST_PROFILES=local") {
			t.Fatalf("expected cached plain run with first scheme: %s", output)
		}
		output = run(t, root, binary, actionWithSelection("debug-selected", "5005", "launch:remote", "true")...)
		for _, marker := range []string{fmt.Sprintf("Listening for transport dt_socket at address: %d", port),
			"WINC_TEST_JVM=testing value", "WINC_TEST_ARGS=test app arg", "WINC_TEST_PROFILES=testing", "WINC_TEST_APP_ENV=second runtime"} {
			if !strings.Contains(output, marker) {
				t.Fatalf("missing %q in selected Debug: %s", marker, output)
			}
		}
	})

	t.Run("installed Maven 3.9 observer", func(t *testing.T) {
		if runner := os.Getenv("WINC_MAVEN_RUNNER"); runner != "" && runner != "maven" {
			t.Skipf("not an installed Maven run: %s", runner)
		}
		core, err := filepath.Glob(filepath.Join(os.Getenv("MAVEN_HOME"), "lib", "maven-core-3.9.*.jar"))
		if err != nil || len(core) != 1 {
			t.Skip("observer requires an installed Maven 3.9 distribution")
		}
		assertMavenRuns(t, output, 2)
		args := []string{"run", "--root", root, "--app", "app"}
		warm := run(t, root, binary, args...)
		assertMavenRuns(t, warm, 1)
		if !strings.Contains(warm, "WINC_TEST_VERSION=CHANGED") || !strings.Contains(warm, "WINC_TEST_DEPENDENCY=true") {
			t.Fatalf("observer lost the reactor or effective profile: %s", warm)
		}
		const retained = "app space/target/custom classes/message.txt"
		const added = "app space/another resource root/new.txt"
		write(t, root, added, "observed root")
		// An interpolated resource directory can change without changing the
		// POM or the set of profile activation inputs.
		t.Setenv("WINC_TEST_EXTRA_RESOURCE_ROOT", filepath.Dir(filepath.Join(root, added)))
		drift := run(t, root, binary, args...)
		assertMavenRuns(t, drift, 1)
		rejectReuse("new effective resource root")
		for name, want := range map[string]string{
			retained: "NEW",
			"app space/target/custom classes/new.txt": "observed root",
		} {
			if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(got) != want {
				t.Fatalf("expected output %s to be preserved: %q %v", name, got, err)
			}
		}
		assertMavenRuns(t, run(t, root, binary, args...), 2)
		assertMavenRuns(t, run(t, root, binary, args...), 1)

		write(t, root, ".mvn/extensions.xml", "<extensions/>")
		assertMavenRuns(t, run(t, root, binary, args...), 2)
		// Also test with a newly valid receipt: the first fallback could
		// otherwise be explained by the project fingerprint change alone.
		assertMavenRuns(t, run(t, root, binary, args...), 2)
	})

}

// Count Maven's own startup lines as well as the launcher timing declaration.
func assertMavenRuns(t *testing.T, got string, want int) {
	t.Helper()
	if starts := strings.Count(got, "Scanning for projects..."); starts != want ||
		!strings.Contains(got, fmt.Sprintf("invocations=%d", want)) {
		t.Fatalf("expected %d Maven invocations:\n%s", want, got)
	}
}

func checkManagedRestart(t *testing.T, root, binary string, action func(string, string) []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	defer func() { _ = exec.Command(binary, "stop", "--root", root, "--app", "app").Run() }()
	start := func(port int) *exec.Cmd {
		t.Helper()
		args := action("debug-selected", fmt.Sprint(port))
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Env = append(os.Environ(), "WINC_TEST_MANAGED=1")
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { stdin.Close() })
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(stdout)
		var log strings.Builder
		for scanner.Scan() {
			line := scanner.Text()
			if line == "WINC_MANAGED_READY" {
				if !strings.Contains(log.String(), "Listening for transport dt_socket") {
					t.Fatal("missing JDWP on managed debug")
				}
				return cmd
			}
			log.WriteString(line + "\n")
		}
		t.Fatalf("debug failed: %v, %v\n%s", scanner.Err(), cmd.Wait(), log.String())
		return nil
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	first := start(port)
	second := start(port)
	if err := first.Wait(); err != nil {
		t.Fatal(err)
	}
	if out := run(t, root, binary, "stop", "--root", root); !strings.Contains(out, "Spring Boot stopped") {
		t.Fatal(out)
	}
	if err := second.Wait(); err != nil {
		t.Fatal(err)
	}
	listener, err = net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatalf("JDWP port still in use: %v", err)
	}
	listener.Close()
}

func run(t *testing.T, dir, program string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", cmd, err, out)
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

func seedMaven(t *testing.T, root, local string) {
	t.Helper()
	java, mvn := "java", "mvn"
	if runtime.GOOS == "windows" {
		java, mvn = "java.exe", "mvn.cmd"
	}
	if jdk := os.Getenv("JAVA_HOME"); jdk != "" {
		java = filepath.Join(jdk, "bin", java)
	}
	home := os.Getenv("MAVEN_HOME")
	if home == "" {
		home = os.Getenv("M2_HOME")
	}
	if home == "" {
		path, err := exec.LookPath(mvn)
		if err != nil {
			t.Fatalf("set MAVEN_HOME to an installed Maven 3.x distribution: %v", err)
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		home = filepath.Dir(filepath.Dir(path))
	}
	home, err := filepath.Abs(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "boot")); os.IsNotExist(err) {
		home = filepath.Join(home, "libexec") // Homebrew distribution
	}
	t.Setenv("MAVEN_HOME", home)
	jars, err := filepath.Glob(filepath.Join(home, "boot/plexus-classworlds-*.jar"))
	if err != nil || len(jars) != 1 {
		t.Fatalf("expected one Maven classworlds JAR under %s, got %v: %v", home, jars, err)
	}
	args := []string{
		"-classpath", jars[0], "-Dclassworlds.conf=" + filepath.Join(home, "bin/m2.conf"),
		"-Dmaven.home=" + home, "-Dmaven.multiModuleProjectDirectory=" + root,
		"-Dmaven.repo.local=" + local, "org.codehaus.plexus.classworlds.launcher.Launcher",
		"--batch-mode", "--no-transfer-progress",
	}
	if os.Getenv("WINC_TEST_OFFLINE") == "1" {
		write(t, root, ".mvn/maven.config", "--offline\n")
		args = append(args, "--offline")
	}
	run(t, root, java, append(args, "-pl", "lib", "-am", "install", "-DskipTests")...)
}

func installedMarker(t *testing.T, jar string) []byte {
	t.Helper()
	archive, err := zip.OpenReader(jar)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	data, err := fs.ReadFile(archive, "samplelib/Marker.class")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeMarker(t *testing.T, root, value string) {
	const marker = `package samplelib; public class Marker { public static String value() { return "%s"; } }`
	write(t, root, "lib/src/main/java/samplelib/Marker.java", fmt.Sprintf(marker, value))
}

const appSource = "app space/custom java/demo/App.java"

func createProject(t *testing.T, root string) {
	const project = `<project xmlns="http://maven.apache.org/POM/4.0.0"><modelVersion>4.0.0</modelVersion>`
	const parent = `<parent><groupId>org.wincfixture</groupId><artifactId>parent</artifactId>
      <version>1.0.0</version><relativePath>../pom.xml</relativePath></parent>`
	write(t, root, "pom.xml", project+`
      <groupId>org.wincfixture</groupId><artifactId>parent</artifactId><version>1.0.0</version>
      <packaging>pom</packaging>
      <modules><module>lib</module><module>empty</module><module>app space</module></modules>
      <properties>
        <project.build.sourceEncoding>UTF-8</project.build.sourceEncoding>
        <maven.compiler.source>17</maven.compiler.source>
        <maven.compiler.target>17</maven.compiler.target>
      </properties>
      <build><plugins><plugin><groupId>org.apache.maven.plugins</groupId>
      <artifactId>maven-compiler-plugin</artifactId><version>3.13.0</version>
      </plugin></plugins></build></project>`)
	for _, module := range []string{"lib", "empty"} {
		write(t, root, module+"/pom.xml", project+parent+"<artifactId>"+module+"</artifactId></project>")
	}
	write(t, root, "app space/pom.xml", project+parent+`
      <artifactId>app</artifactId>
      <properties><fixture.output>custom classes</fixture.output></properties>
      <build><outputDirectory>${project.build.directory}/${fixture.output}</outputDirectory>
        <sourceDirectory>${project.basedir}/custom java</sourceDirectory>
        <resources><resource><directory>${project.basedir}/extra resources</directory>
          <excludes><exclude>README.md</exclude><exclude>shared.txt</exclude><exclude>**/retired?.txt</exclude></excludes></resource>
          <resource><directory>${project.basedir}/other resources</directory>
          <includes><include>**/*.txt</include></includes></resource>
          <resource><directory>${env.WINC_TEST_EXTRA_RESOURCE_ROOT}</directory></resource></resources>
      </build>
      <dependencies>
        <dependency><groupId>org.springframework.boot</groupId>
           <artifactId>spring-boot-starter</artifactId><version>3.5.16</version></dependency>
        <dependency><groupId>org.wincfixture</groupId><artifactId>lib</artifactId><version>1.0.0</version></dependency>
        <dependency><groupId>org.wincfixture</groupId><artifactId>empty</artifactId><version>1.0.0</version></dependency>
      </dependencies>
      <profiles><profile><id>env-fixture</id><activation><property>
        <name>env.WINC_FIXTURE_PROFILE</name><value>on</value>
      </property></activation><dependencies><dependency>
        <groupId>org.apache.commons</groupId><artifactId>commons-lang3</artifactId><version>3.12.0</version>
      </dependency></dependencies></profile>
      <profile><id>independent-output</id><properties><fixture.output>prod classes</fixture.output></properties></profile>
      </profiles></project>`)
	writeMarker(t, root, "OLD")
	write(t, root, "app space/extra resources/message.txt", "OLD")
	write(t, root, "app space/extra resources/discard.txt", "removed in test")
	write(t, root, "app space/extra resources/README.md", "excluded documentation")
	write(t, root, "app space/extra resources/shared.txt", "shared marker")
	write(t, root, "app space/extra resources/moved.txt", "same bytes")
	write(t, root, "app space/other resources/shared.txt", "shared marker")
	write(t, root, "app space/other resources/nested/directory/retired1.txt", "retired marker")
	write(t, root, "app space/custom java/demo/Helper.java", "package demo; class Helper {}")
	write(t, root, appSource, `package demo;

import java.nio.file.Path;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.WebApplicationType;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import samplelib.Marker;

@SpringBootApplication(proxyBeanMethods = false)
public class App {
    public static void main(String[] args) throws Exception {
        SpringApplication app = new SpringApplication(App.class);
        app.setWebApplicationType(WebApplicationType.NONE);
        try (ConfigurableApplicationContext ctx = app.run(args)) {
            System.out.println("WINC_TEST_VERSION=" + Marker.value());
            System.out.println("WINC_TEST_DEPENDENCY=" + (App.class.getResource("/org/apache/commons/lang3/StringUtils.class") != null));
            System.out.println("WINC_TEST_RESOURCE=" + new String(App.class.getResourceAsStream("/message.txt").readAllBytes()));
            System.out.println("WINC_TEST_CWD=" + Path.of("").toRealPath());
            System.out.println("WINC_TEST_PROFILES=" + String.join(",", ctx.getEnvironment().getActiveProfiles()));
            System.out.println("WINC_TEST_JVM=" + System.getProperty("winc.test.jvm"));
            System.out.println("WINC_TEST_ARGS=" + String.join("|", args));
            System.out.println("WINC_TEST_APP_ENV=" + System.getenv("WINC_APP_ONLY"));
            System.out.println("WINC_TEST_LABEL=" + System.getProperty("label"));
            if ("1".equals(System.getenv("WINC_TEST_MANAGED"))) {
                if (!"two words".equals(System.getProperty("label")) ||
                    !"one property value".equals(System.getProperty("winc.test.jvm"))) {
                    throw new AssertionError("project or dialog JVM options lost");
                }
                System.out.println("WINC_MANAGED_READY");
                System.in.read();
            }
        }
    }
}`)
	if err := os.Mkdir(filepath.Join(root, "run here"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, root, ".winc/test.env", "WINC_APP_ONLY=runtime only\n")
	write(t, root, ".winc/spring-boot-go.json", `{
    "version": 1, "defaultApp": "app",
    "apps": [{
        "id": "app", "label": "Fixture App", "module": "app space",
        "mainClass": "demo.App", "mainSource": "custom java/demo/App.java", "workingDirectory": "run here",
        "profiles": ["fixture"], "mavenProfiles": [], "envFile": ".winc/test.env",
        "jvmArgs": ["-Dwinc.test.jvm=one property value"],
        "args": ["first", "one value", ""]
    }]
}`)
}
