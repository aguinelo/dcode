package textfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestRead(t *testing.T) {
	outer := t.TempDir()
	dir := filepath.Join(outer, "project")
	put := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(os.Mkdir(dir, 0o700), os.WriteFile(filepath.Join(outer, "secret"), []byte("private"), 0o600)); err != nil {
		t.Fatal(err)
	}
	put("full", "12345")
	put("long", "123456")
	put("binary", "a\xff")
	if err := errors.Join(
		os.Symlink("full", filepath.Join(dir, "link")), os.Symlink("../secret", filepath.Join(dir, "out")), os.Symlink("none", filepath.Join(dir, "dangling")),
		os.Mkdir(filepath.Join(dir, "dir"), 0o700), syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600),
	); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, c := range []struct{ name, want, wrong string }{
		{"full", "12345", ""}, {"link", "12345", ""}, {"missing", "", ""}, {"no/such/directory", "", ""},
		{"long", "", "limit is 5"}, {"binary", "", "UTF-8"}, {"out", "", "outside"}, {"dangling", "", "missing"},
		{"dir", "", "not a file"}, {"pipe", "", "not a file"}, {"full/x", "", "directory"},
	} {
		got, err := Read(root.FS(), c.name, 5)
		if got != c.want || (err != nil) != (c.wrong != "") || err != nil && !strings.Contains(err.Error(), c.wrong) {
			t.Errorf("%s: %q, %v", c.name, got, err)
		}
	}
}

// failing has a file that looks fine and cannot be read.
type failing struct{ fs.FS }

func (f failing) ReadFile(string) ([]byte, error) { return nil, errors.New("the disk is broken") }

func TestReadSaysWhenTheDiskFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(failing{os.DirFS(dir)}, "a", 5); err == nil || !strings.Contains(err.Error(), "disk") {
		t.Errorf("%v", err)
	}
}
