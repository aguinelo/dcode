package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/policy"
)

type bench struct {
	t     *testing.T
	dir   string
	state *State
	tools map[string]Tool
}

func newBench(t *testing.T, lim Limits) *bench {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := &bench{t: t, dir: dir, state: NewState(), tools: map[string]Tool{}}
	b.hold(lim, free)
	return b
}

// free holds nothing, for the tests of what the sandbox has no part in.
var free = in(policy.ModeFullAccess)

func in(mode policy.SandboxMode) Hold {
	return Hold{Mode: func() policy.SandboxMode { return mode }}
}

func (b *bench) hold(lim Limits, h Hold) {
	for _, tool := range New(b.dir, lim, h) {
		b.tools[tool.Name()] = tool
	}
}

func (b *bench) file(name, content string) {
	b.t.Helper()
	path := filepath.Join(b.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) content(name string) string {
	b.t.Helper()
	data, err := os.ReadFile(filepath.Join(b.dir, name))
	if err != nil {
		b.t.Fatal(err)
	}
	return string(data)
}

type args map[string]any

func (b *bench) run(tool string, in args) Result {
	b.t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		b.t.Fatal(err)
	}
	res, err := b.tools[tool].Execute(b.t.Context(), raw, b.state)
	if err != nil {
		b.t.Fatalf("%s: %v", tool, err)
	}
	if strings.Contains(res.Output, b.dir) {
		b.t.Errorf("%s gives the model a path of this machine: %s", tool, res.Output)
	}
	if res.Truncated != (res.Remaining > 0) {
		b.t.Errorf("%s: truncated %v with %d remaining", tool, res.Truncated, res.Remaining)
	}
	return res
}

func (b *bench) works(tool string, in args) Result {
	b.t.Helper()
	res := b.run(tool, in)
	if res.IsError {
		b.t.Fatalf("%s failed with %s: %s", tool, res.Code, res.Output)
	}
	return res
}

// refuses checks the code of a failure and that its text says each of says.
func (b *bench) refuses(tool string, in args, code string, says ...string) Result {
	b.t.Helper()
	res := b.run(tool, in)
	if !res.IsError || res.Code != code {
		b.t.Fatalf("%s: got code %q, error %v (%s); want %q", tool, res.Code, res.IsError, res.Output, code)
	}
	for _, s := range says {
		if !strings.Contains(res.Output, s) {
			b.t.Errorf("%s: %q does not say %q", tool, res.Output, s)
		}
	}
	return res
}
