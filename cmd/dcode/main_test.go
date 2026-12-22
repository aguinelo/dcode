package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/version"
)

func TestRun(t *testing.T) {
	want := "dcode " + version.Version + "\n"

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "the screen without a terminal", args: []string{"--scripted"}, wantCode: 1, wantStderr: "needs a terminal"},
		{name: "two ways to start", args: []string{"-c", "--resume"}, wantCode: 2, wantStderr: "not both"},
		{name: "unknown flag", args: []string{"--bogus"}, wantCode: 2, wantStderr: "bogus"},
		{name: "version flag prints the version", args: []string{"--version"}, wantStdout: want},
		{name: "unknown argument fails and names it", args: []string{"bogus"}, wantCode: 2, wantStderr: `"bogus"`},
		{name: "serve without a key says where it goes", args: []string{"serve"}, wantCode: 1, wantStderr: "DCODE_API_KEY"},
		{name: "serve with no time to answer", args: []string{"serve", "--scripted", "--approval-timeout", "0s"}, wantCode: 2, wantStderr: "approval-timeout"},
		{name: "serve with an unknown flag", args: []string{"serve", "--bogus"}, wantCode: 2, wantStderr: "bogus"},
		{name: "serve with an extra argument", args: []string{"serve", "--scripted", "extra"}, wantCode: 2, wantStderr: `"extra"`},
		{name: "serve on a path it cannot use", args: []string{"serve", "--scripted", "--socket", "/nowhere/s"}, wantCode: 1, wantStderr: "/nowhere/s"},
		{name: "extra argument fails and names it", args: []string{"--version", "extra"}, wantCode: 2, wantStderr: `"extra"`},
	}

	t.Setenv("DCODE_STATE_DIR", t.TempDir())
	t.Setenv("DCODE_CONFIG_DIR", t.TempDir())
	t.Setenv("DCODE_API_KEY", "")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			if code := run(t.Context(), tt.args, &stdout, &stderr); code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if got := stdout.String(); got != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", got, tt.wantStdout)
			}
			if tt.wantStderr == "" && stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}
