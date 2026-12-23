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
		"sub/.git/config": DecisionEscalate, "sub/.Git/new": DecisionEscalate, ".git/hooks/x": DecisionEscalate,
		"other/hooks/x": DecisionEscalate, "kept/hooks/x": DecisionEscalate, "sub/git/x": DecisionAllow, "keptnot": DecisionAllow,
	} {
		a, err := Resolve(ws, path)
		if err != nil {
			t.Fatal(err)
		}
		a.Write = true
		if got := decide(Request{Paths: []Access{a}}).Decision; got != want {
			t.Errorf("write of %s: %s, want %s", path, got, want)
		}
	}
}
