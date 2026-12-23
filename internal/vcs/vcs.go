// Package vcs asks git about a workspace. It only looks: nothing here changes
// a repository or runs a command that a repository can choose.
package vcs

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const limit = 5 * time.Second

// Run returns the output of a git command. An error can mean that there is no
// git or no repository, and dcode works without either.
func Run(ctx context.Context, dir, input string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	// A monitor, and fetching what a partial clone lacks, would run a command
	// that the repository can choose. So would the settings of a repository made
	// of loose files, which a command can write in the workspace.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=false", "-c", "safe.bareRepository=explicit"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0", "DCODE_API_KEY=")
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	return string(out), err
}

// Files is how the files of a directory were at one moment.
type Files struct {
	dir   string
	known bool
	dirty map[string]string // what differs from the last commit, and how it is on disk
}

// Look notes how the files under dir are now.
func Look(ctx context.Context, dir string) Files {
	f := Files{dir: dir}
	root, err := Run(ctx, dir, "", "rev-parse", "--show-toplevel")
	if err != nil {
		return f
	}
	status, err := Run(ctx, dir, "", "status", "--porcelain", "-z", "--no-renames", "--untracked-files=all", "--", ".")
	if err != nil {
		return f
	}
	f.known, f.dirty = true, map[string]string{}
	for line := range strings.SplitSeq(status, "\x00") {
		if len(line) > 3 { // two letters of state, a space and the path from the root
			path := filepath.Join(strings.TrimRight(root, "\n"), line[3:])
			f.dirty[path] = onDisk(path)
		}
	}
	return f
}

// Changed reports whether a file is not as it was. Files that git ignores do
// not count, and a commit changes none. Without a repository it cannot tell,
// and says no.
func (f Files) Changed(ctx context.Context) bool {
	now := Look(ctx, f.dir)
	if !f.known || !now.known {
		return false
	}
	for path, was := range f.dirty {
		if onDisk(path) != was {
			return true
		}
	}
	for path := range now.dirty {
		if _, was := f.dirty[path]; !was {
			return true
		}
	}
	return false
}

func onDisk(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return "gone"
	}
	return info.Mode().String() + info.ModTime().Format(time.RFC3339Nano) + " " + strconv.FormatInt(info.Size(), 10)
}
