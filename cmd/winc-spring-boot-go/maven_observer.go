package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Compiled from tools/maven-model-spy against Maven 3.9. No application
// dependencies change. Only the installed Maven JVM receives this observer.
//
//go:embed maven_model_spy.jar
var mavenModelSpy []byte

func (m maven) supportsModelObserver() bool {
	// This narrow first version does not modify a project's wrapper, daemon,
	// explicitly selected Help implementation, or existing core extensions.
	if m.wrapper != "" || m.mvnd != "" || m.settings.goal(outputGoal) != outputGoal {
		return false
	}
	if _, err := os.Lstat(filepath.Join(m.root, ".mvn", "extensions.xml")); !os.IsNotExist(err) {
		return false
	}
	config, err := os.ReadFile(filepath.Join(m.root, ".mvn", "maven.config"))
	if err != nil && !os.IsNotExist(err) {
		return false
	}
	const property = "maven.ext.class.path"
	if strings.Contains(string(config), property) ||
		strings.Contains(strings.Join(m.jvm, " "), property) ||
		strings.Contains(strings.Join(m.opts, " "), property) {
		return false
	}
	for _, key := range []string{"JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS"} {
		if strings.Contains(os.Getenv(key), property) {
			return false
		}
	}
	ext, err := os.ReadDir(filepath.Join(m.mavenHome, "lib", "ext"))
	if err != nil && !os.IsNotExist(err) {
		return false
	}
	for _, item := range ext {
		if !item.IsDir() && strings.EqualFold(filepath.Ext(item.Name()), ".jar") {
			return false
		}
	}
	libs, err := os.ReadDir(filepath.Join(m.mavenHome, "lib"))
	if err != nil {
		return false
	}
	for _, lib := range libs {
		if !lib.IsDir() && strings.HasPrefix(lib.Name(), "maven-core-3.9.") && strings.HasSuffix(lib.Name(), ".jar") {
			return true
		}
	}
	return false
}

func (m maven) observedBuild(ctx context.Context, module, temp, export string, profile, build []string) (effectiveProject, []byte, error) {
	var model effectiveProject
	observer := filepath.Join(temp, "maven-model-spy.jar")
	output := filepath.Join(temp, "observed-project.xml")
	// A preparation failure has no Maven/lifecycle side effects; use the model
	// phase then compile once. A build failure below must not retry compilation.
	if strings.ContainsRune(observer, os.PathListSeparator) {
		return m.separateBuild(ctx, module, temp, export, profile, build, nil)
	}
	if err := os.WriteFile(observer, mavenModelSpy, 0o600); err != nil {
		return m.separateBuild(ctx, module, temp, export, profile, build, nil)
	}
	defer os.Remove(observer)
	defer os.Remove(output)
	withObserver := m
	withObserver.jvm = append(append([]string(nil), m.jvm...), "-Dmaven.ext.class.path="+observer)
	withObserver.extraEnv = []string{
		"WINC_MAVEN_MODEL_POM=" + filepath.Join(module, "pom.xml"),
		"WINC_MAVEN_MODEL_DEST=" + output,
	}
	start := time.Now()
	cp, err := withObserver.compileClasspath(ctx, module, export, build)
	combinedTime := time.Since(start)
	if err != nil {
		m.printMavenTimings("Maven invocations=1 observed compile+classpath=%s", combinedTime)
		return model, nil, err
	}
	model, err = readEffectiveModel(output)
	if err == nil {
		m.printMavenTimings("Maven invocations=1 observed model+compile+classpath=%s", combinedTime)
		return model, cp, nil
	}
	// Some distributions/extensions may not deliver the event. Query only
	// the model after a successful reactor run instead of compiling twice.
	lookup := time.Now()
	model, err = m.effectiveModel(ctx, module, temp, profile)
	if os.Getenv("WINC_MAVEN_TIMINGS") == "1" {
		fmt.Fprintf(m.stderr, "[Spring Boot] Maven invocations=2 model-fallback=%s compile+classpath=%s\n",
			time.Since(lookup).Round(time.Millisecond), combinedTime.Round(time.Millisecond))
	}
	return model, cp, err
}

func (m maven) printMavenTimings(format string, elapsed time.Duration) {
	if os.Getenv("WINC_MAVEN_TIMINGS") == "1" {
		fmt.Fprintf(m.stderr, "[Spring Boot] "+format+"\n", elapsed.Round(time.Millisecond))
	}
}
