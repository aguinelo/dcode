package sandbox

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestGuard(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	at := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
	write := func(content string, parts ...string) {
		t.Helper()
		path := at(parts...)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ref", ".git", "HEAD")
	write("", ".git", "config")
	write("", ".git", "refs", "heads", "config")
	write("ref", ".git", "modules", "lib", "dep", "HEAD")
	write("", ".git", "modules", "lib", "dep", "config")
	write("gitdir: ../.git/modules/lib/dep\n", "dep", ".git")
	write("", "apart", "config")
	write("gitdir: ../apart", "far", ".git")
	write("gitdir: /elsewhere", "out", ".git")
	write("x", "src", "config")

	before, err := newGuard(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{at(".git"), at(".git/config"), at(".git/modules/lib/dep/config"), at("dep/.git"), at("apart/config"), at("far/.git")} {
		if !slices.Contains(before.paths, want) {
			t.Errorf("nothing about %s in %q", want, before.paths)
		}
	}
	for _, not := range []string{at("src/config"), at(".git/refs/heads/config")} {
		if slices.Contains(before.paths, not) {
			t.Errorf("%s is the work of the person", not)
		}
	}
	if held, err := before.settle(); err != nil || len(held) != 0 {
		t.Errorf("nothing changed: %q, %v", held, err)
	}

	// Moving what was there is work.
	if err := os.Rename(at("dep"), at("moved")); err != nil {
		t.Fatal(err)
	}
	write("evil", ".git", "commondir")
	write("evil", ".git", "hooks", "pre-commit")
	write("evil", "new", ".git", "config")
	write("evil", "deep", "in", ".git")
	write("evil", ".git", "worktrees", "w", "gitdir")
	if err := os.Chmod(at("deep"), 0o300); err != nil { // can be entered, and not listed
		t.Fatal(err)
	}
	held, err := before.settle()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".git/commondir", ".git/hooks", ".git/worktrees/w/gitdir", "deep/in/.git", "new/.git"}
	slices.Sort(held)
	if !slices.Equal(held, want) {
		t.Errorf("held %q, and not %q", held, want)
	}
	for _, path := range want {
		if _, err := os.Lstat(at(path)); err == nil {
			t.Errorf("%s is still there", path)
		}
		if _, err := os.Lstat(at(path + ".held")); err != nil {
			t.Error(err)
		}
	}
	// A second one does not take the place of the first.
	write("evil", "new", ".git", "config")
	if held, err := before.settle(); err != nil || len(held) != 1 {
		t.Errorf("%q, %v", held, err)
	}
	if _, err := os.Lstat(at("new/.git.held2")); err != nil {
		t.Error(err)
	}
	if _, err := newGuard(at("none")); err == nil {
		t.Error("a workspace that does not exist has nothing to guard")
	}
}
