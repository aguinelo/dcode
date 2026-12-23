package tools

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// maxCheckOutput is how many bytes of a check are kept: its last ones, where
// what failed usually is.
const maxCheckOutput = 16 << 10

// The exit codes with which bash says that it found nothing to run.
const (
	exitCannotRun = 126
	exitNotFound  = 127
)

// Checked is how the check of a project went.
type Checked struct {
	Passed bool
	Ran    bool // false if there was nothing to run
	Output string
	Cut    bool
}

// Check runs the command that says whether the work is good, for at most limit.
func Check(ctx context.Context, workspace, command string, limit time.Duration, hold Hold) Checked {
	out := &tail{max: maxCheckOutput}
	end := runBash(ctx, bashCall{workspace, command, AccessWorkspace, hold.mode(), hold.Sandbox}, limit, out)
	text, cut := out.text()
	return Checked{
		Passed: end.passed(), Ran: end.exit != exitCannotRun && end.exit != exitNotFound,
		Output: withNote(withNote(text, end.note), end.aside), Cut: cut,
	}
}

// ending is how a command ended.
type ending struct {
	exit    int    // meaningless if it did not end by itself
	note    string // what to say of it; empty if it ended well
	stopped bool   // it did not end by itself
	code    string // when stopped
	aside   string // what was put out of the way after it; empty if nothing
}

func (e ending) passed() bool { return e.exit == 0 && e.note == "" }

func withNote(output, note string) string {
	switch {
	case output == "" && note == "":
		return "(no output)"
	case output == "" || note == "":
		return output + note
	}
	return output + "\n" + note
}

// tail keeps the last max bytes written to it and counts the others.
type tail struct {
	mu   sync.Mutex
	max  int
	kept []byte
	all  int
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.all += len(p)
	t.kept = append(t.kept, p...)
	if over := len(t.kept) - t.max; over > 0 {
		t.kept = append(t.kept[:0], t.kept[over:]...)
	}
	return len(p), nil
}

func (t *tail) has(words ...string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return mentions(t.kept, words)
}

func (t *tail) text() (text string, cut bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	text = strings.TrimRight(strings.ToValidUTF8(string(t.kept), "\uFFFD"), "\n")
	if left := t.all - len(t.kept); left > 0 {
		return fmt.Sprintf("[%d bytes before this were dropped]\n%s", left, text), true
	}
	return text, false
}
