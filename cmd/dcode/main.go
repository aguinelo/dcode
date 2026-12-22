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

	"github.com/aguinelo/dcode/internal/server"
	"github.com/aguinelo/dcode/internal/session"
	"github.com/aguinelo/dcode/internal/version"
)

const help = `usage: dcode [--scripted] [-c | -r]   open the screen in this directory
       dcode serve [--scripted] [--socket path] [--approval-timeout time]
       dcode stats [conversation | --days number]
       dcode --version

  -c, --continue   go on with the latest conversation
  -r, --resume     choose a conversation to go on with
  --scripted       answer from a fixed script instead of a model

stats says what the latest conversation of this directory used, cost and how it
went; or one conversation, by its id; or those of the last days.

The key of the model goes in DCODE_API_KEY. DCODE_MODEL chooses the model.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run executes the command line and returns the process exit code.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "serve":
			return serve(ctx, args[1:], stdout, stderr)
		case "stats":
			return stats(args[1:], time.Now(), stdout, stderr)
		case "--version":
			if len(args) > 1 {
				fmt.Fprintf(stderr, "dcode: unknown argument %q\n%s", args[1], help)
				return 2
			}
			fmt.Fprintf(stdout, "dcode %s\n", version.Version)
			return 0
		}
	}
	return screen(ctx, args, stderr)
}

// serve runs the daemon until ctx ends.
func serve(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("dcode serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	useScript := flags.Bool("scripted", false, "answer every turn from a fixed script instead of a model")
	socket := flags.String("socket", server.SocketPath(os.Getenv), "path of the unix socket")
	timeout := flags.Duration("approval-timeout", session.DefaultApprovalTimeout, "how long a question waits before the answer is no")
	if err := flags.Parse(args); err != nil {
		return 2 // flags already said why
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "dcode serve: unknown argument %q\n%s", flags.Arg(0), help)
		return 2
	}
	if *timeout <= 0 {
		fmt.Fprintf(stderr, "dcode serve: --approval-timeout has to be more than zero, not %s\n", *timeout)
		return 2
	}
	log := slog.New(slog.NewTextHandler(stderr, nil))
	model, runner, err := answerer(os.Getenv, *useScript, log)
	if err != nil {
		fmt.Fprintf(stderr, "dcode serve: %v\n", err)
		return 1
	}
	state, err := server.StateDir(os.Getenv)
	if err != nil {
		fmt.Fprintf(stderr, "dcode serve: %v\n", err)
		return 1
	}

	err = server.Run(ctx, server.Config{
		Socket:   *socket,
		StateDir: state,
		Model:    model,
		Runner:   runner,
		Log:      log,
		Ready: func() {
			who := model
			if *useScript {
				who = "scripted answers, not a model"
			}
			fmt.Fprintf(stdout, "dcode: listening on %s (%s)\n", *socket, who)
		},
		ApprovalTimeout: *timeout,
	})
	if err != nil {
		fmt.Fprintf(stderr, "dcode serve: %v\n", err)
		return 1
	}
	return 0
}
