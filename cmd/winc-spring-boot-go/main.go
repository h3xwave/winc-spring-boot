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

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := runCLI(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "winc-spring-boot-go:", err)
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			os.Exit(exit.ExitCode())
		}
		os.Exit(1)
	}
}

func runCLI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(stdout, "winc-spring-boot-go 0.1.0")
		return nil
	}
	modes := []string{"discover", "run", "reuse", "debug", "compile-reload"}
	if len(args) == 0 || !slices.Contains(modes, args[0]) {
		return fmt.Errorf("usage: winc-spring-boot-go %s --root <workspace> [--app <id>] [--file <path>]", strings.Join(modes, "|"))
	}
	mode := args[0]
	flags := flag.NewFlagSet(mode, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "Maven or Gradle workspace")
	var activeFile, appID string
	var port int
	var suspend bool
	if mode == "debug" {
		flags.IntVar(&port, "port", 5005, "local JDWP port")
		flags.BoolVar(&suspend, "suspend", false, "wait for a debugger before main")
	}
	if mode != "discover" {
		flags.StringVar(&activeFile, "file", "", "active source file")
		flags.StringVar(&appID, "app", "", "explicit application id")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments to %s", mode)
	}
	p, err := readProject(*root)
	if err != nil {
		return err
	}
	if mode == "discover" {
		for _, app := range p.Apps {
			if _, err := fmt.Fprintf(stdout, "%s\t%s\n", app.ID, app.Label); err != nil {
				return err
			}
		}
		return nil
	}
	app, err := p.selectApp(appID, activeFile)
	if err != nil {
		return err
	}
	if mode == "debug" {
		if err := app.enableDebug(port, suspend); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "[Spring Boot] JDWP localhost:%d (suspend=%t)\n", port, suspend)
	}
	if p.Gradle {
		return gradleLaunch(ctx, p.Root, app, mode, stdout, stderr)
	}
	return launch(ctx, p.Root, app, mode, stdout, stderr)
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
