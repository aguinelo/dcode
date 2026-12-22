package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGateVerify(t *testing.T) {
	script, err := filepath.Abs("gate-verify.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	run := func(stdin, name string, args ...string) (string, error) {
		cmd := exec.Command(name, args...)
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(stdin)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	git := func(stdin string, args ...string) string {
		t.Helper()
		out, err := run(stdin, "git", args...)
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return out
	}
	git("", "init", "-q")
	if out, err := run("", "sh", script); err == nil {
		t.Errorf("no commit: %s", out)
	}
	git("", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "x")
	commit, tree := git("", "rev-parse", "HEAD"), git("", "rev-parse", "HEAD^{tree}")
	if out, err := run("", "sh", script); err == nil || !strings.Contains(out, "no evidence") {
		t.Errorf("no evidence: %v, %s", err, out)
	}
	good := "gate 1\ncommit " + commit + "\ntree " + tree + "\npass macos 9s\npass linux 10s\npass secrets 1s\n\n# macos\nok x\n"
	for _, c := range []struct{ name, evidence, says string }{
		{"good", good, ""},
		{"another format", strings.Replace(good, "gate 1", "gate 2", 1), "format"},
		{"another commit", strings.Replace(good, commit, strings.Repeat("a", 40), 1), "another commit"},
		{"other files", strings.Replace(good, tree, strings.Repeat("a", 40), 1), "other files"},
		{"a failure", strings.Replace(good, "pass linux", "fail linux", 1), "linux"},
		{"both", strings.Replace(good, "pass linux", "fail linux 1s\npass linux", 1), "linux failed"},
		{"one missing", strings.Replace(good, "pass secrets 1s\n", "", 1), "secrets"},
		{"a pass only in the log", strings.Replace(good, "pass macos 9s\n", "", 1) + "pass macos 9s\n", "macos"},
	} {
		blob := git(c.evidence, "hash-object", "-w", "--stdin")
		files := git("100644 blob "+blob+"\tgate.txt\n", "mktree")
		git("", "update-ref", "refs/gate/"+commit, git("", "commit-tree", "-m", "x", files))
		out, err := run("", "sh", script, commit)
		if (err == nil) != (c.says == "") || !strings.Contains(out, c.says) {
			t.Errorf("%s: %v, %s", c.name, err, out)
		}
	}
}
