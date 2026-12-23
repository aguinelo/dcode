package sandbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// runs is what git reads, in a directory of its own, to know what to run or
// where to look for that.
var runs = []string{"config", "config.worktree", "hooks", "commondir", "gitdir"}

// guard is all in a workspace that says what git runs, as it was before a
// command. A mount keeps what is there; it cannot keep what is not there from
// being made, so that is looked for once the command has ended.
type guard struct {
	root  string
	dirs  []string // the directories of git
	paths []string // the entries named .git, and what runs in the directories
	known []fs.FileInfo
}

// newGuard looks for it in root, which is free of links.
func newGuard(root string) (*guard, error) {
	g := &guard{root: root}
	return g, g.look(false)
}

func (g *guard) note(path string) {
	info, err := os.Lstat(path)
	if err != nil || slices.Contains(g.paths, path) {
		return // not there, which is an answer
	}
	g.paths, g.known = append(g.paths, path), append(g.known, info)
}

// look walks the workspace. With open it also enters the directories that were
// closed to listing: git can use what is in them by name.
func (g *guard) look(open bool) error {
	return filepath.WalkDir(g.root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrPermission) && path != g.root {
			if open && os.Chmod(path, 0o700) == nil {
				inside := &guard{root: path}
				err := inside.look(false)
				g.dirs, g.paths, g.known = append(g.dirs, inside.dirs...), append(g.paths, inside.paths...), append(g.known, inside.known...)
				return err
			}
			return fs.SkipDir // of someone else, so no command changed it
		}
		if errors.Is(err, fs.ErrNotExist) && path != g.root {
			return nil // it was there a moment ago
		}
		if err != nil {
			return fmt.Errorf("look for what git runs: %w", err)
		}
		if d.Name() != ".git" || path == g.root {
			return nil
		}
		g.note(path)
		if dir := g.follow(path, d); dir != "" {
			g.enter(dir)
		}
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
}

// follow returns the directory that a .git is or leads to, if it is in the
// workspace: no command writes in another.
func (g *guard) follow(path string, d fs.DirEntry) string {
	if d.IsDir() {
		return path
	}
	to := path
	if d.Type().IsRegular() {
		data, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		name, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
		if !ok {
			return ""
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(filepath.Dir(path), name)
		}
		to = name
	}
	to, err := filepath.EvalSymlinks(to)
	if err != nil || !within(g.root, to) {
		return ""
	}
	return to
}

// enter notes what runs in a directory of git, and in those it has for its
// submodules and worktrees.
func (g *guard) enter(dir string) {
	if slices.Contains(g.dirs, dir) {
		return
	}
	g.dirs = append(g.dirs, dir)
	for _, name := range runs {
		g.note(filepath.Join(dir, name))
	}
	for _, name := range []string{"modules", "worktrees"} {
		g.below(filepath.Join(dir, name))
	}
}

// below looks for directories of git at any depth: a submodule can be named
// a/b.
func (g *guard) below(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return // it has none
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if !e.IsDir() {
			continue
		}
		_, noHead := os.Lstat(filepath.Join(path, "HEAD"))
		if noHead == nil || slices.ContainsFunc(runs, func(name string) bool { _, err := os.Lstat(filepath.Join(path, name)); return err == nil }) {
			g.enter(path)
			continue
		}
		g.below(path)
	}
}

// settle puts out of the way what a command left for git to run: what was not
// there before gets another name. It returns the names it had, from the root.
func (g *guard) settle() (held []string, err error) {
	now := &guard{root: g.root}
	if err := now.look(true); err != nil {
		return nil, err
	}
	for i, path := range now.paths {
		if slices.ContainsFunc(g.known, func(was fs.FileInfo) bool { return os.SameFile(was, now.known[i]) }) {
			continue
		}
		if slices.ContainsFunc(held, func(done string) bool { return within(filepath.Join(g.root, done), path) }) {
			continue // it went with the directory it is in
		}
		aside := path + ".held"
		for n := 2; ; n++ {
			if _, err := os.Lstat(aside); err != nil {
				break
			}
			aside = fmt.Sprintf("%s.held%d", path, n)
		}
		if err := os.Rename(path, aside); err != nil {
			return held, fmt.Errorf("put aside what git would run: %w", err)
		}
		rel, err := filepath.Rel(g.root, path)
		if err != nil {
			return held, err
		}
		held = append(held, rel)
	}
	return held, nil
}

// within reports whether path is dir or inside it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}
