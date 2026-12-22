package memory

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/aguinelo/dcode/internal/textfile"
)

const gitLimit = 5 * time.Second

// Load returns the notes of a workspace as the prompt shows them, at most
// limit, and the commit the workspace is at. Without notes the text is empty,
// and without a repository the commit is.
func Load(ctx context.Context, workspace string, limit int) (text, commit string, err error) {
	unusable := func(err error) error {
		return fmt.Errorf("read the memory in %s: %w. Repair it, or set DCODE_MEMORY_ENABLED=false to go on without memory, and start dcode again",
			filepath.Join(workspace, Path), err)
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return "", "", unusable(err)
	}
	defer root.Close()
	content, err := textfile.Read(root.FS(), Path, MaxBytes)
	if err != nil {
		return "", "", unusable(err)
	}
	entries, bad := Parse(content)
	return Render(entries, bad, missing(ctx, workspace, entries), limit), git(ctx, workspace, "", "rev-parse", "--short", "HEAD"), nil
}

// missing returns the commits of the notes that the repository does not have.
// When git cannot say, none is: not having looked is not having found nothing.
func missing(ctx context.Context, workspace string, entries []Entry) map[string]bool {
	var ask strings.Builder
	for _, e := range entries {
		if e.Commit != "" {
			ask.WriteString(e.Commit + "\n")
		}
	}
	if ask.Len() == 0 {
		return nil
	}
	gone := map[string]bool{}
	for line := range strings.Lines(git(ctx, workspace, ask.String(), "cat-file", "--batch-check") + "\n") {
		if commit, ok := strings.CutSuffix(strings.TrimSpace(line), " missing"); ok {
			gone[commit] = true
		}
	}
	return gone
}

// git returns the output of a git command that only reads, or "" if it failed:
// there may be no git, no repository or no commit, and memory works without.
func git(ctx context.Context, dir, input string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, gitLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	// Fetching what a partial clone lacks would run a command that the
	// repository can choose.
	cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0", "DCODE_API_KEY=")
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
