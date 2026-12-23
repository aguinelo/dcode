package loop

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aguinelo/dcode/internal/policy"
	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/provider"
	"github.com/aguinelo/dcode/internal/sandbox"
)

// inSandbox skips where the system cannot hold a command.
func inSandbox(t *testing.T, cfg Config) Config {
	t.Helper()
	cfg.Mode = policy.ModeWorkspaceWrite
	if _, err := sandbox.New(cfg.Sandbox, cfg.Mode); errors.Is(err, sandbox.ErrUnavailable) && os.Getenv("DCODE_TEST_SANDBOX") == "" {
		t.Skip(err)
	}
	return cfg
}

func TestSandbox_WorkInTheProjectAsksNothing(t *testing.T) {
	s := &script{answers: [][]provider.StreamEvent{runs("1", "echo x > a"), writes("2", "ok"), says("done")}}
	b := newBenchWith(t, s, inSandbox(t, checkedBy(wantsOK)))
	events := b.turn("go")
	if got := checks(t, events); asked(events) != 0 || len(got) != 1 || len(got[0].Met) != 1 || !results(t, events)[0].OK {
		t.Errorf("asked %d times, checks %+v, results %+v", asked(events), got, results(t, events))
	}
	if system := s.requests[0].Messages[0].Text; !strings.Contains(system, "run in a sandbox") {
		t.Errorf("the model is told %q", system)
	}
}

func TestSandbox_WhatAsks(t *testing.T) {
	outside := elsewhere(t)
	made := filepath.Join(outside, "made")
	for name, c := range map[string]struct {
		call          provider.StreamEvent
		about, answer string
		wrote         bool
	}{
		"network":        {calls("c", "bash", in{"command": "echo hi", "access": "network"}), protocol.BoundaryNetwork, "hi", false},
		"full":           {calls("c", "bash", in{"command": "echo hi > " + made, "access": "full"}), protocol.BoundaryWrite, "", true},
		"a rule":         {calls("c", "bash", in{"command": "rm -rf nothing"}), protocol.BoundaryRule, "", false},
		"write outside":  {calls("c", "write", in{"path": made, "content": "x"}), protocol.BoundaryWrite, "", true},
		"read outside":   {calls("c", "read", in{"path": filepath.Join(outside, "there")}), protocol.BoundaryRead, "seen", false},
		"read a secret":  {calls("c", "read", in{"path": ".env"}), protocol.BoundaryRuleRead, "KEY", false},
		"write a secret": {calls("c", "write", in{"path": ".env.local", "content": "x"}), protocol.BoundaryRuleWrite, "", false},
	} {
		for _, yes := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				b := newBenchWith(t, &script{answers: [][]provider.StreamEvent{answer(c.call, done("1")), says("done")}}, inSandbox(t, Config{}))
				b.write(".env", "KEY=1")
				os.Remove(made)
				if err := os.WriteFile(filepath.Join(outside, "there"), []byte("seen"), 0o600); err != nil {
					t.Fatal(err)
				}
				events := b.answering("go", yes)
				var q protocol.ApprovalRequest
				for _, e := range events {
					if e.Type == protocol.EventApprovalRequired {
						q = payload[protocol.ApprovalRequest](t, e)
					}
				}
				if q.BoundaryCrossed != c.about || (q.Command == "") == (q.Path == "") {
					t.Errorf("question %+v", q)
				}
				r := results(t, events)[0]
				if r.OK != yes || yes && !strings.Contains(r.Output, c.answer) {
					t.Errorf("answered %v: %+v", yes, r)
				}
				if _, err := os.Stat(made); (err == nil) != (yes && c.wrote) {
					t.Errorf("answered %v, and the file: %v", yes, err)
				}
			})
		}
	}
}

// One yes is for one file and one call.
func TestSandbox_AYesOpensNothingElse(t *testing.T) {
	outside := elsewhere(t)
	first, second := filepath.Join(outside, "a"), filepath.Join(outside, "b")
	b := newBenchWith(t, &script{answers: [][]provider.StreamEvent{
		answer(calls("1", "write", in{"path": first, "content": "x"}), done("1")),
		answer(calls("2", "write", in{"path": second, "content": "x"}), done("2")),
		answer(calls("3", "bash", in{"command": "echo x > " + second}), done("3")), says("done"),
	}}, inSandbox(t, Config{}))
	r := results(t, b.answering("go", true, false))
	if !r[0].OK || r[1].OK || !strings.Contains(r[0].Output, "created /") || !strings.Contains(r[2].Output, "access set to") {
		t.Errorf("results %+v", r)
	}
	if _, err := os.Stat(second); err == nil {
		t.Error("the second file was written")
	}
}

func TestSandbox_NoneNoSession(t *testing.T) {
	_, err := New(Config{Model: model, Provider: &script{}, Mode: policy.ModeWorkspaceWrite, Sandbox: sandbox.Config{Backend: "broken"}})
	if !errors.Is(err, sandbox.ErrUnavailable) {
		t.Errorf("started without what was to hold it: %v", err)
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
