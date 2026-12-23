package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/aguinelo/dcode/internal/client"
	"github.com/aguinelo/dcode/internal/server"
	"github.com/aguinelo/dcode/internal/tui"
	"github.com/aguinelo/dcode/internal/version"
)

// screen opens the terminal client on the current directory.
func screen(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("dcode", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprint(flags.Output(), help) }
	useScript := flags.Bool("scripted", false, "")
	var last, choose bool
	for _, name := range []string{"c", "continue"} {
		flags.BoolVar(&last, name, false, "")
	}
	for _, name := range []string{"r", "resume"} {
		flags.BoolVar(&choose, name, false, "")
	}
	if code, ok := parse(flags, args, stdout, stderr); !ok {
		return code
	}
	start := tui.StartNew
	switch {
	case flags.NArg() > 0:
		fmt.Fprintf(stderr, "dcode: unknown argument %q\n%s", flags.Arg(0), help)
		return 2
	case last && choose:
		fmt.Fprintf(stderr, "dcode: use -c or -r, not both\n%s", help)
		return 2
	case last:
		start = tui.StartLast
	case choose:
		start = tui.StartChoosing
	}

	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		fmt.Fprint(stderr, "dcode: the screen needs a terminal\n")
		return 1
	}
	workspace, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "dcode: find the current directory: %v\n", err)
		return 1
	}
	lang, err := language(os.Getenv)
	if err != nil {
		fmt.Fprintf(stderr, "dcode: %v\n", err)
		return 1
	}
	d, err := connect(ctx, server.SocketPath(os.Getenv), *useScript)
	if err != nil {
		fmt.Fprintf(stderr, "dcode: %v\n", err)
		return 1
	}
	err = tui.Run(ctx, tui.Options{
		Daemon: d.client, Workspace: workspace, Place: place(workspace), Version: version.Version,
		Lang: lang, Look: tui.DetectLook(os.Getenv), Start: start, Gone: d.gone,
		NoVerbs: !tui.ActivityVerbs(os.Getenv),
	})
	code := 0
	if err != nil {
		fmt.Fprintf(stderr, "dcode: %v\n", err)
		code = 1
	}
	if err := d.stop(); err != nil {
		fmt.Fprintf(stderr, "dcode: stop the daemon: %v\n", err)
		code = 1
	}
	return code
}

// place writes a path as a person would, from their home directory.
func place(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return filepath.Join("~", rest)
	}
	return path
}

// daemon is the one the screen talks to: already running, or inside this
// program.
type daemon struct {
	client *client.Client
	gone   <-chan error // why the inside one ended by itself; nil for another process
	stop   func() error
}

// connect finds the daemon on socket. If there is none it starts one that
// lives as long as this program.
func connect(ctx context.Context, socket string, useScript bool) (*daemon, error) {
	d := &daemon{client: client.New(socket), stop: func() error { return nil }}
	if d.client.Alive(ctx) {
		return d, nil
	}
	// Before anything is created: without a key there is nothing to run.
	if _, err := answerer(os.Getenv, socket, useScript, slog.New(slog.DiscardHandler)); err != nil {
		return nil, err
	}
	state, err := server.StateDir(os.Getenv)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(state, 0o700); err != nil {
		return nil, fmt.Errorf("create the state directory: %w", err)
	}
	// The screen owns the terminal, so what the daemon logs goes to a file.
	log, err := os.OpenFile(filepath.Join(state, "daemon.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the daemon log: %w", err)
	}
	logger := slog.New(slog.NewTextHandler(log, nil))
	answers, err := answerer(os.Getenv, socket, useScript, logger)
	if err != nil {
		log.Close()
		return nil, err
	}

	running, cancel := context.WithCancel(context.WithoutCancel(ctx)) // the screen stops first
	ready, ended, gone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var result error // set before ended closes
	go func() {
		result = server.Run(running, server.Config{
			Socket: socket, StateDir: state, Model: answers.model, Runner: answers.runner, Mode: answers.mode, Log: logger, Ready: func() { close(ready) },
		})
		log.Close()
		gone <- result
		close(ended)
	}()
	select {
	case <-ready:
	case <-ended:
		cancel()
		return nil, result
	}
	d.gone = gone
	d.stop = func() error {
		alone := false
		select {
		case <-ended:
			alone = true // the screen already said why
		default:
		}
		cancel()
		<-ended
		if alone {
			return nil
		}
		return result
	}
	return d, nil
}
