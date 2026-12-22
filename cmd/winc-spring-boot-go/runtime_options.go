package main

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Explicit plugin versions are reproducible; do not probe remote repositories
// or silently switch versions on an offline build.
type mavenSettings struct {
	DependencyPluginVersion string `json:"dependencyPluginVersion,omitempty"`
	HelpPluginVersion       string `json:"helpPluginVersion,omitempty"`
	Offline                 bool   `json:"offline,omitempty"`
}

var versionPart = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func (m *mavenSettings) validate() error {
	if m != nil {
		for _, v := range []string{m.DependencyPluginVersion, m.HelpPluginVersion} {
			if v != "" && !versionPart.MatchString(v) {
				return errors.New("maven plugin versions must be exact versions, not goals or arguments")
			}
		}
	}
	return nil
}
func (m *mavenSettings) goal(defaultGoal string) string {
	if m == nil {
		return defaultGoal
	}
	version := m.DependencyPluginVersion
	if defaultGoal == outputGoal {
		version = m.HelpPluginVersion
	}
	if version == "" {
		return defaultGoal
	}
	parts := strings.Split(defaultGoal, ":")
	parts[2] = version
	return strings.Join(parts, ":")
}
func (m *mavenSettings) buildError(step, goal string, err error) error {
	if m != nil && m.Offline {
		return fmt.Errorf("%s failed in offline mode (%s); check Maven's preceding error and local repository: %w", step, m.goal(goal), err)
	}
	return fmt.Errorf("%s failed: %w", step, err)
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)

func validateAppEnv(values map[string]string) error {
	for k, v := range values {
		if !envName.MatchString(k) || strings.IndexByte(v, 0) >= 0 {
			return errors.New("env requires valid variable names and values without NUL")
		}
	}
	return nil
}
func envKey(k string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(k)
	}
	return k
}
func (a app) runtimeEnv(root string) (map[string]string, error) {
	if a.EnvFile == "" && len(a.Env) == 0 {
		return nil, nil
	}
	values := make(map[string]string)
	if a.EnvFile != "" {
		path := filepath.Join(root, filepath.FromSlash(a.EnvFile))
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("read envFile: %w", err)
		}
		defer f.Close()
		scan := bufio.NewScanner(f)
		scan.Buffer(make([]byte, 4096), 1024*1024)
		for line := 1; scan.Scan(); line++ {
			s := strings.TrimSpace(scan.Text())
			if line == 1 {
				s = strings.TrimPrefix(s, "\ufeff")
			}
			if s == "" || strings.HasPrefix(s, "#") {
				continue
			}
			k, v, ok := strings.Cut(s, "=")
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(v)
			if !ok || !envName.MatchString(k) || strings.IndexByte(v, 0) >= 0 {
				return nil, fmt.Errorf("envFile line %d: expected NAME=value", line)
			}
			if len(v) > 0 && (v[0] == '"' || v[0] == '\'') {
				if len(v) < 2 || v[len(v)-1] != v[0] {
					return nil, fmt.Errorf("envFile line %d: unmatched quote", line)
				}
				v = v[1 : len(v)-1]
			}
			values[envKey(k)] = v
		}
		if err := scan.Err(); err != nil {
			return nil, fmt.Errorf("read envFile: %w", err)
		}
	}
	explicit := map[string]bool{}
	for k, v := range a.Env {
		key := envKey(k)
		if explicit[key] {
			return nil, errors.New("env contains duplicate variable names on this operating system")
		}
		explicit[key] = true
		values[key] = v
	}
	return values, nil
}

func checkDebugPort(port int) error {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	l, err := net.Listen("tcp4", addr)
	if err != nil {
		return fmt.Errorf("JDWP cannot listen on %s; stop the instance using this port or choose another debugPort: %w", addr, err)
	}
	return l.Close() // An early diagnostic, not a reservation until the JVM binds.
}
