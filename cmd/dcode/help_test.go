package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// brokenWriter fails every write, as a closed pipe or a full disk does.
type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestRun_HelpThatCannotBeWritten(t *testing.T) {
	for name, args := range map[string][]string{
		"dcode":       {"--help"},
		"dcode stats": {"stats", "--help"},
		"dcode serve": {"serve", "--help"},
	} {
		t.Run(name, func(t *testing.T) {
			var stderr bytes.Buffer

			if code := run(t.Context(), args, brokenWriter{}, &stderr); code != 1 {
				t.Errorf("exit code = %d, want 1", code)
			}
			if got, want := stderr.String(), name+": write the help: disk full\n"; got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

func TestRun_Help(t *testing.T) {
	const serveOption = "-approval-timeout" // serve lists its own options
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string // empty means nothing at all
		wantStderr []string
	}{
		{name: "dcode", args: []string{"--help"}, wantStdout: help},
		{name: "dcode, short", args: []string{"-h"}, wantStdout: help},
		{name: "stats", args: []string{"stats", "--help"}, wantStdout: help},
		{name: "serve", args: []string{"serve", "--help"}, wantStdout: serveOption},
		{name: "dcode with a wrong option", args: []string{"--bogus"}, wantCode: 2, wantStderr: []string{"bogus", help}},
		{name: "stats with a wrong option", args: []string{"stats", "--bogus"}, wantCode: 2, wantStderr: []string{"bogus", help}},
		{name: "serve with a wrong option", args: []string{"serve", "--bogus"}, wantCode: 2, wantStderr: []string{"bogus", serveOption}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			if code := run(t.Context(), tt.args, &stdout, &stderr); code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if got := stdout.String(); !strings.Contains(got, tt.wantStdout) || (tt.wantStdout == "") != (got == "") {
				t.Errorf("stdout = %q, want %q", got, tt.wantStdout)
			}
			if len(tt.wantStderr) == 0 && stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			for _, want := range tt.wantStderr {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr = %q, want it to contain %q", stderr.String(), want)
				}
			}
		})
	}
}
