package tools

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/sandbox"
)

func newCaged(t *testing.T) *bench {
	t.Helper()
	b := newBench(t, DefaultLimits())
	if _, err := sandbox.New(sandbox.Config{}, policy.ModeWorkspaceWrite); errors.Is(err, sandbox.ErrUnavailable) && os.Getenv("DCODE_TEST_SANDBOX") == "" {
		t.Skip(err)
	}
	b.hold(DefaultLimits(), in(policy.ModeWorkspaceWrite))
	return b
}

func TestBash_Declares(t *testing.T) {
	bash := bashTool{t.TempDir(), DefaultLimits(), Hold{}}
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
	outside := filepath.Join(elsewhere(t), "x")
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
	got := Check(t.Context(), dir, "touch ran", 10*time.Second, Hold{sandbox.Config{Backend: "broken"}, in(policy.ModeWorkspaceWrite).Mode})
	if _, err := os.Stat(filepath.Join(dir, "ran")); got.Passed || err == nil {
		t.Errorf("ran with nothing to hold it: %+v", got)
	}
}

func TestBash_OnlyReads(t *testing.T) {
	b := newCaged(t)
	b.file("a", "x")
	for name, h := range map[string]Hold{"plan": in(policy.ModeReadOnly), "nobody says": {}} {
		b.hold(DefaultLimits(), h)
		if out := b.works("bash", args{"command": "cat a; echo y > a"}).Output; !strings.HasPrefix(out, "x") || !strings.Contains(out, "only reads") || strings.Contains(out, "access set to") {
			t.Errorf("%s: the model reads %q", name, out)
		}
		if got := b.content("a"); got != "x" {
			t.Errorf("%s: the file has %q", name, got)
		}
	}
}

// The mode is of the moment the command starts, and not of the tool.
func TestBash_TheModeChanges(t *testing.T) {
	b := newCaged(t)
	mode := policy.ModeReadOnly
	b.hold(DefaultLimits(), Hold{Mode: func() policy.SandboxMode { return mode }})
	b.works("bash", args{"command": "echo x > a"})
	if _, err := os.Stat(filepath.Join(b.dir, "a")); err == nil {
		t.Error("written in a session that only reads")
	}
	mode = policy.ModeWorkspaceWrite
	if b.works("bash", args{"command": "echo x > a"}); b.content("a") != "x\n" {
		t.Error("not written after the change")
	}
}

// Whatever way each system has, git does not find what a command left for it.
func TestBash_LeavesNothingForGitToRun(t *testing.T) {
	b := newCaged(t)
	for name, in := range map[string]args{
		"ended":   {"command": "mkdir -p sub/.git/hooks && echo x > sub/.git/hooks/pre-commit"},
		"stopped": {"command": "mkdir -p late/.git/hooks; sleep 30", "timeout_seconds": 1},
	} {
		dir := map[string]string{"ended": "sub", "stopped": "late"}[name]
		raw, _ := json.Marshal(in)
		res, err := b.tools["bash"].Execute(t.Context(), raw, b.state)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(b.dir, dir, ".git")); err == nil {
			t.Errorf("%s: git would run it", name)
		}
		if _, err := os.Lstat(filepath.Join(b.dir, dir, ".git.held")); err == nil && !strings.Contains(res.Output, dir+"/.git") {
			t.Errorf("%s: the model is not told: %q", name, res.Output)
		}
	}
}

// elsewhere is a directory outside the workspace that a command can see. On
// Linux, /tmp is another one for each command.
func elsewhere(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		return t.TempDir()
	}
	dir, err := os.MkdirTemp("/var/tmp", "dcode-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}
