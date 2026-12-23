package tools

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	t.Setenv(credential, "secret-key")
	for _, c := range []struct {
		command string
		passed  bool
		ran     bool
		says    string
	}{
		{"echo fine", true, true, "fine"},
		{"echo broken; exit 3", false, true, "exit code 3"},
		{"no-such-command-here", false, false, "not found"},
		{"sleep 20", false, true, "stopped after"},
		{"kill -9 $$", false, true, "signal"},
		{"echo $" + credential, true, true, "(no output)"},
		{"seq 1 100000; exit 1", false, true, "99999\n100000\nexit code 1"},
	} {
		limit := time.Minute
		if strings.HasPrefix(c.command, "sleep") {
			limit = 100 * time.Millisecond
		}
		got := Check(t.Context(), t.TempDir(), c.command, limit, free)
		if got.Passed != c.passed || got.Ran != c.ran || !strings.Contains(got.Output, c.says) {
			t.Errorf("%s: %+v", c.command, got)
		}
		if len(got.Output) > maxCheckOutput+200 {
			t.Errorf("%s: %d bytes", c.command, len(got.Output))
		}
	}
	if got := Check(t.Context(), t.TempDir(), "seq 1 100000; exit 1", time.Minute, free); !got.Cut || !strings.HasPrefix(got.Output, "[") {
		t.Errorf("does not say what it dropped: %.80s", got.Output)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := Check(ctx, t.TempDir(), "true", time.Minute, free); got.Passed {
		t.Error("an interrupted check passed")
	}
}
