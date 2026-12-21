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
	if len(args) == 0 || (args[0] != "run" && args[0] != "reuse" && args[0] != "discover") {
		return errors.New("usage: winc-spring-boot-go discover|run|reuse --root <workspace> [--app <id>] [--file <path>]")
	}
	mode := args[0]
	flags := flag.NewFlagSet(mode, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "Maven workspace")
	var activeFile, appID string
	if mode == "run" || mode == "reuse" {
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
	return launch(ctx, p.Root, app, mode, stdout, stderr)
}
