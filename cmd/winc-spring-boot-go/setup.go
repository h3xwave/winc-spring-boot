package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func initConfig(root string, out io.Writer) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	file := filepath.Join(root, filepath.FromSlash(configFile))
	if _, err = os.Lstat(file); err == nil {
		return fmt.Errorf("configuration already exists: %s", file)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	p, err := readProject(root)
	if err != nil {
		return err
	}
	if len(p.Apps) == 1 {
		p.DefaultApp = p.Apps[0].ID
	}
	p.Version = 1
	for i := range p.Apps {
		p.Apps[i].Module = filepath.ToSlash(p.Apps[i].Module)
		p.Apps[i].MainSource = filepath.ToSlash(p.Apps[i].MainSource)
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data, _, err = addAppOptionFields(data)
	if err != nil {
		return err
	}

	dir := filepath.Dir(file)
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	if !within(realRoot, realDir) {
		return fmt.Errorf("%s directory must be inside the workspace", configFile)
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(append(data, '\n'))
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(file)
		return errors.Join(writeErr, closeErr)
	}
	_, err = fmt.Fprintf(out, "Created %s (%d applications)\n", file, len(p.Apps))
	return err
}

func doctor(root, id string, out io.Writer) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Workspace:", root)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Running launcher:", exe)
	if found, err := exec.LookPath("winc-spring-boot-go"); err == nil {
		fmt.Fprintln(out, "Launcher on PATH:", found)
	} else {
		fmt.Fprintln(out, "Launcher on PATH: not found (an explicit executable path also works)")
	}
	file := filepath.Join(root, filepath.FromSlash(configFile))
	if _, err = os.Lstat(file); errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(out, "Configuration: automatic discovery")
	} else {
		fmt.Fprintln(out, "Configuration:", file)
	}
	p, err := readProject(root)
	if err != nil {
		return err
	}
	apps := p.Apps
	if id != "" {
		a, err := p.selectApp(id, "")
		if err != nil {
			return err
		}
		apps = []app{a}
	}
	var problems []error
	for _, a := range apps {
		fmt.Fprintf(out, "[%s] %s (%s)\n", a.ID, a.MainClass, a.Module)
		t, jerr := resolveJava(a.JavaHome)
		if jerr != nil {
			problems = append(problems, fmt.Errorf("%s JDK: %w", a.ID, jerr))
		} else {
			fmt.Fprintln(out, "  Java:", t.java)
			compiler := "javac"
			if runtime.GOOS == "windows" {
				compiler += ".exe"
			}
			if t.javaHome != "" {
				compiler = filepath.Join(t.javaHome, "bin", compiler)
				if info, e := os.Stat(compiler); e != nil || !info.Mode().IsRegular() {
					problems = append(problems, fmt.Errorf("%s: JDK compiler not found at %s", a.ID, compiler))
				}
			} else if found, e := exec.LookPath(compiler); e != nil {
				problems = append(problems, fmt.Errorf("%s: javac not on PATH; select a full JDK", a.ID))
			} else {
				compiler = found
			}
			fmt.Fprintln(out, "  Compiler:", compiler)
		}
		if p.Gradle {
			g, err := gradleExecutable(root)
			if err != nil {
				problems = append(problems, err)
			} else {
				fmt.Fprintln(out, "  Gradle:", g)
			}
		} else if jerr == nil {
			mt, err := binariesWithJava(root, a.JavaHome)
			if err != nil {
				problems = append(problems, err)
			} else if mt.mvnd != "" {
				fmt.Fprintln(out, "  Maven Daemon:", mt.mvnd)
			} else if mt.wrapper != "" {
				fmt.Fprintln(out, "  Maven wrapper:", mt.wrapper)
			} else {
				fmt.Fprintln(out, "  Maven home:", mt.mavenHome)
			}
		}
		if _, err := a.runtimeEnv(root); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", a.ID, err))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return err
	}
	fmt.Fprintln(out, "OK (configuration and paths only; no build executed)")
	return nil
}
