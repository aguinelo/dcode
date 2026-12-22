package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func workspace(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestResolve(t *testing.T) {
	ws, outside := workspace(t), workspace(t)
	if err := os.MkdirAll(filepath.Join(ws, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"in": filepath.Join(ws, "real"), "out": outside, "lost": filepath.Join(outside, "new")} {
		if err := os.Symlink(to, filepath.Join(ws, link)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ name, path, want, rel string }{
		{"relative", "a.txt", filepath.Join(ws, "a.txt"), "a.txt"},
		{"absolute", filepath.Join(ws, "a.txt"), filepath.Join(ws, "a.txt"), "a.txt"},
		{"the workspace", ".", ws, "."},
		{"new directories", "x/y/z", filepath.Join(ws, "x/y/z"), "x/y/z"},
		{"link inside", "in/a", filepath.Join(ws, "real/a"), "real/a"},
		{"link outside", "out/a", filepath.Join(outside, "a"), ""},
		{"dangling link outside", "lost", filepath.Join(outside, "new"), ""},
		{"parent", "../b", filepath.Join(filepath.Dir(ws), "b"), ""},
		{"parent through a link", "in/../a", filepath.Join(ws, "a"), "a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Resolve(ws, c.path)
			if err != nil {
				t.Fatal(err)
			}
			if got.Path != c.want || got.Rel != c.rel {
				t.Errorf("got %q, %q; want %q, %q", got.Path, got.Rel, c.want, c.rel)
			}
		})
	}
}

func TestResolveFails(t *testing.T) {
	ws := workspace(t)
	if err := os.Symlink("loop", filepath.Join(ws, "loop")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "loop", "loop/a", "file/a", "a\x00b"} {
		got, err := Resolve(ws, path)
		if err == nil {
			t.Errorf("Resolve(%q) = %v, want an error", path, got)
		} else if strings.Contains(err.Error(), ws) {
			t.Errorf("the model would read a path of this machine: %v", err)
		}
	}
	if _, err := Resolve(filepath.Join(ws, "missing"), "a"); err == nil {
		t.Error("a workspace that does not exist was accepted")
	}
}

func TestEvaluate(t *testing.T) {
	in, out := Access{Path: "/w/a", Rel: "a"}, Access{Path: "/etc/passwd"}
	write := func(a Access) Access { a.Write = true; return a }
	hook := Access{Path: "/w/.git/hooks/x", Rel: ".git/hooks/x"}
	for _, c := range []struct {
		name string
		req  Request
		want Decision
	}{
		{"read inside", Request{Paths: []Access{in}}, DecisionAllow},
		{"write inside", Request{Paths: []Access{write(in)}}, DecisionAllow},
		{"read outside", Request{Paths: []Access{out}}, DecisionDeny},
		{"write outside", Request{Paths: []Access{write(out)}}, DecisionDeny},
		{"one of two outside", Request{Paths: []Access{in, out}}, DecisionDeny},
		{"read of git's files", Request{Paths: []Access{hook}}, DecisionAllow},
		{"write of git's files", Request{Paths: []Access{write(hook)}}, DecisionDeny},
		{"the same in other case", Request{Paths: []Access{{Path: "/w/.GIT/x", Rel: ".GIT/x", Write: true}}}, DecisionDeny},
		{"a name that only starts like it", Request{Paths: []Access{{Path: "/w/.gitignore", Rel: ".gitignore", Write: true}}}, DecisionAllow},
		{"command", Request{Command: "ls"}, DecisionEscalate},
		{"command that names a path outside", Request{Command: "ls", Paths: []Access{out}}, DecisionDeny},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := Evaluate(c.req)
			if got.Decision != c.want {
				t.Errorf("got %s, want %s", got.Decision, c.want)
			}
			if (got.Reason == "") != (c.want == DecisionAllow) {
				t.Errorf("reason %q for %s", got.Reason, got.Decision)
			}
		})
	}
}

// Git runs what is in its directory, wherever that is and whatever it is called.
func TestGitFilesAreFoundUnderAnyName(t *testing.T) {
	ws := workspace(t)
	for _, dir := range []string{"sub/.git", "kept/hooks"} {
		if err := os.MkdirAll(filepath.Join(ws, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{".git": "kept", "other": ".git"} {
		if err := os.Symlink(to, filepath.Join(ws, link)); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]Decision{
		"sub/.git/config": DecisionDeny, "sub/.Git/new": DecisionDeny, ".git/hooks/x": DecisionDeny,
		"other/hooks/x": DecisionDeny, "kept/hooks/x": DecisionDeny, "sub/git/x": DecisionAllow, "keptnot": DecisionAllow,
	} {
		a, err := Resolve(ws, path)
		if err != nil {
			t.Fatal(err)
		}
		a.Write = true
		if got := Evaluate(Request{Paths: []Access{a}}).Decision; got != want {
			t.Errorf("write of %s: %s, want %s", path, got, want)
		}
	}
}
