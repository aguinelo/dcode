package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/aguinelo/dcode/internal/server"
	"github.com/aguinelo/dcode/internal/session"
	"github.com/aguinelo/dcode/internal/usage"
)

// stats writes what conversations used and how they went. It only reads the
// records, so it works with a daemon running or not.
func stats(args []string, now time.Time, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("dcode stats", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, help) }
	days := flags.Int("days", 0, "")
	if err := flags.Parse(args); err != nil {
		return 2 // flags already said why
	}
	period := false
	flags.Visit(func(*flag.Flag) { period = true })
	switch {
	case flags.NArg() > 1 || period && flags.NArg() > 0:
		fmt.Fprintf(stderr, "dcode stats: one conversation or --days, not both\n%s", help)
		return 2
	case period && (*days < 1 || *days > 36500):
		fmt.Fprintf(stderr, "dcode stats: --days has to be from 1 to 36500, not %d\n", *days)
		return 2
	}

	fail := func(err error) int {
		fmt.Fprintf(stderr, "dcode stats: %v\n", err)
		return 1
	}
	state, err := server.StateDir(os.Getenv)
	if err != nil {
		return fail(err)
	}
	dir := filepath.Join(state, "sessions")
	lang, err := language(os.Getenv)
	if err != nil {
		return fail(err)
	}
	options := usage.Options{Lang: lang, Days: *days, Zone: time.Local}
	if id := flags.Arg(0); id != "" {
		events, err := session.Read(dir, id)
		if err != nil {
			return fail(err)
		}
		c, err := usage.Read(events, time.Time{})
		if err != nil {
			return fail(err)
		}
		return write(stdout, fail, []usage.Conversation{c}, options)
	}

	workspace, err := os.Getwd()
	if err != nil {
		return fail(fmt.Errorf("find the current directory: %w", err))
	}
	logs, damaged, err := session.ReadAll(dir)
	if err != nil {
		return fail(err)
	}
	leftOut := func(err error) { fmt.Fprintf(stderr, "dcode stats: left out: %v\n", err) }
	if damaged != nil {
		leftOut(damaged)
	}
	var since time.Time
	if period {
		since = now.AddDate(0, 0, -*days)
	}
	return write(stdout, fail, usage.Select(logs, workspace, since, leftOut), options)
}

func write(w io.Writer, fail func(error) int, all []usage.Conversation, o usage.Options) int {
	if err := usage.Write(w, all, o); err != nil {
		return fail(err)
	}
	return 0
}
