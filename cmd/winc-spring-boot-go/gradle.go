package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

//go:embed init.gradle
var gradleInit []byte

func isGradleRoot(root string) bool {
	for _, name := range []string{"settings.gradle", "settings.gradle.kts", "build.gradle", "build.gradle.kts"} {
		if st, err := os.Stat(filepath.Join(root, name)); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// Discovery must not execute the build or wrapper just to open the picker.
// Gradle validates that a selected directory is part of its project graph at launch.
func discoverGradle(root string) ([]app, error) {
	var apps []app
	err := filepath.WalkDir(root, func(dir string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || dir == root {
			return err
		}
		switch d.Name() {
		case "build", "buildSrc", "target", ".gradle", ".git", "node_modules", ".idea", "out":
			return fs.SkipDir
		case "src":
			module, err := filepath.Rel(root, filepath.Dir(dir))
			if err != nil {
				return err
			}
			found, err := discoverModule(root, module, "")
			if err != nil {
				return err
			}
			apps = append(apps, found...)
			return fs.SkipDir
		}
		return nil
	})
	return apps, err
}

func gradleExecutable(root string) (string, error) {
	wrapper := filepath.Join(root, "gradlew")
	if runtime.GOOS == "windows" {
		wrapper += ".bat"
	}
	if _, err := os.Lstat(wrapper); !errors.Is(err, os.ErrNotExist) {
		return wrapper, err
	}
	bin, err := exec.LookPath("gradle")
	if err != nil {
		return "", fmt.Errorf("no Gradle wrapper in %s; install Gradle on PATH: %w", root, err)
	}
	return bin, nil
}

func gradleLaunch(ctx context.Context, root string, a app, mode string, stdout, stderr io.Writer) error {
	switch mode {
	case "run", "debug", "reuse":
		if err := validateMainSource(filepath.Join(root, a.Module), a); err != nil {
			return err
		}
		if a.WorkingDirectory == "" {
			a.WorkingDirectory = a.Module
		}
		if !filepath.IsAbs(a.WorkingDirectory) {
			a.WorkingDirectory = filepath.Join(root, a.WorkingDirectory)
		}
		if st, err := os.Stat(a.WorkingDirectory); err != nil || !st.IsDir() {
			return fmt.Errorf("application working directory does not exist: %s", a.WorkingDirectory)
		}
	case "compile-reload":
	default:
		return fmt.Errorf("unknown Gradle mode %q", mode)
	}
	bin, err := gradleExecutable(root)
	if err != nil {
		return err
	}
	request, err := json.Marshal(struct {
		Root, Mode string
		App        app
	}{root, mode, a})
	if err != nil {
		return err
	}
	temp, err := os.MkdirTemp("", "winc-gradle-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	script := filepath.Join(temp, "init.gradle")
	if err := os.WriteFile(script, gradleInit, 0o600); err != nil {
		return err
	}

	// The init script selects an exact task path from the configured build.
	args := []string{"--no-configuration-cache", "--no-configure-on-demand", "--init-script", script}
	env := append(os.Environ(), "WINC_GRADLE_JSON="+string(request))
	if runtime.GOOS == "windows" {
		// Expand quoted paths once; cmd.exe must never parse application arguments.
		env = append(env, `WINC_GRADLE_BIN="`+bin+`"`, `WINC_GRADLE_INIT="`+script+`"`)
		bin = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
		args[len(args)-1] = "%WINC_GRADLE_INIT%"
		args = append([]string{"/d", "/v:off", "/c", "%WINC_GRADLE_BIN%"}, args...)
	} else if st, err := os.Stat(bin); err == nil && st.Mode()&0o111 == 0 && bin == filepath.Join(root, "gradlew") {
		args = append([]string{bin}, args...)
		bin = "/bin/sh"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = root, env, os.Stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Gradle %s for %q failed: %w", mode, a.ID, err)
	}
	return nil
}
