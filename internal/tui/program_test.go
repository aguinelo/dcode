package tui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// runProgram runs the real program on pipes instead of a terminal.
func runProgram(t *testing.T, ctx context.Context, look Look, gone <-chan error) (in io.Writer, out *bytes.Buffer, done <-chan error) {
	t.Helper()
	r, w := io.Pipe()
	t.Cleanup(func() { w.Close() })
	out = &bytes.Buffer{} // read only after done
	result := make(chan error, 1)
	go func() {
		result <- Run(ctx, Options{Daemon: newFakeDaemon(), Workspace: workspace, Version: "1.2.3", Lang: "en", Look: look, Gone: gone},
			tea.WithInput(r), tea.WithOutput(out), tea.WithWindowSize(100, 30), tea.WithoutSignals())
	}()
	return w, out, result
}

func finish(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("the program did not end")
		return nil
	}
}

func TestRun_DrawsAndQuits(t *testing.T) {
	t.Parallel()
	for _, color := range []bool{true, false} {
		in, out, done := runProgram(t, t.Context(), Look{Color: color}, nil)
		time.Sleep(200 * time.Millisecond) // a few frames
		io.WriteString(in, "\x04")
		if err := finish(t, done); err != nil {
			t.Errorf("Run = %v", err)
		}
		if !strings.Contains(out.String(), "ask for a change") {
			t.Errorf("nothing was drawn: %q", out.String())
		}
		if got := strings.Contains(out.String(), "\x1b[36m"); got != color {
			t.Errorf("color %v, but the output has it: %v", color, got)
		}
	}
}

func TestRun_SaysWhyItEnded(t *testing.T) {
	t.Parallel()
	gone := make(chan error, 1)
	gone <- errors.New("socket vanished")
	_, _, done := runProgram(t, t.Context(), Look{}, gone)
	if err := finish(t, done); err == nil || !strings.Contains(err.Error(), "socket vanished") {
		t.Errorf("Run = %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	_, _, done = runProgram(t, ctx, Look{}, nil)
	cancel()
	if err := finish(t, done); err != nil {
		t.Errorf("Run after being told to stop = %v", err)
	}
}
