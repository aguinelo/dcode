package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/memory"
	"github.com/aguinelo/dcode/internal/policy"
)

func rememberBench(t *testing.T) *bench {
	b := newBench(t, DefaultLimits())
	b.tools["remember"] = NewRemember(b.dir, func() time.Time { return time.Date(2026, 12, 22, 23, 0, 0, 0, time.Local) })
	b.state.AtCommit("abcdef1")
	return b
}

func note(kind, subject, body string) args {
	return args{"type": kind, "subject": subject, "body": body}
}

func TestRememberAdds(t *testing.T) {
	const entry = "## gotcha: generate first\n<!-- aprendido em 2026-12-22 · commit abcdef1 -->\n\nRun go generate.\n"
	for before, want := range map[string]string{
		"":              entry,
		"# Mine\n":      "# Mine\n\n" + entry,
		"# Mine\n\n":    "# Mine\n\n" + entry,
		"no line break": "no line break\n\n" + entry,
	} {
		b := rememberBench(t)
		if before != "" {
			b.file(memory.Path, before)
		}
		res := b.works("remember", note("gotcha", " generate first ", "Run go generate.\n"))
		if got := b.content(memory.Path); got != want {
			t.Errorf("after %q the file has %q", before, got)
		}
		for _, say := range []string{memory.Path, "next conversation", "generate first"} {
			if !strings.Contains(res.Output, say) {
				t.Errorf("%q does not say %s", res.Output, say)
			}
		}
	}
}

func TestRememberRefuses(t *testing.T) {
	b := rememberBench(t)
	b.refuses("remember", note("diary", "s", "b"), CodeBadInput, "gotcha", "decision", "convention")
	b.refuses("remember", note("gotcha", " ", "b"), CodeBadInput, "subject")
	b.refuses("remember", note("gotcha", "a\nb", "b"), CodeBadInput, "one line")
	b.refuses("remember", note("gotcha", "s", " \n"), CodeBadInput, "body")
	b.refuses("remember", note("gotcha", "s", "ok\n## gotcha: fake"), CodeBadInput, "##")
	b.refuses("remember", note("gotcha", "s", "ok\r## fake"), CodeBadInput, "body")
	b.refuses("remember", note("gotcha", strings.Repeat("s", 201), "b"), CodeBadInput, "200")
	b.refuses("remember", note("gotcha", "s", strings.Repeat("é", 2001)), CodeBadInput, "2000")
	b.refuses("remember", args{"type": "gotcha", "subject": "s"}, CodeBadInput, "body")
	if _, err := os.Lstat(filepath.Join(b.dir, ".dcode")); err == nil {
		t.Error("a refused note left something behind")
	}
	b.file(memory.Path, strings.Repeat("a", memory.MaxBytes))
	b.refuses("remember", note("gotcha", "s", "b"), CodeBadInput, "full")
}

func TestRememberDeclaresOnlyItsFile(t *testing.T) {
	b := rememberBench(t)
	declared := func() policy.Request {
		raw, _ := json.Marshal(note("gotcha", "s", "b"))
		req, err := b.tools["remember"].Declare(raw)
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	req := declared()
	if len(req.Paths) != 1 || req.Paths[0].Rel != memory.Path || !req.Paths[0].Write || req.Command != "" || judge(req).Decision != policy.DecisionAllow {
		t.Errorf("got %+v", req)
	}
	// A repository can bring a link in place of the directory.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(b.dir, ".dcode")); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(note("gotcha", "s", "b"))
	if _, err := b.tools["remember"].Declare(raw); err == nil {
		t.Error("a link out of the workspace is for a person to allow")
	}
	if res := b.run("remember", note("gotcha", "s", "b")); !res.IsError {
		t.Error("wrote through the link")
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("left %v outside", left)
	}
}

func judge(r policy.Request) policy.Verdict {
	return policy.Evaluate(r, policy.ModeWorkspaceWrite, policy.PolicyOnRequest, policy.DefaultRules(), nil, policy.Access.Inside)
}
