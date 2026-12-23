package policy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const maxLinks = 40

// Resolve finds the file a path means: relative to workspace unless absolute,
// with every link followed, even when the file does not exist yet.
func Resolve(workspace, path string) (Access, error) {
	if path == "" {
		return Access{}, errors.New("the path is empty")
	}
	if strings.ContainsRune(path, 0) {
		return Access{}, errors.New("the path has a NUL character")
	}
	root, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return Access{}, fmt.Errorf("find the workspace: %w", err)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	var a Access
	visit := func(step string) {
		if rel, ok := within(root, step); ok && inGit(rel) {
			a.Git = true
		}
	}
	if a.Path, err = follow(filepath.Clean(path), 0, visit); err != nil {
		return Access{}, err
	}
	a.Rel, _ = within(root, a.Path)
	// The directory of git can be a link, and the path name what it leads to.
	if git, err := follow(filepath.Join(root, ".git"), 0, func(string) {}); err == nil {
		if _, ok := within(git, a.Path); ok {
			a.Git = true
		}
	}
	return a, nil
}

// within returns path relative to dir, if it is dir or inside it.
func within(dir, path string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return rel, true
}

// follow resolves the links of path. What does not exist cannot be a link, so
// it is kept as it is written.
func follow(path string, links int, visit func(step string)) (string, error) {
	if links > maxLinks {
		return "", errors.New("the path has too many links")
	}
	parent, name := filepath.Split(path)
	parent = filepath.Clean(parent)
	if parent == path {
		return path, nil
	}
	parent, err := follow(parent, links, visit)
	if err != nil {
		return "", err
	}
	path = filepath.Join(parent, name)
	visit(path)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err // the model should not read this machine's paths
		}
		return "", fmt.Errorf("look at the path: %w", err)
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		return path, nil
	}
	to, err := os.Readlink(path)
	if err != nil {
		return "", fmt.Errorf("read a link: %w", err)
	}
	if !filepath.IsAbs(to) {
		to = filepath.Join(parent, to)
	}
	return follow(filepath.Clean(to), links+1, visit)
}
