// Command dcode is an agentic coding harness.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aguinelo/dcode/internal/scripted"
	"github.com/aguinelo/dcode/internal/server"
	"github.com/aguinelo/dcode/internal/version"
)

const usage = "usage: dcode [--version]\n       dcode serve --scripted [--socket path]\n"

// scriptDelay is slow enough for a person to see the text arrive.
const scriptDelay = 60 * time.Millisecond

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run executes the command line and returns the process exit code.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "serve" {
		return serve(ctx, args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "--version" {
		args = args[1:]
	}
	if len(args) > 0 {
		fmt.Fprintf(stderr, "dcode: unknown argument %q\n%s", args[0], usage)
		return 2
	}

	fmt.Fprintf(stdout, "dcode %s\n", version.Version)
	return 0
}

// serve runs the daemon until ctx ends.
func serve(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("dcode serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	useScript := flags.Bool("scripted", false, "answer every turn from a fixed script instead of a model")
	socket := flags.String("socket", server.SocketPath(os.Getenv), "path of the unix socket")
	if err := flags.Parse(args); err != nil {
		return 2 // flags already said why
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "dcode serve: unknown argument %q\n%s", flags.Arg(0), usage)
		return 2
	}
	if !*useScript {
		fmt.Fprint(stderr, "dcode serve: no model is supported yet; use --scripted to serve a fixed script\n")
		return 2
	}
	state, err := server.StateDir(os.Getenv)
	if err != nil {
		fmt.Fprintf(stderr, "dcode serve: %v\n", err)
		return 1
	}

	err = server.Run(ctx, server.Config{
		Socket:   *socket,
		StateDir: state,
		Model:    scripted.Model,
		Runner:   scripted.Runner{Delay: scriptDelay},
		Log:      slog.New(slog.NewTextHandler(stderr, nil)),
		Ready: func() {
			fmt.Fprintf(stdout, "dcode: listening on %s (scripted answers, not a model)\n", *socket)
		},
	})
	if err != nil {
		fmt.Fprintf(stderr, "dcode serve: %v\n", err)
		return 1
	}
	return 0
}
