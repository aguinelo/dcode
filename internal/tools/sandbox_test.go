package tools

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/sandbox"
)

func newCaged(t *testing.T) *bench {
	t.Helper()
	b := newBench(t, DefaultLimits())
	cage := &sandbox.Config{}
	if _, err := sandbox.New(*cage, policy.ModeWorkspaceWrite); errors.Is(err, sandbox.ErrUnavailable) {
		t.Skip(err)
	}
	for _, tool := range New(b.dir, DefaultLimits(), cage) {
		b.tools[tool.Name()] = tool
	}
	return b
}

func TestBash_Declares(t *testing.T) {
	bash := bashTool{t.TempDir(), DefaultLimits(), &sandbox.Config{}}
	for access, want := range map[string]struct {
		network bool
		paths   int
	}{"": {}, "workspace": {}, "network": {true, 0}, "full": {true, 1}} {
		raw, _ := json.Marshal(args{"command": "x", "access": access})
		got, err := bash.Declare(raw)
		if err != nil || got.Network != want.network || len(got.Paths) != want.paths {
			t.Errorf("%q: %+v, %v", access, got, err)
		}
	}
	if _, err := bash.Declare(json.RawMessage(`{"command":"x","access":"all"}`)); err == nil {
		t.Error("an access that does not exist")
	}
	if with, without := string(bash.Schema()), string(bashTool{lim: DefaultLimits()}.Schema()); !strings.Contains(with, "access") || strings.Contains(without, "access") || !json.Valid([]byte(with)) {
		t.Errorf("schemas %s and %s", with, without)
	}
}

func TestBash_InTheSandbox(t *testing.T) {
	b := newCaged(t)
	t.Setenv("DCODE_API_KEY", "sk-secret")
	if out := b.works("bash", args{"command": "echo x > a; cat a; echo $DCODE_API_KEY; cat <<< y"}).Output; out != "x\n\ny" {
		t.Errorf("got %q", out)
	}
	temp := b.works("bash", args{"command": "touch $TMPDIR/x && printf %s $TMPDIR"}).Output
	if _, err := os.Stat(temp); !strings.HasPrefix(temp, "/tmp/dcode-run-") || err == nil {
		t.Errorf("%s: %v", temp, err)
	}
	outside := filepath.Join(t.TempDir(), "x")
	if out := b.works("bash", args{"command": "echo x > '" + outside + "'"}).Output; !strings.Contains(out, "access set to") {
		t.Errorf("the model is not told what to do: %q", out)
	}
	if out := b.works("bash", args{"command": "exit 1"}).Output; strings.Contains(out, "access") {
		t.Errorf("a failure that is not of the sandbox: %q", out)
	}
	if out := b.works("bash", args{"command": "echo x > '" + outside + "'", "access": "full"}).Output; out != "(no output)" {
		t.Errorf("what a person allowed: %q", out)
	}
}

func TestBash_NoSandboxNoCommand(t *testing.T) {
	dir := t.TempDir()
	got := Check(t.Context(), dir, "touch ran", 10*time.Second, &sandbox.Config{Backend: "broken"})
	if _, err := os.Stat(filepath.Join(dir, "ran")); got.Passed || err == nil {
		t.Errorf("ran with nothing to hold it: %+v", got)
	}
}
