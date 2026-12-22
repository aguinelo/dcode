package vcs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestChanged(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sub")
	put := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
		if _, err := Run(t.Context(), root, "", args...); err != nil {
			t.Fatal(args, err)
		}
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	put("a é.go", "one")
	put(".gitignore", "built\n")
	git("init", "-q")
	git("add", ".")
	git("commit", "-qm", "x")
	for _, c := range []struct {
		name string
		do   func()
		want bool
	}{
		{"nothing", func() {}, false},
		{"a file git ignores", func() { put("built", "x") }, false},
		{"a clean file", func() { put("a é.go", "two!") }, true},
		{"a file that was already changed", func() { put("a é.go", "three") }, true},
		{"a new file", func() { put("b.go", "x") }, true},
		{"a commit of what was there", func() { git("add", "."); git("commit", "-qm", "y") }, false},
		{"a file taken out", func() { os.Remove(filepath.Join(dir, "b.go")) }, true},
		{"a file outside the directory", func() { os.WriteFile(filepath.Join(root, "c"), nil, 0o600) }, false},
		{"a file put back", func() { git("checkout", "-q", "--", ".") }, true},
	} {
		before := Look(t.Context(), dir)
		c.do()
		if got := before.Changed(t.Context()); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestWithoutARepositoryNothingIsKnown(t *testing.T) {
	dir := t.TempDir()
	before := Look(t.Context(), dir)
	if err := os.WriteFile(filepath.Join(dir, "a"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if before.Changed(t.Context()) {
		t.Error("says that it saw a change")
	}
}
