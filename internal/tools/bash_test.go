package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBash(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.file("a.txt", "")
	for _, c := range []struct{ name, command, want string }{
		{"in the workspace", "ls", "a.txt"},
		{"both outputs", "echo out; echo err >&2", "out\nerr"},
		{"nothing to say", "true", "(no output)"},
		{"exit code", "echo bad; exit 3", "bad\nexit code 3"},
		{"only an exit code", "false", "exit code 1"},
		{"no input to wait for", "cat", "(no output)"},
		{"a signal", "kill -9 $$", "ended by signal: killed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := b.works("bash", args{"command": c.command}).Output; got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// It asks about two variables only: printing them all would put the secrets of
// whoever runs the tests in the output of a failure.
func TestBashHidesTheCredential(t *testing.T) {
	t.Setenv("DCODE_API_KEY", "sentinel-key")
	t.Setenv("DCODE_TEST_OTHER", "kept")
	b := newBench(t, DefaultLimits())
	if out := b.works("bash", args{"command": `echo "[$DCODE_API_KEY][$DCODE_TEST_OTHER]"`}).Output; out != "[][kept]" {
		t.Errorf("got %s", out)
	}
}

func TestBashCutsLongOutput(t *testing.T) {
	lim := DefaultLimits()
	lim.MaxToolOutput = 5
	b := newBench(t, lim)
	res := b.works("bash", args{"command": "printf 'ééééé'; exit 2"})
	if want := "éé\n[6 more bytes dropped, keeping the first 4]\nexit code 2"; res.Output != want || res.Remaining != 6 {
		t.Errorf("got %q and %d remaining, want %q", res.Output, res.Remaining, want)
	}
}

func TestBashTimeout(t *testing.T) {
	b := newBench(t, DefaultLimits())
	start := time.Now()
	res := b.refuses("bash", args{"command": "echo started; sleep 30 & sleep 30", "timeout_seconds": 1}, CodeTimeout, "started", "1s", "timeout_seconds")
	if res.Truncated {
		t.Error("a timeout is not truncation")
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
	b.refuses("bash", args{"command": "true", "timeout_seconds": 100000}, CodeBadInput, "timeout_seconds")
	b.refuses("bash", args{"command": "true", "timeout_seconds": -1}, CodeBadInput, "timeout_seconds")
}

// What a command leaves running ends with it, or it would outlive the turn
// with nobody watching.
func TestBashLeavesNothingRunning(t *testing.T) {
	b := newBench(t, DefaultLimits())
	b.works("bash", args{"command": "(sleep 1; touch late) >/dev/null 2>&1 &"})
	time.Sleep(1500 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(b.dir, "late")); err == nil {
		t.Error("a process outlived its command")
	}
}

func TestBashInterrupted(t *testing.T) {
	b := newBench(t, DefaultLimits())
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	res, err := b.tools["bash"].Execute(ctx, json.RawMessage(`{"command":"echo done > f; echo said; sleep 30"}`), b.state)
	if err != nil || !res.IsError || !strings.Contains(res.Output, "said") || !strings.Contains(res.Output, "interrupted") {
		t.Errorf("got %+v, %v", res, err)
	}
}
