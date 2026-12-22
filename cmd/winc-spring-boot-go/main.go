package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
)

// Release builds set this from plugin.json with -ldflags.
var launcherVersion = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), launcherSignals...)
	status := platformEntry(ctx, os.Args[1:])
	stop()
	os.Exit(status)
}

func reportExit(err error) int {
	if err == nil {
		return 0
	}
	fmt.Fprintln(os.Stderr, "winc-spring-boot-go:", err)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		return exit.ExitCode()
	}
	return 1
}

func runCLI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(stdout, "winc-spring-boot-go", launcherVersion)
		return nil
	}
	request, err := parseInvocation(args)
	if err != nil {
		return err
	}
	if request.mode == "test-class" {
		return runCurrentTest(ctx, request.root, request.activeFile, stdout, stderr)
	}
	if request.mode == "doctor" {
		return doctor(request.root, request.appID, stdout)
	}
	if request.mode == "init" {
		return initConfig(request.root, stdout)
	}
	switch request.mode {
	case "edit-config":
		return ensureLaunchConfig(request.root)
	case "complete-config":
		return completeProjectOptions(request.root, request.activeFile, os.Stdin, stdout)
	case "new-configuration", "copy-configuration", "default-configuration":
		return changeLaunchConfig(request, stdout)
	}
	if request.mode == "sessions" {
		return listSessions(request.root, stdout)
	}
	if request.mode == "stop" {
		// Stopping must work even when the build or the configuration is broken.
		return stopSession(ctx, request.root, request.appID, request.session, stdout)
	}
	p, err := readProject(request.root)
	if err != nil {
		return err
	}
	if request.mode == "discover" {
		for _, app := range p.Apps {
			if _, err := fmt.Fprintf(stdout, "%s\t%s\n", app.ID, app.Label); err != nil {
				return err
			}
		}
		return nil
	}
	if request.mode == "configurations" {
		return p.listConfigurations(stdout)
	}
	if request.mode == "configuration-info" {
		return p.showConfigurationOptions(request.configuration, stdout)
	}
	app, l, err := p.selectConfiguration(request.configuration, request.appID, request.activeFile)
	if err != nil {
		return err
	}
	if request.mode != "compile-reload" {
		app.Env, err = app.runtimeEnv(p.Root)
		if err != nil {
			return err
		}
	}
	if request.jvmArgs != "" {
		extra, err := optionWords(request.jvmArgs)
		if err != nil {
			return fmt.Errorf("additional JVM options: %w", err)
		}
		app.JVMArgs = append(app.JVMArgs, extra...)
	}
	if request.mode == "debug" {
		if !request.explicitPort && app.DebugPort != 0 {
			request.port = app.DebugPort
		}
		if !request.explicitSuspend && l.DebugSuspend != nil {
			request.suspend = *l.DebugSuspend
		}
		if err := app.enableDebug(request.port, request.suspend); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "[Spring Boot] JDWP localhost:%d (suspend=%t)\n", request.port, request.suspend)
	}
	start := launch
	if p.Gradle {
		start = gradleLaunch
	}
	mode := request.mode
	if (mode == "run" || mode == "debug") && l.BeforeLaunch == "reuse" {
		mode = "reuse"
	}
	execute := func(ctx context.Context) error {
		// The previous managed JVM must release its port before the new run is checked.
		if request.mode == "debug" {
			if err := checkDebugPort(request.port); err != nil {
				return err
			}
		}
		err := start(ctx, p.Root, app, mode, stdout, stderr)
		if err != nil && l.BeforeLaunch == "reuse" && request.mode != "reuse" && mode == "reuse" {
			return fmt.Errorf("launch configuration %q (beforeLaunch: reuse): %w", l.ID, err)
		}
		return err
	}
	if !request.managed {
		return execute(ctx)
	}
	return ownSession(ctx, p.Root, app.ID, l, stdout, execute)
}

type invocation struct {
	mode, root, activeFile, appID string
	jvmArgs                       string
	session                       string
	port                          int
	suspend                       bool
	managed                       bool
	explicitPort                  bool
	explicitSuspend               bool
	configuration, name           string
}

// parseInvocation is the boundary between a Winc manifest action and the
// launcher. It does not read a project or start a process.
func parseInvocation(args []string) (invocation, error) {
	var request invocation
	modes := []string{"test-class", "doctor", "init", "discover", "configurations", "edit-config", "complete-config", "configuration-info", "new-configuration", "copy-configuration", "default-configuration", "sessions", "run", "reuse", "debug", "stop", "compile-reload"}
	if len(args) == 0 || !slices.Contains(modes, args[0]) {
		return request, fmt.Errorf("usage: winc-spring-boot-go %s --root <workspace> [--app <id>] [--file <path>]", strings.Join(modes, "|"))
	}
	request.mode = args[0]
	flags := flag.NewFlagSet(request.mode, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&request.root, "root", ".", "Maven or Gradle workspace")
	var port, defaultPort int
	var suspend, defaultSuspend bool
	if request.mode == "debug" {
		flags.IntVar(&port, "port", 5005, "override application JDWP port")
		flags.IntVar(&defaultPort, "default-port", 5005, "editor fallback JDWP port")
		flags.BoolVar(&suspend, "suspend", false, "override waiting for a debugger before main")
		flags.BoolVar(&defaultSuspend, "default-suspend", false, "editor fallback wait setting")
	}
	if request.mode == "run" || request.mode == "debug" {
		flags.BoolVar(&request.managed, "managed", false, "manage this application or configuration as a Winc session")
		flags.StringVar(&request.jvmArgs, "jvm-args", "", "additional JVM options for this launch")
	}
	switch request.mode {
	case "configuration-info":
		// Winc can submit an empty optional choice in a read-only dialog.
		flags.StringVar(&request.configuration, "configuration", "", "show launch:<id>, app:<id> or workspace choices")
	case "new-configuration", "copy-configuration", "default-configuration",
		"run", "debug", "reuse", "compile-reload":
		flags.Func("configuration", "select launch:<id> or app:<id>", func(value string) error {
			if value == "" {
				return errors.New("select a launch configuration")
			}
			request.configuration = value
			return nil
		})
	}
	switch request.mode {
	case "new-configuration", "copy-configuration":
		flags.StringVar(&request.name, "name", "", "name of the new launch configuration")
	case "run", "debug", "reuse", "compile-reload", "test-class", "complete-config":
		flags.StringVar(&request.activeFile, "file", "", "active source file")
	}
	switch request.mode {
	case "run", "debug", "reuse", "compile-reload", "doctor", "stop":
		flags.StringVar(&request.appID, "app", "", "explicit application id")
	}
	if request.mode == "stop" {
		flags.Func("session", "running instance from sessions", func(value string) error {
			if value == "" {
				return errors.New("select a running application")
			}
			request.session = value
			return nil
		})
	}
	if err := flags.Parse(args[1:]); err != nil {
		return request, err
	}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "port":
			request.explicitPort = true
		case "suspend":
			request.explicitSuspend = true
		}
	})
	if request.mode == "debug" {
		request.port, request.suspend = defaultPort, defaultSuspend
		if request.explicitPort {
			request.port = port
		}
		if request.explicitSuspend {
			request.suspend = suspend
		}
	}
	if flags.NArg() != 0 {
		return request, fmt.Errorf("unexpected arguments to %s", request.mode)
	}
	if request.session != "" && request.appID != "" {
		return request, errors.New("choose either --session or --app")
	}
	if request.configuration != "" && (request.appID != "" || request.activeFile != "") {
		return request, errors.New("choose --configuration or an application/source")
	}
	return request, nil
}

func (a *app) enableDebug(port int, suspend bool) error {
	if port < 1024 || port > 65535 {
		return errors.New("JDWP port must be between 1024 and 65535")
	}
	for _, arg := range a.JVMArgs {
		if strings.HasPrefix(arg, "-agentlib:jdwp") || strings.HasPrefix(arg, "-Xrunjdwp") {
			return errors.New("remove the duplicate JDWP agent from jvmArgs before debugging")
		}
	}
	wait := "n"
	if suspend {
		wait = "y"
	}
	arg := fmt.Sprintf("-agentlib:jdwp=transport=dt_socket,server=y,suspend=%s,address=127.0.0.1:%d", wait, port)
	a.JVMArgs = append(a.JVMArgs, arg)
	return nil
}
